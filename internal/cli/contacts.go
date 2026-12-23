package cli

import (
	"errors"
	"strings"

	"github.com/downstairs-dawgs/updawg/internal/device"
	"github.com/downstairs-dawgs/updawg/internal/inbox"
	"github.com/spf13/cobra"
)

func (o *options) contacts(cmd *cobra.Command) {
	var t target
	sync := o.local("sync", "Refresh names for archived senders and reactors", func(c *cobra.Command, s *inbox.Store, _ []string) (any, error) {
		var chat string
		var err error
		if t.user != "" || t.channel != "" {
			chat, err = t.resolve(s)
			if err != nil {
				return nil, err
			}
		}
		res, err := device.Call(c.Context(), s, device.Request{Op: "contacts", Chat: chat})
		if err != nil {
			return nil, failure{err, 4}
		}
		return res.Contacts, nil
	})
	t.flags(sync)
	lookup := o.local("lookup ID", "Look up a synced sender ID or pinned alias", func(c *cobra.Command, s *inbox.Store, args []string) (any, error) {
		id := args[0]
		if strings.HasPrefix(id, "@") {
			var err error
			id, err = s.Resolve(id, false)
			if err != nil {
				return nil, failure{err, 5}
			}
		}
		contact, err := s.Contact(id)
		if err != nil {
			return nil, err
		}
		if contact.Name == "" {
			return nil, failure{errors.New("no cached name: try rolodex sync"), 5}
		}
		return contact, nil
	})
	lookup.Args = cobra.ExactArgs(1)
	cmd.AddCommand(sync, lookup)
}
