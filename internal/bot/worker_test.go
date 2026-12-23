package bot

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/downstairs-dawgs/updawg/internal/device"
	"github.com/downstairs-dawgs/updawg/internal/inbox"
)

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for i := 0; i < 250; i++ {
		if ok() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("condition timed out")
}
func launch(t *testing.T, fn func(context.Context) error) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan error, 1)
	go func() { ch <- fn(ctx); close(ch) }()
	stop := func() {
		cancel()
		select {
		case e := <-ch:
			if e != nil && !errors.Is(e, context.Canceled) {
				t.Errorf("service: %v", e)
			}
		case <-time.After(4 * time.Second):
			t.Error("service did not shut down")
		}
	}
	t.Cleanup(stop)
	return stop
}

func TestBotLifecycle(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")
	root := t.TempDir()
	if e := inbox.Create(root, "demo", true); e != nil {
		t.Fatal(e)
	}
	s, e := inbox.Open(root, "demo")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Close() })
	serve := func() func() {
		stop := launch(t, func(ctx context.Context) error { return device.Serve(ctx, s) })
		waitFor(t, func() bool {
			_, err := device.Call(context.Background(), s, device.Request{Op: "status"})
			return err == nil
		})
		return stop
	}
	daemon := serve()
	const alice = "alice@s.whatsapp.net"
	save := func(chat, id, text string) {
		if _, err := s.Save(inbox.Message{Chat: chat, Sender: chat, ID: id, At: time.Now(), Text: text}); err != nil {
			t.Fatal(err)
		}
	}
	save(alice, "before", "hello")
	if e = Bind(s, "scripted", alice); e != nil {
		t.Fatal(e)
	}
	if e = Bind(s, "scripted", "group@g.us"); e == nil {
		t.Fatal("bound group")
	}
	var count int
	checkJobs := func(expected int) {
		t.Helper()
		if err := s.QueryRow("SELECT count(*) FROM jobs").Scan(&count); err != nil || count != expected {
			t.Fatalf("%v jobs, want %v, err %v", count, expected, err)
		}
	}
	save("bob@s.whatsapp.net", "other", "hello")
	save(alice, "before", "hello")
	checkJobs(0)
	reply := func(id, text string) {
		waitFor(t, func() bool {
			rows, e := s.List(inbox.Query{Chat: alice, Quote: id, Limit: 2})
			return e == nil && len(rows) == 1 && rows[0].Mine && rows[0].Text == text
		})
	}
	run := func(adapter Adapter) func() {
		return launch(t, func(ctx context.Context) error { return Run(ctx, s, "scripted", adapter) })
	}
	stop := run(Scripted)
	save(alice, "one", "What’s updawg?")
	reply("one", "Nothing much. What’s up with you?")
	save(alice, "two", "Name the release Nothing much")
	reply("two", "Got it.")
	stop()
	daemon()
	serve()
	stop = run(Scripted)
	save(alice, "three", "What did we name the release?")
	reply("three", "Nothing much")
	checkJobs(3)
	save(alice, "reset", "/new")
	save(alice, "four", "What did we name the release?")
	reply("four", "I heard you.")
	stop()
	started := make(chan struct{}, 1)
	run(func(ctx context.Context, p Prompt) (Answer, error) {
		started <- struct{}{}
		<-ctx.Done()
		return Answer{Text: "too late"}, nil
	})
	for _, id := range []string{"stop", "unbind"} {
		save(alice, id, "slow")
		select {
		case <-started:
		case <-time.After(3 * time.Second):
			t.Fatal("no turn")
		}
		if id == "stop" {
			save(alice, "cancel", "/stop")
		} else if e = Unbind(s, "scripted", alice); e != nil {
			t.Fatal(e)
		}
		waitFor(t, func() bool {
			var state string
			return s.QueryRow("SELECT state FROM jobs JOIN messages USING(seq) WHERE id=?", id).Scan(&state) == nil && state == "cancelled"
		})
	}
	save(alice, "after", "ignored")
	checkJobs(6)
}
