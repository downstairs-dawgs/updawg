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
	var target, emoji, sender string
	var remove bool
	react := o.local("react", "Simulate an incoming reaction to an archived message", func(c *cobra.Command, s *inbox.Store, _ []string) (any, error) {
		if !s.Demo {
			return nil, errors.New("demo context required")
		}
		if target == "" || remove == (emoji != "") {
			return nil, usage("choose -m ID and one of -e or --remove")
		}
		if id == "" {
			id = rand.Text()
		}
		if sender == "" {
			sender = chat
		}
		ok, err := s.SaveReaction(inbox.ReactionEvent{
			Chat: chat, ID: id, Target: target,
			Reaction: inbox.Reaction{Sender: sender, Emoji: emoji, At: time.Now().UTC()},
		})
		return result{"inserted": ok, "id": id, "target_id": target}, err
	})
	f := react.Flags()
	f.StringVar(&chat, "chat", "alice@s.whatsapp.net", "Synthetic chat ID")
	f.StringVar(&sender, "from", "", "Synthetic sender ID (defaults to chat ID)")
	f.StringVar(&id, "id", "", "Stable reaction ID to simulate replay")
	f.StringVarP(&target, "message", "m", "", "Target message ID")
	f.StringVarP(&emoji, "emoji", "e", "", "Reaction")
	f.BoolVar(&remove, "remove", false, "Clear reaction")
	d.AddCommand(receive, react)
	return d
}
