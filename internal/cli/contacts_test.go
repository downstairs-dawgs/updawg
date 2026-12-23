package cli

import (
	"encoding/json"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/downstairs-dawgs/updawg/internal/device"
	"github.com/downstairs-dawgs/updawg/internal/inbox"
)

func TestMentionPreview(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")
	d := t.TempDir()
	run(t, d, "config", "init", "lab", "--demo")
	run(t, d, "demo", "receive", "--chat", "1@g.us", "--id", "post", "-m", "hello")
	run(t, d, "demo", "receive", "-m", "hi")
	if _, err := invoke(d, "send", "-u", "alice@s.whatsapp.net", "-m", "hi", "--mention", "@a", "--dry-run"); err == nil || ExitCode(err) != 2 {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", filepath.Join(d, "contexts", "lab", "device.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	requests := make(chan device.Request, 2)
	go func() {
		for range 2 {
			conn, e := ln.Accept()
			if e != nil {
				return
			}
			conn.SetDeadline(time.Now().Add(2 * time.Second))
			var r device.Request
			json.NewDecoder(conn).Decode(&r)
			requests <- r
			json.NewEncoder(conn).Encode(device.Result{Connected: true, DryRun: true, Chat: r.Chat, Message: "hi @2 @3", Mentions: []inbox.Contact{{ID: "2@lid"}, {ID: "3@lid"}}})
			conn.Close()
		}
	}()
	for _, op := range []string{"preview", "mention"} {
		args := []string{"send", "-c", "1@g.us", "-m", "hi", "--reply-to", "post", "--mention", "@a", "--mention", "Bob, Jr."}
		if op == "preview" {
			args = append(args, "--dry-run")
		}
		out := run(t, d, args...)
		r := <-requests
		if r.Op != op || len(r.Mentions) != 2 || r.Mentions[1] != "Bob, Jr." || r.Quote != "post" || r.Chat != "1@g.us" || !strings.Contains(out, "2@lid") {
			t.Fatal(r, out)
		}
	}
}
