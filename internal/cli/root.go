package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/downstairs-dawgs/updawg/internal/inbox"
	"github.com/downstairs-dawgs/updawg/internal/skill"
	"github.com/spf13/cobra"
)

type failure struct {
	error
	code int
}

func ExitCode(err error) int {
	var f failure
	if errors.As(err, &f) {
		return f.code
	}
	return 1
}
func usage(msg string) error { return failure{errors.New(msg), 2} }

type options struct{ root, name string }
type result = map[string]any

func (o *options) print(c *cobra.Command, data any) error {
	return json.NewEncoder(c.OutOrStdout()).Encode(result{"v": 1, "context": o.name, "data": data})
}
func command(use, desc string, run func(*cobra.Command, []string) error) *cobra.Command {
	return &cobra.Command{Use: use, Short: desc, RunE: run, Args: cobra.NoArgs}
}

type action func(*cobra.Command, *inbox.Store, []string) (any, error)

func (o *options) local(use, desc string, run action) *cobra.Command {
	return command(use, desc, func(c *cobra.Command, a []string) error {
		if o.name == "" {
			name, e := inbox.Active(o.root)
			if e != nil {
				return e
			}
			o.name = name
		}
		s, e := inbox.Open(o.root, o.name)
		if e != nil {
			return e
		}
		defer s.Close()
		data, e := run(c, s, a)
		if e != nil || data == nil {
			return e
		}
		return o.print(c, data)
	})
}

func Root() *cobra.Command {
	o := new(options)
	r := command("updawg", "WhatsApp for people and bots", nil)
	r.Version = buildVersion()
	r.SetVersionTemplate("updawg {{.Version}}\n")
	r.SilenceErrors = true
	r.SilenceUsage = true
	r.SetFlagErrorFunc(func(_ *cobra.Command, e error) error { return failure{e, 2} })
	r.PersistentFlags().StringVarP(&o.root, "config-dir", "D", "", "Private configuration directory")
	r.PersistentFlags().StringVarP(&o.name, "context", "C", "", "Account context")
	r.PersistentPreRunE = func(c *cobra.Command, a []string) error {
		switch c.Name() {
		case "version", "skill":
			return nil
		case "help", "completion", "__complete", "__completeNoDesc":
		default:
			statuses, err := skill.Check("", "")
			if err != nil {
				fmt.Fprintln(c.ErrOrStderr(), "Warning: could not check updawg skills:", err)
			}
			for _, status := range statuses {
				if !status.Current {
					fmt.Fprintln(c.ErrOrStderr(), "Warning:", status.Warning())
				}
			}
		}
		if o.root == "" {
			dir, e := os.UserConfigDir()
			if e != nil {
				return e
			}
			o.root = filepath.Join(dir, "updawg")
		}
		path, e := filepath.Abs(o.root)
		if e != nil {
			return e
		}
		o.root = path
		return nil
	}
	r.AddCommand(versionCommand(), o.config(), o.directory(), o.demo(), o.bots(), o.daemon(), o.skill(), o.chats())
	o.live(r)
	for _, verb := range []string{"read", "search", "recent"} {
		r.AddCommand(o.read(verb))
	}
	return r
}

func (o *options) config() *cobra.Command {
	cmd := command("config", "Manage local contexts", nil)
	var demo bool
	init := command("init NAME", "Create an empty context", func(c *cobra.Command, a []string) error {
		if o.name != "" {
			return usage("pass only NAME to config init")
		}
		if e := inbox.Create(o.root, a[0], demo); e != nil {
			return e
		}
		o.name = a[0]
		return o.print(c, result{"demo": demo})
	})
	init.Args = cobra.ExactArgs(1)
	init.Flags().BoolVar(&demo, "demo", false, "Use a synthetic inbox without WhatsApp")
	cmd.AddCommand(init, command("switch", "Select the default context with -C", func(c *cobra.Command, a []string) error {
		if e := inbox.Select(o.root, o.name); e != nil {
			return e
		}
		return o.print(c, result{"active": o.name})
	}),
		command("contexts", "List contexts", func(c *cobra.Command, a []string) error {
			dirs, e := os.ReadDir(filepath.Join(o.root, "contexts"))
			if e != nil && !os.IsNotExist(e) {
				return e
			}
			names := []string{}
			for _, d := range dirs {
				if d.IsDir() {
					names = append(names, d.Name())
				}
			}
			return o.print(c, names)
		}),
		o.local("info", "Show context mode", func(c *cobra.Command, s *inbox.Store, a []string) (any, error) { return result{"demo": s.Demo}, nil }))
	return cmd
}

