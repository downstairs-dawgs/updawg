package cli

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/downstairs-dawgs/updawg/internal/inbox"
)

func TestReactionCLI(t *testing.T) {
	d := t.TempDir()
	run(t, d, "config", "init", "lab", "--demo")
	run(t, d, "config", "init", "linked")
	if _, err := invoke(d, "demo", "react", "-C", "linked", "-m", "post", "-e", "x"); err == nil {
		t.Fatal("accepted demo reaction on live account")
	}
	const peer = "alice@s.whatsapp.net"
	run(t, d, "demo", "receive", "-m", "hello", "--id", "post")
	run(t, d, "demo", "react", "-m", "post", "--id", "first", "-e", "one")
	run(t, d, "demo", "react", "-m", "post", "--id", "change", "-e", "two")
	for _, args := range [][]string{{"read", "-u", peer, "-m", "post"}, {"recent"}, {"search", "-q", "hello"}} {
		got := run(t, d, args...)
		if !strings.Contains(got, `"emoji":"two"`) || strings.Contains(got, `"emoji":"one"`) {
			t.Fatal(got)
		}
	}
	run(t, d, "demo", "react", "-m", "post", "--remove")
	if out := run(t, d, "read", "-u", peer); !strings.Contains(out, `"reactions":[]`) {
		t.Fatal(out)
	}
	var cursor int64
	for _, want := range []string{"one", "two", ""} {
		out := run(t, d, "listen", peer, "--reactions", "--reply-to", "post", "--from", peer, "--after", strconv.FormatInt(cursor, 10), "--timeout", "1")
		var res struct{ Data inbox.ReactionEvent }
		if err := json.Unmarshal([]byte(out), &res); err != nil {
			t.Fatal(err)
		}
		r := res.Data
		if r.Seq <= cursor || r.Target != "post" || r.Emoji != want || r.Removed != (want == "") || r.Sender != peer {
			t.Fatal(r)
		}
		cursor = r.Seq
	}
	if _, err := invoke(d, "listen", peer, "--after", "2", "--timeout", "1"); err == nil || ExitCode(err) != 6 {
		t.Fatal("reaction advanced message cursor", err)
	}
	if _, err := invoke(d, "listen", peer, "--reactions", "--after", "0", "--reply-to", "other", "--timeout", "1"); err == nil || ExitCode(err) != 3 {
		t.Fatal("target filter", err)
	}
}

func TestReactionSenderWithoutDM(t *testing.T) {
	d := t.TempDir()
	run(t, d, "config", "init", "lab", "--demo")
	run(t, d, "demo", "receive", "--chat", "team@g.us", "-m", "hello", "--id", "post")
	for _, sender := range []string{"alice@lid", "bob@lid"} {
		run(t, d, "demo", "react", "--chat", "team@g.us", "--from", sender, "-m", "post", "-e", "ok")
	}
	got := run(t, d, "listen", "team@g.us", "--reactions", "--after", "0", "--from", "bob@lid", "--timeout", "1")
	if !strings.Contains(got, `"sender_id":"bob@lid"`) {
		t.Fatal(got)
	}
}
