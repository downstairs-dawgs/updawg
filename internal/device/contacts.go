package device

import (
	"context"
	"errors"
	"strings"

	"github.com/downstairs-dawgs/updawg/internal/inbox"
	"go.mau.fi/whatsmeow/types"
)

type contactSource interface {
	GetContact(context.Context, types.JID) (types.ContactInfo, error)
	GetAltJID(context.Context, types.JID) (types.JID, error)
}

func (d *device) GetContact(ctx context.Context, id types.JID) (types.ContactInfo, error) {
	return d.Store.Contacts.GetContact(ctx, id)
}

func (d *device) GetAltJID(ctx context.Context, id types.JID) (types.JID, error) {
	return d.Store.GetAltJID(ctx, id)
}

func userID(id types.JID) bool {
	return id.User != "" && (id.Server == types.DefaultUserServer || id.Server == types.HiddenUserServer)
}

// WhatsApp may store a saved name under the phone JID and report the
// reaction under a linked ID. Never return the alternate number as a name.
func contact(ctx context.Context, source contactSource, id, alt types.JID) (inbox.Contact, types.JID, error) {
	c := inbox.Contact{ID: id.String()}
	var err error
	if alt.IsEmpty() {
		alt, err = source.GetAltJID(ctx, id)
		if err != nil {
			return c, alt, err
		}
	}
	var primary, other types.ContactInfo
	primary, err = source.GetContact(ctx, id)
	if err != nil {
		return c, alt, err
	}
	if userID(alt) {
		other, err = source.GetContact(ctx, alt)
		if err != nil {
			return c, alt, err
		}
	}
	for _, candidate := range []struct{ source, name string }{
		{"saved", primary.FullName}, {"saved", other.FullName}, {"saved", primary.FirstName}, {"saved", other.FirstName},
		{"business", primary.BusinessName}, {"business", other.BusinessName},
		{"profile", primary.PushName}, {"profile", other.PushName},
	} {
		if name := strings.TrimSpace(candidate.name); name != "" {
			c.Name, c.Source = name, candidate.source
			break
		}
	}
	return c, alt, nil
}

func syncContacts(ctx context.Context, s *inbox.Store, source contactSource, chat string) ([]inbox.Contact, error) {
	ids, err := s.Senders(chat)
	if err != nil {
		return nil, err
	}
	out := make([]inbox.Contact, 0, len(ids))
	for _, raw := range ids {
		id, err := types.ParseJID(raw)
		if err != nil || !userID(id) {
			continue
		}
		c, _, err := contact(ctx, source, id, types.EmptyJID)
		if err != nil {
			return nil, errors.New("contact lookup failed")
		}
		out = append(out, c)
	}
	return out, s.SaveContacts(out)
}
