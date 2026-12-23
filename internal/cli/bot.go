package cli

import (
	"github.com/downstairs-dawgs/updawg/internal/bot"
	"github.com/downstairs-dawgs/updawg/internal/inbox"
	"github.com/spf13/cobra"
)

func (o *options) bots() *cobra.Command {
	root := command("bot", "Route authorized DMs to local bots", nil)

	for _, op := range []string{"bind", "unbind", "run"} {
		var user string
		c := o.local(op+" BOT", "Manage a bot for this context", func(c *cobra.Command, s *inbox.Store, a []string) (any, error) {
			name := a[0]
			if name != "codex" && name != "scripted" {
				return nil, usage("unknown bot")
			}
			if op == "run" {
				adapter := bot.Scripted
				if name == "codex" {
					var e error
					adapter, e = bot.Codex(s.Dir)
					if e != nil {
						return nil, e
					}
				}
				return nil, bot.Run(c.Context(), s, name, adapter)
			}
			if user == "" {
				return nil, usage("choose -u USER")
			}
			id, e := s.Resolve(user, false)
			if e != nil {
				return nil, failure{e, 5}
			}
			if op == "bind" {
				e = bot.Bind(s, name, id)
			} else {
				e = bot.Unbind(s, name, id)
			}
			return result{"chat_id": id, "bot": name, "bound": op == "bind"}, e
		})
		c.Args = cobra.ExactArgs(1)
		if op != "run" {
			c.Flags().StringVarP(&user, "user", "u", "", "Known DM")
		}
		root.AddCommand(c)
	}
	root.AddCommand(o.local("status", "Show bindings and queue counts", func(c *cobra.Command, s *inbox.Store, a []string) (any, error) { return bot.Status(s) }))
	return root
}
