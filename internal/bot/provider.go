package bot

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"time"
)

// Codex can advertise tools even in read-only mode. Keep the API key in the
// supervisor and forward only tool-free Responses requests from this turn.
func provider(ctx context.Context, key, endpoint string) (string, string, func(), error) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", "", nil, err
	}
	token := rand.Text()
	client := &http.Client{CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/responses", func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		var body map[string]json.RawMessage
		if e := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&body); e != nil || body == nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		delete(body, "parallel_tool_calls")
		body["tools"] = json.RawMessage("[]")
		body["tool_choice"] = json.RawMessage(`"none"`)
		body["store"] = json.RawMessage("false")
		b, e := json.Marshal(body)
		if e != nil {
			w.WriteHeader(400)
			return
		}
		req, e := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"/responses", bytes.NewReader(b))
		if e != nil {
			w.WriteHeader(500)
			return
		}
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/event-stream")
		resp, e := client.Do(req)
		if e != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
		w.WriteHeader(resp.StatusCode)
		if resp.StatusCode == 200 {
			io.Copy(w, resp.Body)
		}
	})
	srv := http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go srv.Serve(ln)
	return "http://" + ln.Addr().String() + "/v1", token, func() { srv.Close(); ln.Close() }, nil
}
