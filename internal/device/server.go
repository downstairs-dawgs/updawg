package device

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/downstairs-dawgs/updawg/internal/inbox"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"golang.org/x/sys/unix"
)

func Lock(s *inbox.Store, name string) (func(), error) {
	f, e := os.OpenFile(filepath.Join(s.Dir, name+".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); e != nil {
		f.Close()
		return nil, errors.New(name + " already in use")
	}
	return func() { f.Close() }, nil
}

type Request struct {
	Mentions              []string
	Job                   int64
	Op, Chat, Text, Quote string
}
type Result struct {
	Contacts       []inbox.Contact `json:"contacts,omitzero"`
	Mentions       []inbox.Contact `json:"mentions,omitempty"`
	DryRun         bool            `json:"dry_run,omitempty"`
	Message        string          `json:"message,omitempty"`
	Target         string          `json:"target_id,omitempty"`
	ReactionCursor *int64          `json:"reaction_cursor,omitempty"`
	Groups         []Group         `json:"groups,omitzero"`
	Service        string          `json:"service,omitempty"`
	Connected      bool            `json:"connected"`
	ID             string          `json:"id,omitempty"`
	Chat           string          `json:"chat_id,omitempty"`
	State          string          `json:"state,omitempty"`
	Error          string          `json:"error,omitempty"`
	Unknown        bool            `json:"unknown,omitempty"`
	Warning        string          `json:"warning,omitempty"`
	Cursor         *int64          `json:"cursor,omitempty"`
}

var ErrUnavailable = errors.New("daemon unavailable: run updawg serve for this context")
var ErrUnknown = errors.New("unknown send outcome: check chat before retrying")

func socket(s *inbox.Store) string { return filepath.Join(s.Dir, "device.sock") }

func Call(ctx context.Context, s *inbox.Store, r Request) (Result, error) {
	var out Result
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	conn, e := new(net.Dialer).DialContext(ctx, "unix", socket(s))
	if e != nil {
		if errors.Is(e, os.ErrNotExist) || errors.Is(e, unix.ECONNREFUSED) {
			return out, ErrUnavailable
		}
		return out, e
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	e = json.NewEncoder(conn).Encode(r)
	if e == nil {
		e = json.NewDecoder(conn).Decode(&out)
	}
	if out.Unknown || e != nil && (r.Op == "send" || r.Op == "react" || r.Op == "mention") {
		return out, ErrUnknown
	}
	if out.Error != "" {
		return out, errors.New(out.Error)
	}
	return out, e
}
func Serve(ctx context.Context, s *inbox.Store) error {
	release, e := Lock(s, "session")
	if e != nil {
		return e
	}
	defer release()
	var d *device
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	if !s.Demo {
		d, e = open(ctx, s)
		if e != nil {
			return e
		}
		defer d.close()
		if d.Store.ID == nil {
			return errors.New("pair with auth login first")
		}
		d.AddEventHandlerWithSuccessStatus(func(msg any) bool {
			switch v := msg.(type) {
			case *events.LoggedOut:
				cancel(errors.New("session revoked"))
			case *events.Message:
				if err := receive(ctx, d, s, v); err != nil {
					cancel(err)
					return false
				}
			}
			return true
		})
		if e = d.ConnectContext(ctx); e != nil {
			return e
		}
	}
	path := socket(s)
	if e = os.Remove(path); e != nil && !os.IsNotExist(e) {
		return e
	}
	ln, e := net.Listen("unix", path)
	if e != nil {
		return e
	}
	defer ln.Close()
	if e = os.Chmod(path, 0600); e != nil {
		return e
	}
	stop := context.AfterFunc(ctx, func() { ln.Close() })
	defer stop()
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return context.Cause(ctx)
			}
			return err
		}
		wg.Go(func() {
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(32 * time.Second))
			var req Request
			if json.NewDecoder(io.LimitReader(conn, 1<<20)).Decode(&req) != nil {
				return
			}
			res := handle(ctx, s, d, req)
			json.NewEncoder(conn).Encode(res)
		})
	}
}
func handle(ctx context.Context, s *inbox.Store, d *device, r Request) Result {
	connected := s.Demo || d != nil && d.IsConnected() && d.IsLoggedIn()
	if r.Op == "status" {
		return Result{Connected: connected, Service: os.Getenv("UPDAWG_SERVICE")}
	}
	if !connected {
		return Result{Error: "device disconnected"}
	}
	if r.Op == "groups" {
		if s.Demo {
			return Result{Error: "group discovery requires WhatsApp"}
		}
		return joinedGroups(ctx, d)
	}
	if r.Op == "contacts" {
		if s.Demo {
			return Result{Error: "contact sync requires WhatsApp"}
		}
		ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
		contacts, err := syncContacts(ctx, s, d, r.Chat)
		if err != nil {
			return Result{Error: err.Error()}
		}
		return Result{Connected: true, Contacts: contacts}
	}
	// Separate operations prevent older daemons from silently sending plain text.
	preview := r.Op == "preview"
	withMentions := preview || r.Op == "mention"
	if withMentions {
		if s.Demo || r.Job != 0 || len(r.Mentions) == 0 {
			return Result{Error: "invalid mention request"}
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 29*time.Second)
		defer cancel()
		r.Op = "send"
	} else if len(r.Mentions) > 0 {
		return Result{Error: "invalid mention operation"}
	}
	if (r.Op != "send" && r.Op != "react") || r.Chat == "" || r.Op == "send" && strings.TrimSpace(r.Text) == "" || r.Op == "react" && r.Quote == "" {
		return Result{Error: "invalid request"}
	}
	rows, e := s.List(inbox.Query{Chat: r.Chat, ID: r.Quote, Limit: 1})
	if e != nil || len(rows) == 0 {
		return Result{Error: "unknown chat or quoted message"}
	}
	var parent inbox.Message
	if r.Quote != "" {
		parent = rows[0]
	}
	if r.Job != 0 {
		if r.Op != "send" || parent.Seq != r.Job || parent.Chat != r.Chat {
			return Result{Error: "invalid reply"}
		}
		if strings.HasSuffix(r.Chat, "@g.us") {
			if !inbox.Participant(parent.Sender) {
				return Result{Error: "invalid group participant"}
			}
			r.Text = inbox.RexSignature + " " + strings.TrimSpace(strings.TrimPrefix(r.Text, inbox.RexSignature))
		} else if parent.Mine || parent.Sender != r.Chat {
			return Result{Error: "invalid reply"}
		}
	}
	var tags []inbox.Contact
	if withMentions {
		roster, err := members(ctx, d, r.Chat)
		if err != nil {
			return Result{Error: err.Error()}
		}
		r.Text, tags, err = prepareMentions(s, roster, r.Text, r.Mentions)
		if err != nil {
			return Result{Error: err.Error()}
		}
		r.Mentions = nil
		for _, tag := range tags {
			r.Mentions = append(r.Mentions, tag.ID)
		}
		if preview {
			return Result{Connected: true, Chat: r.Chat, Target: r.Quote, DryRun: true, Message: r.Text, Mentions: tags}
		}
	}
	id, sender, state := rand.Text(), "demo-self", "simulated"
	reactedAt := time.Now()
	var send func() error
	if !s.Demo {
		chat, e := types.ParseJID(r.Chat)
		if e != nil {
			return Result{Error: "invalid chat"}
		}
		msg, e := payload(d, chat, r, parent)
		if e != nil {
			return Result{Error: "invalid message"}
		}
		if reaction := msg.GetReactionMessage(); reaction != nil {
			reactedAt = time.UnixMilli(reaction.GetSenderTimestampMS())
		}
		sender = d.Store.GetJID().ToNonAD().String()
		id = d.GenerateMessageID()
		send = func() error {
			sendCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
			defer cancel()
			_, err := d.SendMessage(sendCtx, chat, msg, whatsmeow.SendRequestExtra{ID: id})
			return err
		}
		state = "accepted"
	}
	if r.Job != 0 {
		claim, e := s.Exec(`UPDATE jobs SET state='sending',outbound=? WHERE seq=? AND chat=? AND state='running'
 AND EXISTS(SELECT 1 FROM bindings b WHERE b.chat=jobs.chat AND b.bot=jobs.bot)`, id, r.Job, r.Chat)
		if e != nil {
			return Result{Error: "cannot authorize reply"}
		}
		if n, e := claim.RowsAffected(); e != nil || n != 1 {
			return Result{Error: "expired or cancelled job"}
		}
	}
	if send != nil && send() != nil {
		return Result{ID: id, Unknown: true}
	}
	out := Result{Connected: true, Chat: r.Chat, ID: id, State: state, Mentions: tags}
	if r.Op == "send" {
		_, e = s.Save(inbox.Message{ID: id, Sender: sender, Mine: true, Chat: r.Chat, Text: r.Text, Quote: r.Quote, At: time.Now().UTC()})
	} else {
		_, e = s.SaveReaction(inbox.ReactionEvent{
			Chat: r.Chat, ID: id, Target: r.Quote,
			Reaction: inbox.Reaction{Sender: sender, Mine: true, Emoji: r.Text, At: reactedAt},
		})
	}
	if e != nil {
		out.Warning = "sent but local save failed"
	}
	if r.Job != 0 {
		if _, e = s.Exec("UPDATE jobs SET state='done' WHERE seq=? AND outbound=?", r.Job, id); e != nil {
			out.Warning = "sent but job update failed"
		}
	}
	return out
}
