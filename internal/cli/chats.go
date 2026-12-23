package cli

import (
	"github.com/downstairs-dawgs/updawg/internal/device"
	"github.com/downstairs-dawgs/updawg/internal/inbox"
	"github.com/spf13/cobra"
)

func (o *options) chats() *cobra.Command {
	var groups bool
	var query, order string
	var limit int
	c := o.local("chats", "List archived chat IDs or fetch joined WhatsApp groups", func(c *cobra.Command, s *inbox.Store, _ []string) (any, error) {
		if order != "" && order != "asc" && order != "desc" {
			return nil, usage("order must be asc or desc")
		}
		if c.Flags().Changed("limit") && limit < 1 {
			return nil, usage("limit must be positive")
		}
		if groups {
			if s.Demo {
				return nil, usage("--groups requires a linked WhatsApp context")
			}
			items, err := device.ListGroups(c.Context(), s, query, order == "desc", limit)
			if err != nil {
				return nil, failure{err, 4}
			}
			return items, nil
		}
		if limit == 0 {
			limit = 20
		}
		if limit > 100 {
			return nil, usage("archive limit must be 1–100")
		}
		return s.ChatIDs(query, order == "asc", limit)
	})
	f := c.Flags()
	f.BoolVar(&groups, "groups", false, "Fetch joined groups from WhatsApp with names and chat IDs")
	f.StringVarP(&query, "query", "q", "", "Filter by chat ID or, with --groups, by group or community name")
	f.IntVarP(&limit, "limit", "l", 0, "Maximum results (default 20 archived chats or all joined groups)")
	f.StringVar(&order, "order", "", "asc or desc (default newest first in archive, alphabetical for groups)")
	return c
}
