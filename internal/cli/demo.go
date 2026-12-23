package cli

import (
	"crypto/rand"
	"errors"
	"time"

	"github.com/downstairs-dawgs/updawg/internal/inbox"
	"github.com/spf13/cobra"
)

func (o *options) demo() *cobra.Command {
	var text, chat, id string
	d := command("demo", "Exercise an isolated synthetic inbox", nil)
	receive := o.local("receive", "Insert a synthetic inbound text", func(c *cobra.Command, s *inbox.Store, a []string) (any, error) {
		if !s.Demo {
			return nil, errors.New("demo context required")
		}
		if text == "" {
			return nil, usage("provide -m TEXT")
		}
		if id == "" {
			id = rand.Text()
		}
		m := inbox.Message{Chat: chat, Sender: chat, ID: id, Text: text, At: time.Now().UTC()}
		ok, e := s.Save(m)
		return result{"inserted": ok, "id": id, "chat_id": chat}, e
	})
	receive.Flags().StringVarP(&text, "message", "m", "", "Message text")
	receive.Flags().StringVar(&chat, "chat", "alice@s.whatsapp.net", "Synthetic chat ID")
	receive.Flags().StringVar(&id, "id", "", "Stable ID to simulate replay")
	d.AddCommand(receive)
	return d
}
