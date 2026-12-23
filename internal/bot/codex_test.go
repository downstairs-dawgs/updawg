package bot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestCodexProtocol(t *testing.T) {
	transcript := `{"id":1,"result":{}}
{"id":2,"result":{"thread":{"id":"T"},"sandbox":{"type":"readOnly"},"approvalPolicy":"never"}}
{"id":3,"result":{"turn":{"id":"U"}}}
{"method":"item/completed","params":{"threadId":"T","turnId":"U","item":{"type":"agentMessage","phase":"commentary","text":"working"}}}
{"method":"item/completed","params":{"threadId":"T","turnId":"U","item":{"type":"agentMessage","phase":"final_answer","text":"Nothing much"}}}
{"method":"turn/completed","params":{"threadId":"T","turn":{"id":"U","status":"completed"}}}`
	var out bytes.Buffer
	a, e := converse(strings.NewReader(transcript), &out, Prompt{Text: "hi", Thread: "T"})
	if e != nil || a.Text != "Nothing much" || a.Thread != "T" || !strings.Contains(out.String(), "thread/resume") {
		t.Fatal(e, a, out.String())
	}
	for _, bad := range []string{
		strings.ReplaceAll(transcript, "readOnly", "dangerFullAccess"),
		strings.ReplaceAll(transcript, "final_answer", "commentary"),
		strings.ReplaceAll(transcript, `"turnId":"U"`, `"turnId":"other"`),
		strings.ReplaceAll(transcript, `"status":"completed"`, `"status":"failed"`),
		`{"id":1,"method":"item/commandExecution/requestApproval"}`,
	} {
		if _, e := converse(strings.NewReader(bad), io.Discard, Prompt{}); e == nil {
			t.Fatal("accepted invalid transcript")
		}
	}
}

func TestCodexLocal(t *testing.T) {
	if os.Getenv("UPDAWG_TEST_CODEX") != "1" {
		t.Skip("opt in with UPDAWG_TEST_CODEX=1 and a native codex executable")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			http.NotFound(w, r)
			return
		}
		body, _ := io.ReadAll(r.Body)
		if r.Header.Get("Authorization") != "Bearer local-test" {
			t.Errorf("provider authentication missing")
		}
		var req struct {
			Tools []struct{ Type, Name string }
			Model string
		}
		if e := json.Unmarshal(body, &req); e != nil {
			t.Error(e)
		}
		if len(req.Tools) != 0 || req.Model == "" {
			t.Error("expected chat only")
		}
		if !bytes.Contains(body, []byte("What's updawg?")) {
			t.Error("missing first turn")
		}
		group := bytes.Contains(body, []byte("Group question"))
		if bytes.Contains(body, []byte("You are Rex")) != group || bytes.Contains(body, []byte("member-demo: ")) != group {
			t.Error("wrong persona or speaker label")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		msg := object{"id": "msg_a", "type": "message", "role": "assistant", "phase": "final_answer", "status": "completed", "content": []object{{"type": "output_text", "text": "Nothing much", "annotations": []string{}}}}
		for _, event := range []object{
			{"type": "response.created", "response": object{"id": "resp_1"}},
			{"type": "response.output_item.added", "output_index": 0, "item": msg},
			{"type": "response.output_item.done", "output_index": 0, "item": msg},
			{"type": "response.completed", "response": object{"id": "resp_1", "status": "completed", "output": []object{msg}}},
		} {
			b, _ := json.Marshal(event)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event["type"], b)
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, speaker := range []string{"", "member-demo"} {
		var last string
		first := "What's updawg?"
		if speaker != "" {
			first = "Group question. " + first
		}
		for _, text := range []string{first, "What did I ask?"} {
			a, e := codexTurn(ctx, dir, "local-test", srv.URL+"/v1", Prompt{Text: text, Thread: last, Speaker: speaker})
			if e != nil || a.Text != "Nothing much" || a.Thread == "" || last != "" && a.Thread != last {
				t.Fatal(e, a)
			}
			last = a.Thread
		}
	}
}

func TestProviderRejectsOtherClients(t *testing.T) {
	addr, token, stop, err := provider(context.Background(), "secret", "http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if token == "" || token == "secret" {
		t.Fatal("worker received provider credentials")
	}
	for _, auth := range []string{"", "Bearer secret"} {
		req, err := http.NewRequest("POST", addr+"/responses", strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", auth)
		r, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusForbidden {
			t.Fatal(r.StatusCode)
		}
	}
}
