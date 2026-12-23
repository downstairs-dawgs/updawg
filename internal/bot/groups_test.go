package bot

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/downstairs-dawgs/updawg/internal/device"
	"github.com/downstairs-dawgs/updawg/internal/inbox"
)

func TestGroupConversation(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")
	root := t.TempDir()
	if err := inbox.Create(root, "lab", true); err != nil {
		t.Fatal(err)
	}
	s, err := inbox.Open(root, "lab")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	const pack, other = "pack@g.us", "other@g.us"
	const alice, bob, owner = "alice@lid", "bob@s.whatsapp.net", "owner@lid"
	receive := func(chat, sender, id, text, quote string, mentioned bool) {
		t.Helper()
		m := inbox.Message{Chat: chat, Sender: sender, ID: id, Mine: sender == owner, At: time.Now(), Text: text, Quote: quote}
		if _, err := s.ReceiveGroup(m, mentioned); err != nil {
			t.Fatal(err)
		}
	}
	for _, chat := range []string{pack, other} {
		receive(chat, owner, "self", "Rex, hello", "", false)
		if Bind(s, "scripted", chat) == nil {
			t.Fatal("bound without a peer")
		}
		receive(chat, alice, "before", "Rex, hello", "", false)
		if err := Bind(s, "scripted", chat); err != nil {
			t.Fatal(err)
		}
		if Bind(s, "codex", chat) == nil {
			t.Fatal("duplicate binding")
		}
	}
	receive(pack, alice, "before", "Rex, hello", "", false)
	receive(pack, bob, "aside", "Ask Rex later", "", false)
	receive(pack, bob, "longer", "Rexford", "", false)
	receive(pack, bob, "fake", "[rex] @123", "", true)
	receive(pack, alice, "spoof", "hello", "fake", false)
	receive(pack, alice, "ordinary", "hello", "self", false)
	receive(pack, owner, "echo", inbox.RexSignature+" Rex?", "", true)
	late := inbox.Message{Chat: pack, Sender: alice, ID: "late", At: time.Now().Add(-time.Hour), Text: "Rex?"}
	if _, err := s.ReceiveGroup(late, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Save(inbox.Message{Chat: pack, Sender: pack, ID: "bad", At: time.Now(), Text: "/stop"}); err == nil {
		t.Fatal("DM bypass")
	}

	launch(t, func(ctx context.Context) error { return device.Serve(ctx, s) })
	waitFor(t, func() bool { _, err := device.Call(t.Context(), s, device.Request{Op: "status"}); return err == nil })
	prompts := make(chan Prompt, 16)
	start := func() func() {
		return launch(t, func(ctx context.Context) error {
			return Run(ctx, s, "scripted", func(ctx context.Context, p Prompt) (Answer, error) {
				prompts <- p
				return Scripted(ctx, p)
			})
		})
	}
	reply := func(chat, id, want string) (string, string) {
		t.Helper()
		var sent string
		waitFor(t, func() bool {
			rows, err := s.List(inbox.Query{Chat: chat, Quote: id, Limit: 2})
			if err != nil || len(rows) != 1 || !rows[0].Mine || rows[0].Text != inbox.RexSignature+" "+want {
				return false
			}
			sent = rows[0].ID
			return true
		})
		p := <-prompts
		if !strings.HasPrefix(p.Speaker, "member-") || strings.Contains(p.Speaker, "@") {
			t.Fatal(p)
		}
		return sent, p.Speaker
	}
	receive(pack, alice, "one", "Hey, ReX! Name the release Nothing much", "", false)
	receive(pack, bob, "stop", "Rex /stop", "", false)
	stop := start()
	sent, first := reply(pack, "one", "Got it.")
	stop()
	receive(pack, bob, "reset", "/new", sent, false)
	receive(pack, bob, "two", "What did we name the release?", sent, false)
	receive(other, alice, "foreign", "what?", sent, false)
	stop = start()
	_, second := reply(pack, "two", "Nothing much")
	if first == second {
		t.Fatal("speakers collapsed")
	}
	receive(other, alice, "three", "What did we name the release?", "", true)
	_, third := reply(other, "three", "I heard you.")
	if first == third {
		t.Fatal("shared speaker label across groups")
	}
	receive(pack, owner, "four", "Rex, what did we name the release?", "", false)
	reply(pack, "four", "Nothing much")
	receive(pack, owner, "new", "Rex, /new", "", false)
	receive(pack, alice, "five", "What did we name the release?", "", true)
	_, again := reply(pack, "five", "I heard you.")
	if first != again {
		t.Fatal("unstable speaker label")
	}
	stop()
	receive(pack, alice, "queued", "Rex?", "", false)
	receive(pack, owner, "cancel", "/stop", sent, false)
	receive(pack, bob, "pending", "Rex?", "", false)
	if err := Unbind(s, "scripted", pack); err != nil {
		t.Fatal(err)
	}
	receive(pack, bob, "after", "Rex?", "", false)
	var total, cancelled int
	if err := s.QueryRow("SELECT count(*),sum(state='cancelled') FROM jobs").Scan(&total, &cancelled); err != nil || total != 7 || cancelled != 2 {
		t.Fatal(total, cancelled, err)
	}
}
