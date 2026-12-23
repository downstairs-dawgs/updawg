package device

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/downstairs-dawgs/updawg/internal/inbox"
	"github.com/mdp/qrterminal/v3"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

type device struct {
	*whatsmeow.Client
	db *sqlstore.Container
}

func open(ctx context.Context, s *inbox.Store) (*device, error) {
	if s.Demo {
		return nil, errors.New("demo contexts cannot link to WhatsApp")
	}
	u := url.URL{Scheme: "file", Path: filepath.Join(s.Dir, "session.db"), RawQuery: "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"}
	db, e := sqlstore.New(ctx, "sqlite", u.String(), nil)
	if e != nil {
		return nil, e
	}
	dev, e := db.GetFirstDevice(ctx)
	if e != nil {
		db.Close()
		return nil, e
	}
	return &device{whatsmeow.NewClient(dev, nil), db}, nil
}
func (d *device) close() { d.Disconnect(); d.db.Close() }

func Auth(ctx context.Context, s *inbox.Store, op string) (bool, error) {
	release, e := Lock(s, "session")
	if e != nil {
		return false, e
	}
	defer release()
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	d, e := open(ctx, s)
	if e != nil {
		return false, e
	}
	defer d.close()
	paired := d.Store.ID != nil
	switch op {
	case "status":
		return paired, nil
	case "logout":
		if !paired {
			return false, nil
		}
		if e = d.ConnectContext(ctx); e != nil {
			return true, e
		}
		if !d.WaitForConnection(15 * time.Second) {
			return true, errors.New("connection timeout")
		}
		if e = d.Logout(ctx); e != nil {
			return true, e
		}
		return false, nil
	case "login":
		if paired {
			return true, nil
		}
		// A reused archive could route messages to bindings for another account.
		var count int
		if e = s.QueryRow("SELECT count(*) FROM messages").Scan(&count); e != nil {
			return false, e
		}
		if count > 0 {
			return false, errors.New("pair in a fresh context to keep archives separate")
		}
		tty, e := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
		if e != nil {
			return false, errors.New("pairing requires a terminal")
		}
		defer tty.Close()
		fmt.Fprintln(tty, "Unofficial linked device. WhatsApp may restrict this account. Messages are stored locally. Scan from Linked Devices to continue.")
		qr, e := d.GetQRChannel(ctx)
		if e != nil {
			return false, e
		}
		if e = d.ConnectContext(ctx); e != nil {
			return false, e
		}
		for event := range qr {
			switch event.Event {
			case "code":
				qrterminal.GenerateHalfBlock(event.Code, qrterminal.M, tty)
			case "success":
				return true, nil
			default:
				return false, fmt.Errorf("pairing stopped: %s", event.Event)
			}
		}
		return false, errors.New("pairing expired")
	}
	return false, errors.New("unknown auth operation")
}

