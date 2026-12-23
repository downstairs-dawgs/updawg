package device

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/downstairs-dawgs/updawg/internal/inbox"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func TestSessionAndEvents(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	if e := inbox.Create(root, "phone", false); e != nil {
		t.Fatal(e)
	}
	s, e := inbox.Open(root, "phone")
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	paired, e := Auth(ctx, s, "status")
	if e != nil || paired {
		t.Fatalf("status %v %v", paired, e)
	}
	if e := Serve(ctx, s); e == nil {
		t.Fatal("unpaired daemon started")
	}
	user := types.NewJID("111", types.DefaultUserServer)
	v := &events.Message{Message: &waE2E.Message{Conversation: proto.String("hello")}}
	v.Info.Sender = user
	v.Info.Chat = user
	v.Info.Timestamp = time.Now()
	v.Info.ID = "a"
	for range 2 {
		if e = receive(ctx, nil, s, v); e != nil {
			t.Fatal(e)
		}
	}
	v.Info.ID = "b"
	v.IsViewOnce = true
	if e = receive(ctx, nil, s, v); e != nil {
		t.Fatal(e)
	}
	v.IsViewOnce = false
	v.Info.Sender = types.NewJID("222", types.DefaultUserServer)
	if e = receive(ctx, nil, s, v); e != nil {
		t.Fatal(e)
	}
	rows, e := s.List(inbox.Query{Limit: 5})
	if e != nil || len(rows) != 1 {
		t.Fatalf("unexpected rows: %v %v", rows, e)
	}
	msg, e := payload(nil, user, Request{Op: "send", Text: "answer"}, rows[0])
	if e != nil || msg.GetExtendedTextMessage().GetContextInfo().GetStanzaID() != "a" {
		t.Fatalf("quote %v %v", msg, e)
	}
}

func TestDaemon(t *testing.T) {
	// Keep the Unix socket path below the macOS limit.
	t.Setenv("TMPDIR", "/tmp")
	dir := t.TempDir()
	if e := inbox.Create(dir, "lab", true); e != nil {
		t.Fatal(e)
	}
	s, e := inbox.Open(dir, "lab")
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, s) }()
	defer func() {
		cancel()
		if e := <-done; !errors.Is(e, context.Canceled) {
			t.Errorf("serve: %v", e)
		}
	}()
	for i := 0; i < 100; i++ {
		if _, e = Call(ctx, s, Request{Op: "status"}); e == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if e != nil {
		t.Fatal(e)
	}
	if unlock, e := Lock(s, "session"); e == nil {
		unlock()
		t.Fatal("duplicate lock")
	}
	req := Request{Op: "send", Chat: "a", Quote: "m", Text: "reply"}
	if _, e = Call(ctx, s, req); e == nil {
		t.Fatal("unknown quote")
	}
	if _, e = s.Save(inbox.Message{Chat: "a", Sender: "a", ID: "m", Text: "hello", At: time.Now()}); e != nil {
		t.Fatal(e)
	}
	got, e := Call(ctx, s, req)
	if e != nil || got.State != "simulated" {
		t.Fatalf("%+v %v", got, e)
	}
	rows, e := s.List(inbox.Query{Chat: "a", Limit: 10, Quote: "m"})
	if e != nil || len(rows) != 1 || !rows[0].Mine {
		t.Fatalf("%v %v", rows, e)
	}
}
