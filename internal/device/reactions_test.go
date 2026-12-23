package device

import (
	"testing"
	"time"

	"github.com/downstairs-dawgs/updawg/internal/inbox"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func TestGroupReactions(t *testing.T) {
	root := t.TempDir()
	if err := inbox.Create(root, "lab", true); err != nil {
		t.Fatal(err)
	}
	s, err := inbox.Open(root, "lab")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	chat := types.NewJID("1", types.GroupServer)
	other := types.NewJID("2", types.GroupServer)
	alice := types.NewJID("3", types.DefaultUserServer)
	bob := types.NewJID("4", types.HiddenUserServer)
	now := time.Now().UTC().Truncate(time.Second)
	for _, target := range []types.JID{chat, other, alice} {
		_, err = s.Save(inbox.Message{Chat: target.String(), ID: "post", Sender: "me", Mine: true, At: now, Text: "hello"})
		if err != nil {
			t.Fatal(err)
		}
	}
	key := &waCommon.MessageKey{ID: new("post"), RemoteJID: new(chat.String())}
	r := &waE2E.ReactionMessage{Key: key}
	event := &events.Message{Message: &waE2E.Message{ReactionMessage: r}}
	event.Info.Chat = chat
	event.Info.Timestamp = now
	react := func(sender types.JID, id, text string, ms int64) {
		t.Helper()
		event.Info.Sender = sender
		event.Info.ID = id
		r.Text = new(text)
		r.SenderTimestampMS = new(ms)
		if err := receive(t.Context(), nil, s, event); err != nil {
			t.Fatal(err)
		}
	}
	check := func(group types.JID, want map[string]string) {
		t.Helper()
		rows, err := s.List(inbox.Query{Chat: group.String(), Limit: 1})
		if err != nil || len(rows) != 1 || len(rows[0].Reactions) != len(want) {
			t.Fatalf("%v %v", rows, err)
		}
		for _, r := range rows[0].Reactions {
			if r.Mine || r.Emoji == "" || want[r.Sender] != r.Emoji {
				t.Fatal(r)
			}
		}
	}
	at := now.UnixMilli()
	react(alice, "a", "\U0001f44d", at+1)
	react(alice, "a", "\U0001f44d", at+1)
	react(bob, "b", "\u2764\ufe0f", 0)
	react(alice, "c", "\U0001f44d\U0001f3fd", at+2)
	check(chat, map[string]string{alice.String(): "\U0001f44d\U0001f3fd", bob.String(): "\u2764\ufe0f"})
	react(alice, "d", "", at+3)
	react(alice, "delayed", "old", at+2)
	react(alice, "a", "replay", at+4)
	key.RemoteJID = new(other.String())
	react(alice, "wrong", "other", at+5)
	key.RemoteJID = new(chat.String())
	event.IsEphemeral = true
	react(alice, "expired", "expired", at+5)
	event.IsEphemeral = false
	key.ID = new("missing")
	react(alice, "unknown", "missing", at+5)
	check(chat, map[string]string{bob.String(): "\u2764\ufe0f"})
	check(other, nil)
	stream, err := s.IncomingReactions(inbox.Query{Chat: chat.String()})
	if err != nil || len(stream) != 4 || !stream[1].At.Equal(now) || !stream[3].Removed || stream[3].Target != "post" {
		t.Fatal(stream, err)
	}

	key.ID = new("post")
	event.Message = &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{Key: key, Type: waE2E.ProtocolMessage_REVOKE.Enum()}}
	if err := receive(t.Context(), nil, s, event); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := s.QueryRow("SELECT count(*) FROM reactions").Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}

	// The key is relative to the sender. The envelope selects the DM.
	event.Message = &waE2E.Message{ReactionMessage: r}
	event.Info.Chat = alice
	key.RemoteJID = nil
	if _, err := s.Exec("INSERT INTO bindings(chat,bot,since) VALUES(?, 'scripted',0)", alice.String()); err != nil {
		t.Fatal(err)
	}
	react(bob, "spoof", "wrong", at)
	key.RemoteJID = new(bob.String())
	react(alice, "mismatch", "wrong", at+1)
	key.RemoteJID = new(alice.String())
	react(alice, "real", "ok", at)
	check(alice, map[string]string{alice.String(): "ok"})
	if err := s.QueryRow("SELECT count(*) FROM jobs").Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
}

func TestOwnReactions(t *testing.T) {
	root := t.TempDir()
	if err := inbox.Create(root, "lab", true); err != nil {
		t.Fatal(err)
	}
	s, err := inbox.Open(root, "lab")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = s.Save(inbox.Message{Chat: "dm", Sender: "dm", ID: "m", Text: "hello", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"one", "two", ""} {
		res := handle(t.Context(), s, nil, Request{Op: "react", Chat: "dm", Quote: "m", Text: text})
		if res.State != "simulated" || res.Warning != "" {
			t.Fatal(res)
		}
		rows, err := s.List(inbox.Query{Chat: "dm", Limit: 2})
		if err != nil || len(rows) != 1 {
			t.Fatal(rows, err)
		}
		got := rows[0].Reactions
		if text == "" {
			if len(got) != 0 {
				t.Fatal(got)
			}
		} else if len(got) != 1 || !got[0].Mine || got[0].Emoji != text {
			t.Fatal(got)
		}
	}
	events, err := s.IncomingReactions(inbox.Query{Chat: "dm"})
	if err != nil || len(events) != 0 {
		t.Fatal(events, err)
	}
}