type target struct{ user, channel string }

func (t *target) flags(c *cobra.Command) {
	c.Flags().StringVarP(&t.user, "user", "u", "", "DM alias or ID")
	c.Flags().StringVarP(&t.channel, "channel", "c", "", "Group alias or ID")
	c.MarkFlagsMutuallyExclusive("user", "channel")
}
func (t target) resolve(s *inbox.Store) (string, error) {
	v := t.user
	if t.channel != "" {
		v = t.channel
	}
	if v == "" {
		return "", usage("choose -u or -c")
	}
	id, e := s.Resolve(v, t.channel != "")
	if e != nil {
		return "", failure{e, 5}
	}
	return id, nil
}

func (o *options) read(verb string) *cobra.Command {
	var t target
	var q inbox.Query
	var order string
	c := o.local(verb, "Query the local archive", func(c *cobra.Command, s *inbox.Store, a []string) (any, error) {
		if order != "asc" && order != "desc" {
			return nil, usage("order must be asc or desc")
		}
		q.Asc = order == "asc"
		q.Recent = verb == "recent"
		if verb == "read" || t.user != "" || t.channel != "" {
			id, e := t.resolve(s)
			if e != nil {
				return nil, e
			}
			q.Chat = id
		}
		if verb == "search" && strings.TrimSpace(q.Search) == "" {
			return nil, usage("provide -q TEXT")
		}
		items, e := s.List(q)
		if e != nil {
			return nil, e
		}
		return result{"messages": items, "source": result{"coverage": "partial", "last_sync_at": nil}}, nil
	})
	c.Flags().IntVarP(&q.Limit, "limit", "l", 20, "Number of results (1–100)")
	c.Flags().StringVar(&order, "order", "desc", "Page order: asc or desc")
	switch verb {
	case "read":
		t.flags(c)
		c.Flags().StringVarP(&q.ID, "message", "m", "", "Message ID")
	case "search":
		t.flags(c)
		c.Flags().StringVarP(&q.Search, "query", "q", "", "Exact phrase")
	}
	return c
}
func (o *options) directory() *cobra.Command {
	cmd := command("rolodex", "Manage contact names and pinned aliases", nil)
	o.contacts(cmd)
	var id, kind string
	add := o.local("add NAME", "Pin an alias to a known chat", func(c *cobra.Command, s *inbox.Store, a []string) (any, error) {
		if kind != "user" && kind != "group" {
			return nil, usage("choose -T user or group")
		}
		return result{"alias": a[0]}, s.Pin(a[0], id, kind == "group")
	})
	add.Args = cobra.ExactArgs(1)
	add.Flags().StringVarP(&id, "target-id", "t", "", "Chat ID")
	add.Flags().StringVarP(&kind, "target-type", "T", "", "user or group")
	remove := o.local("remove NAME", "Remove an alias", func(c *cobra.Command, s *inbox.Store, a []string) (any, error) {
		r, e := s.Exec("DELETE FROM aliases WHERE name=?", a[0])
		if e != nil {
			return nil, e
		}
		n, e := r.RowsAffected()
		if n == 0 {
			return nil, fmt.Errorf("alias not found")
		}
		return result{"removed": a[0]}, e
	})
	remove.Args = cobra.ExactArgs(1)
	cmd.AddCommand(add, remove, o.local("list", "List aliases", func(c *cobra.Command, s *inbox.Store, a []string) (any, error) {
		rows, e := s.Query("SELECT name,chat FROM aliases")
		if e != nil {
			return nil, e
		}
		defer rows.Close()
		out := map[string]string{}
		for rows.Next() {
			var name, id string
			if e := rows.Scan(&name, &id); e != nil {
				return nil, e
			}
			out[name] = id
		}
		return out, rows.Err()
	}))
	return cmd
}
