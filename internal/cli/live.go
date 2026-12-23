package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/downstairs-dawgs/updawg/internal/device"
	"github.com/downstairs-dawgs/updawg/internal/inbox"
	"github.com/spf13/cobra"
)

func (o *options) live(r *cobra.Command) {
	auth := command("auth", "Manage a WhatsApp linked device", nil)
	for _, op := range []string{"login", "logout", "status"} {
		var name string
		c := command(op, "Manage pairing", func(c *cobra.Command, args []string) error {
			if name != "" {
				if o.name != "" && o.name != name {
					return usage("conflicting contexts")
				}
				o.name = name
			}
			if o.name == "" {
				if op == "login" {
					return usage("choose a context with -c NAME")
				}
				active, e := inbox.Active(o.root)
				if e != nil {
					return e
				}
				o.name = active
			}
			if op == "login" {
				if e := inbox.CheckName(o.name); e != nil {
					return e
				}
				if _, e := os.Stat(filepath.Join(o.root, "contexts", o.name)); os.IsNotExist(e) {
					if e = inbox.Create(o.root, o.name, false); e != nil {
						return e
					}
				}
			}
			s, e := inbox.Open(o.root, o.name)
			if e != nil {
				return e
			}
			defer s.Close()
			paired, e := device.Auth(c.Context(), s, op)
			if e != nil {
				return failure{e, 4}
			}
			return o.print(c, result{"paired": paired})
		})
		if op == "login" {
			c.Flags().StringVarP(&name, "name", "c", "", "Context to pair")
		}
		auth.AddCommand(c)
	}
	r.AddCommand(auth, o.local("serve", "Keep one linked device online", func(c *cobra.Command, s *inbox.Store, a []string) (any, error) {
		return nil, device.Serve(c.Context(), s)
	}), o.local("status", "Check the running daemon", func(c *cobra.Command, s *inbox.Store, a []string) (any, error) {
		return device.Call(c.Context(), s, device.Request{Op: "status"})
	}), o.send("send"), o.send("react"), o.listen())
}

func positions(s *inbox.Store) (int64, int64, error) {
	var messages, reactions int64
	err := s.QueryRow(`SELECT COALESCE((SELECT seq FROM sqlite_sequence WHERE name='messages'),0),
 COALESCE((SELECT seq FROM sqlite_sequence WHERE name='reactions'),0)`).Scan(&messages, &reactions)
	return messages, reactions, err
}

func (o *options) send(op string) *cobra.Command {
	var t target
	var req device.Request
	var dry, watch, remove bool
	c := o.local(op, "Send to a known chat", func(c *cobra.Command, s *inbox.Store, a []string) (any, error) {
		id, e := t.resolve(s)
		if e != nil {
			return nil, e
		}
		req.Chat = id
		req.Op = op
		if op == "send" && strings.TrimSpace(req.Text) == "" {
			return nil, usage("choose -m TEXT")
		}
		if op == "react" && (req.Quote == "" || remove == (req.Text != "")) {
			return nil, usage("choose -m ID and one of -e or --remove")
		}
		if req.Quote != "" {
			rows, e := s.List(inbox.Query{Chat: id, ID: req.Quote, Limit: 1})
			if e != nil {
				return nil, e
			}
			if len(rows) != 1 {
				return nil, failure{errors.New("message missing in this chat"), 5}
			}
		}
		if len(req.Mentions) > 0 {
			if t.channel == "" {
				return nil, usage("--mention requires -c GROUP")
			}
			req.Op = "mention"
			if dry {
				req.Op = "preview"
			}
		} else if dry {
			return result{"chat_id": id, "dry_run": true, "message": req.Text, "target_id": req.Quote}, nil
		}
		var cursor, reactionCursor int64
		if watch {
			cursor, reactionCursor, e = positions(s)
			if e != nil {
				return nil, e
			}
		}
		out, e := device.Call(c.Context(), s, req)
		if errors.Is(e, device.ErrUnavailable) {
			return nil, failure{e, 4}
		}
		if errors.Is(e, device.ErrUnknown) {
			return nil, failure{e, 7}
		}
		if e != nil && len(req.Mentions) > 0 {
			return nil, failure{e, 5}
		}
		if watch {
			out.Cursor = &cursor
			out.ReactionCursor = &reactionCursor
		}
		return out, e
	})
	t.flags(c)
	f := c.Flags()
	f.BoolVar(&dry, "dry-run", false, "Preview only (mentions verify live group membership)")
	if op == "send" {
		f.StringArrayVar(&req.Mentions, "mention", nil, "Tag a group member by @alias, exact name or ID (repeatable)")
		f.StringVarP(&req.Text, "message", "m", "", "Text")
		f.StringVar(&req.Quote, "reply-to", "", "Quoted message ID")
		f.BoolVar(&watch, "watch", false, "Return pre-send message and reaction cursors")
	} else {
		f.StringVarP(&req.Quote, "message", "m", "", "Message ID")
		f.StringVarP(&req.Text, "emoji", "e", "", "Reaction")
		f.BoolVar(&remove, "remove", false, "Clear reaction")
	}
	return c
}

