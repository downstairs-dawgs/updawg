package cli

import (
	"crypto/rand"
	"errors"
	"strings"
	"time"

	"github.com/downstairs-dawgs/updawg/internal/inbox"
	"github.com/spf13/cobra"
)

func (o *options) demo() *cobra.Command {
	var text, chat, id, from, quote string
	var mine, mentioned bool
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
		var ok bool
		var e error
		if strings.HasSuffix(chat, "@g.us") {
			m.Sender, m.Mine, m.Quote = from, mine, quote
			if mine {
				m.Sender = "self@lid"
			}
			ok, e = s.ReceiveGroup(m, mentioned)
		} else {
			if mine || mentioned || quote != "" || c.Flags().Changed("from") {
				return nil, usage("group flags require a group chat")
			}
			ok, e = s.Save(m)
		}
		return result{"inserted": ok, "id": id, "chat_id": chat}, e
	})
	receive.Flags().StringVarP(&text, "message", "m", "", "Message text")
	receive.Flags().StringVar(&chat, "chat", "alice@s.whatsapp.net", "Synthetic chat ID")
	receive.Flags().StringVar(&id, "id", "", "Stable ID to simulate replay")
	receive.Flags().StringVar(&from, "from", "alice@lid", "Synthetic group participant")
	receive.Flags().StringVar(&quote, "reply-to", "", "Quoted group message ID")
	receive.Flags().BoolVar(&mine, "from-me", false, "Simulate the linked group participant")
	receive.Flags().BoolVar(&mentioned, "mention-self", false, "Simulate a native mention of the linked account")
	receive.MarkFlagsMutuallyExclusive("from", "from-me")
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
