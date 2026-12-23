package bot

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/downstairs-dawgs/updawg/internal/device"
	"github.com/downstairs-dawgs/updawg/internal/inbox"
)

func Bind(s *inbox.Store, bot, chat string) error {
	verified := "sender=chat"
	if strings.HasSuffix(chat, "@g.us") {
		verified = "(sender GLOB '?*@s.whatsapp.net' OR sender GLOB '?*@lid')"
	} else if !inbox.Participant(chat) {
		return errors.New("unsupported chat")
	}
	var count int
	e := s.QueryRow("SELECT EXISTS(SELECT 1 FROM messages WHERE chat=? AND mine=0 AND "+verified+")", chat).Scan(&count)
	if e != nil {
		return e
	}
	if count == 0 {
		return errors.New("wait for a verified inbound message first")
	}
	_, e = s.Exec("INSERT INTO bindings(chat,bot,since) VALUES(?,?,?)", chat, bot, time.Now().UnixMilli())
	return e
}

func Unbind(s *inbox.Store, bot, chat string) error {
	r, e := s.Exec("DELETE FROM bindings WHERE chat=? AND bot=?", chat, bot)
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if n == 0 {
		return errors.New("binding not found")
	}
	return e
}

type Binding struct {
	Chat    string `json:"chat_id"`
	Bot     string `json:"bot"`
	Pending int    `json:"pending"`
	Review  int    `json:"review"`
}

func Status(s *inbox.Store) ([]Binding, error) {
	rows, e := s.Query(`SELECT b.chat,b.bot,count(CASE WHEN j.state IN ('pending','running','sending') THEN 1 END),
 count(CASE WHEN j.state IN ('failed','unknown','interrupted') THEN 1 END)
 FROM bindings b LEFT JOIN jobs j ON j.chat=b.chat AND j.bot=b.bot GROUP BY b.chat ORDER BY b.chat`)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Binding{}
	for rows.Next() {
		var b Binding
		if e = rows.Scan(&b.Chat, &b.Bot, &b.Pending, &b.Review); e != nil {
			return nil, e
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

type Prompt struct{ Text, Thread, Speaker string }
type Answer struct{ Text, Thread string }
type Adapter func(context.Context, Prompt) (Answer, error)

func Scripted(ctx context.Context, p Prompt) (Answer, error) {
	switch strings.ToLower(strings.TrimSpace(p.Text)) {
	case "what's updawg?", "what’s updawg?":
		return Answer{"Nothing much. What’s up with you?", p.Thread}, nil
	case "name the release nothing much":
		return Answer{"Got it.", "Nothing much"}, nil
	case "what did we name the release?":
		if p.Thread != "" {
			return Answer{p.Thread, p.Thread}, nil
		}
	}
	return Answer{"I heard you.", p.Thread}, nil
}

type turn struct {
	seq      int64
	chat, id string
	Prompt
}

func next(s *inbox.Store, name string) (turn, error) {
	var t turn
	var sender string
	e := s.QueryRow(`SELECT j.seq,j.chat,m.id,m.body,b.thread,m.sender FROM jobs j
 JOIN messages m ON m.seq=j.seq JOIN bindings b ON b.chat=j.chat AND b.bot=j.bot
 WHERE j.bot=? AND j.state='pending' AND NOT EXISTS(
 SELECT 1 FROM jobs active WHERE active.chat=j.chat AND active.state IN ('running','sending'))
 ORDER BY j.seq LIMIT 1`, name).Scan(&t.seq, &t.chat, &t.id, &t.Text, &t.Thread, &sender)
	if e != nil {
		return t, e
	}
	if strings.HasSuffix(t.chat, "@g.us") {
		sum := sha256.Sum256([]byte(t.chat + "\x00" + sender))
		t.Speaker = fmt.Sprintf("member-%x", sum[:6])
		t.Text = inbox.GroupText(t.Text)
		if t.Text == "" {
			t.Text = "Rex?"
		}
	}
	r, e := s.Exec("UPDATE jobs SET state='running' WHERE seq=? AND state='pending'", t.seq)
	if e != nil {
		return t, e
	}
	n, e := r.RowsAffected()
	if n == 0 {
		return t, sql.ErrNoRows
	}
	return t, e
}

func respond(ctx context.Context, s *inbox.Store, t turn, adapter Adapter) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	// Revocation and /stop must interrupt a slow model without waiting for its output.
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		tick := time.NewTicker(150 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				var state string
				if e := s.QueryRow("SELECT state FROM jobs WHERE seq=?", t.seq).Scan(&state); e != nil || state != "running" {
					cancel()
					return
				}
			}
		}
	}()
	answer, e := adapter(ctx, t.Prompt)
	cancel()
	<-stopped
	if e != nil || strings.TrimSpace(answer.Text) == "" {
		_, err := s.Exec("UPDATE jobs SET state='failed' WHERE seq=? AND state='running'", t.seq)
		return err
	}
	r, e := s.Exec(`UPDATE bindings SET thread=? WHERE chat=? AND EXISTS (SELECT 1 FROM jobs WHERE seq=? AND state='running')`, answer.Thread, t.chat, t.seq)
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if e != nil || n == 0 {
		return e
	}
	// The daemon rechecks authorization at the send boundary.
	sendCtx, stop := context.WithTimeout(context.Background(), 35*time.Second)
	defer stop()
	_, err := device.Call(sendCtx, s, device.Request{Op: "send", Chat: t.chat, Quote: t.id, Text: answer.Text, Job: t.seq})
	if err != nil {
		state := "failed"
		if errors.Is(err, device.ErrUnknown) {
			state = "unknown"
		}
		_, e = s.Exec("UPDATE jobs SET state=? WHERE seq=? AND state IN ('running','sending')", state, t.seq)
	}
	return e
}

func Run(ctx context.Context, s *inbox.Store, name string, adapter Adapter) error {
	if e := inbox.CheckName(name); e != nil {
		return e
	}
	release, e := device.Lock(s, "worker-"+name)
	if e != nil {
		return e
	}
	defer release()
	if _, e = device.Call(ctx, s, device.Request{Op: "status"}); e != nil {
		return e
	}
	// A previous process may have died after submission. Never submit that job again.
	if _, e = s.Exec(`UPDATE jobs SET state=CASE WHEN state='running' THEN 'interrupted' ELSE 'unknown' END WHERE bot=? AND state IN ('running','sending')`, name); e != nil {
		return e
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	tick := time.NewTicker(150 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-tick.C:
			t, e := next(s, name)
			if errors.Is(e, sql.ErrNoRows) {
				continue
			}
			if e != nil {
				return e
			}
			wg.Go(func() {
				if err := respond(ctx, s, t, adapter); err != nil {
					cancel(fmt.Errorf("worker: %w", err))
				}
			})
		}
	}
}