func (o *options) listen() *cobra.Command {
	var q inbox.Query
	var timeout int
	var continuous, reactions bool
	var from string
	c := o.local("listen CHAT", "Wait for incoming messages or reactions", func(c *cobra.Command, s *inbox.Store, a []string) (any, error) {
		group := strings.HasPrefix(a[0], "#") || strings.HasSuffix(a[0], "@g.us")
		id, e := s.Resolve(a[0], group)
		if e != nil {
			return nil, failure{e, 5}
		}
		if timeout < 0 {
			return nil, usage("timeout cannot be negative")
		}
		q.Chat = id
		q.Incoming = true
		q.Limit = 100
		// A group participant can react without a DM in the archive.
		if group && (strings.HasSuffix(from, "@lid") || strings.HasSuffix(from, "@s.whatsapp.net")) {
			q.Sender = from
		} else if from != "" {
			q.Sender, e = s.Resolve(from, false)
			if e != nil {
				return nil, failure{e, 5}
			}
		}
		head, reactionHead, e := positions(s)
		if e != nil {
			return nil, e
		}
		if reactions {
			head = reactionHead
		}
		if !c.Flags().Changed("after") {
			q.After = head
		}
		if q.After < 0 || q.After > head {
			return nil, failure{errors.New("invalid cursor"), 6}
		}
		ctx := c.Context()
		if timeout > 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
			defer cancel()
		}
		if reactions {
			return listenFor(ctx, q, continuous, s.IncomingReactions, func(r inbox.ReactionEvent) (int64, error) {
				return r.Seq, o.print(c, r)
			})
		}
		return listenFor(ctx, q, continuous, s.List, func(m inbox.Message) (int64, error) {
			return m.Seq, o.print(c, m)
		})
	})
	c.Args = cobra.ExactArgs(1)
	f := c.Flags()
	f.BoolVar(&reactions, "reactions", false, "Wait for incoming reaction changes using the reaction cursor")
	f.StringVar(&q.Quote, "reply-to", "", "Filter by quoted message or reaction target ID")
	f.StringVar(&from, "from", "", "Filter by sender")
	f.Int64Var(&q.After, "after", 0, "Resume after cursor")
	f.IntVar(&timeout, "timeout", 0, "Total seconds (default unlimited)")
	f.BoolVar(&continuous, "continuous", false, "Continue streaming")
	return c
}

func listenFor[T any](ctx context.Context, q inbox.Query, continuous bool, list func(inbox.Query) ([]T, error), emit func(T) (int64, error)) (any, error) {
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		rows, e := list(q)
		if e != nil {
			return nil, e
		}
		for _, m := range rows {
			seq, err := emit(m)
			if err != nil {
				return nil, err
			}
			if !continuous {
				return nil, nil
			}
			q.After = seq
		}
		select {
		case <-ctx.Done():
			return nil, failure{ctx.Err(), 3}
		case <-tick.C:
		}
	}
}
