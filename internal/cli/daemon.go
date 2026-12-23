package cli

import (
	"github.com/downstairs-dawgs/updawg/internal/daemon"
	"github.com/downstairs-dawgs/updawg/internal/inbox"
	"github.com/spf13/cobra"
)

func (o *options) daemon() *cobra.Command {
	root := command("daemon", "Manage the background service for this context", nil)
	for _, op := range []struct{ name, help string }{
		{"start", "Start in the background without changing login startup"},
		{"stop", "Stop the background process and preserve login startup"},
		{"restart", "Restart the background process"},
		{"status", "Show login startup, process and WhatsApp connection state"},
		{"install", "Start now and at login"},
		{"uninstall", "Stop and remove login startup, keeping the session and archive"},
	} {
		root.AddCommand(o.local(op.name, op.help, func(c *cobra.Command, s *inbox.Store, _ []string) (any, error) {
			return daemon.Control(c.Context(), s, op.name)
		}))
	}
	return root
}