func receive(ctx context.Context, d *device, s *inbox.Store, v *events.Message) error {
	if v.Message == nil || v.IsEdit || v.IsEphemeral || v.IsViewOnce || v.IsViewOnceV2 || v.IsViewOnceV2Extension || v.SourceWebMsg != nil {
		return nil
	}
	chat := v.Info.Chat.ToNonAD()
	switch chat.Server {
	case types.DefaultUserServer, types.HiddenUserServer, types.GroupServer:
	default:
		return nil
	}
	if p := v.Message.GetProtocolMessage(); p != nil && p.GetType() == waE2E.ProtocolMessage_REVOKE {
		_, e := s.Exec("DELETE FROM messages WHERE chat=? AND id=?", chat.String(), p.GetKey().GetID())
		return e
	}
	sender := v.Info.Sender.ToNonAD()
	if sender.IsEmpty() || (!v.Info.IsFromMe && chat.Server != types.GroupServer && sender != chat) {
		return nil
	}
	reaction := v.Message.GetReactionMessage()
	if v.Message.GetEncReactionMessage() != nil {
		var err error
		reaction, err = d.DecryptReaction(ctx, v)
		if err != nil {
			// Community reactions may reference messages from before pairing.
			fmt.Fprintln(os.Stderr, "could not decode community reaction")
			return nil
		}
	}
	if reaction != nil {
		key := reaction.GetKey()
		if key.GetID() == "" || v.Info.ID == "" {
			return nil
		}
		if !reactionChatMatches(d, v, key.GetRemoteJID()) {
			return nil
		}
		if v.Info.IsFromMe && d != nil {
			sender = d.Store.GetJID().ToNonAD()
		}
		at := v.Info.Timestamp
		if ms := reaction.GetSenderTimestampMS(); ms > 0 {
			// A malformed sender clock must not break JSON reads of the target.
			if stamp := time.UnixMilli(ms).UTC(); stamp.Year() <= 9999 {
				at = stamp
			}
		}
		if at.IsZero() {
			return nil
		}
		_, err := s.SaveReaction(inbox.ReactionEvent{
			Chat: chat.String(), ID: v.Info.ID, Target: key.GetID(),
			Reaction: inbox.Reaction{Sender: sender.String(), Mine: v.Info.IsFromMe, Emoji: reaction.GetText(), At: at},
		})
		return err
	}
	ext := v.Message.GetExtendedTextMessage()
	text := v.Message.GetConversation()
	if text == "" {
		text = ext.GetText()
	}
	info := ext.GetContextInfo()
	if text == "" || info.GetExpiration() != 0 {
		return nil
	}
	m := inbox.Message{Chat: chat.String(), Sender: sender.String(), Mine: v.Info.IsFromMe, ID: v.Info.ID, At: v.Info.Timestamp, Text: text, Quote: info.GetStanzaID()}
	automated := sender.IsBot() || v.Info.SenderAlt.ToNonAD().IsBot() || v.Info.MsgBotInfo != (types.MsgBotInfo{})
	if chat.Server == types.GroupServer && inbox.Participant(m.Sender) && !automated && !info.GetIsForwarded() {
		_, err := s.ReceiveGroup(m, mentionsSelf(d, info.GetMentionedJID()))
		return err
	}
	_, e := s.Save(m)
	return e
}

func mentionsSelf(d *device, mentions []string) bool {
	if d == nil {
		return false
	}
	for _, raw := range mentions {
		id, err := types.ParseJID(raw)
		if err != nil || id.IsEmpty() {
			continue
		}
		id = id.ToNonAD()
		if id == d.Store.GetJID().ToNonAD() || id == d.Store.GetLID().ToNonAD() {
			return true
		}
	}
	return false
}

// Route only by the envelope. A DM reaction key can name this account
// from the sender's perspective, or use the peer's alternate address.
func reactionChatMatches(d *device, v *events.Message, remote string) bool {
	if remote == "" {
		return true
	}
	jid, err := types.ParseJID(remote)
	if err != nil || jid.IsEmpty() {
		return false
	}
	jid = jid.ToNonAD()
	chat := v.Info.Chat.ToNonAD()
	if jid == chat {
		return true
	}
	if chat.Server == types.GroupServer || jid.Server == types.GroupServer {
		return false
	}
	if v.Info.IsFromMe {
		return jid == v.Info.RecipientAlt.ToNonAD()
	}
	return jid == v.Info.SenderAlt.ToNonAD() || d != nil && (jid == d.Store.GetJID().ToNonAD() || jid == d.Store.GetLID().ToNonAD())
}

func payload(d *device, chat types.JID, r Request, parent inbox.Message) (*waE2E.Message, error) {
	if r.Op == "react" {
		sender, e := types.ParseJID(parent.Sender)
		if e != nil {
			return nil, e
		}
		return d.BuildReaction(chat, sender, parent.ID, r.Text), nil
	}
	if parent.ID == "" && len(r.Mentions) == 0 {
		return &waE2E.Message{Conversation: proto.String(r.Text)}, nil
	}
	info := &waE2E.ContextInfo{MentionedJID: r.Mentions}
	if parent.ID != "" {
		info.StanzaID = proto.String(parent.ID)
		info.Participant = proto.String(parent.Sender)
		info.QuotedMessage = &waE2E.Message{Conversation: proto.String(parent.Text)}
	}
	return &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String(r.Text), ContextInfo: info}}, nil
}
