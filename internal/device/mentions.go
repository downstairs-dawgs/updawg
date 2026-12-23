package device

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/downstairs-dawgs/updawg/internal/inbox"
	"go.mau.fi/whatsmeow/types"
)

type memberSource interface {
	contactSource
	GetGroupInfo(context.Context, types.JID) (*types.GroupInfo, error)
}

type member struct {
	inbox.Contact
	alt string
}

// Always select the addressing mode of the current group. The alternate
// address is only used for matching and never included in the preview.
func members(ctx context.Context, src memberSource, raw string) ([]member, error) {
	chat, err := types.ParseJID(raw)
	if err != nil || chat.Server != types.GroupServer || chat.User == "" {
		return nil, errors.New("mentions require a group")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	info, err := src.GetGroupInfo(ctx, chat)
	if err != nil || info == nil || info.JID != chat || info.IsParent {
		return nil, errors.New("cannot verify group members")
	}
	var out []member
	for _, p := range info.Participants {
		id := p.JID.ToNonAD()
		if p.Error != 0 || !userID(id) {
			continue
		}
		alt := p.PhoneNumber
		if id.Server == types.DefaultUserServer {
			alt = p.LID
		}
		c, alt, err := contact(ctx, src, id, alt.ToNonAD())
		if err != nil {
			return nil, errors.New("member lookup failed")
		}
		out = append(out, member{c, alt.String()})
	}
	return out, nil
}

func resolveMember(s *inbox.Store, roster []member, ref string) (inbox.Contact, error) {
	name := strings.TrimPrefix(ref, "@")
	if strings.TrimSpace(name) == "" {
		return inbox.Contact{}, errors.New("empty mention")
	}
	id, err := s.Alias(name)
	if err != nil {
		return inbox.Contact{}, err
	}
	if strings.Contains(name, "@") {
		id = name
	}
	var found inbox.Contact
	for _, m := range roster {
		if id != "" {
			if m.ID != id && m.alt != id {
				continue
			}
		} else if !strings.EqualFold(m.Name, name) {
			continue
		}
		if found.ID != "" && found.ID != m.ID {
			return inbox.Contact{}, errors.New("ambiguous mention: specify a member ID")
		}
		found = m.Contact
	}
	if found.ID == "" {
		return found, errors.New("mention does not match a current group member")
	}
	return found, nil
}

// Replace explicit handles only. Append a tag when the body omits the handle.
func prepareMentions(s *inbox.Store, roster []member, text string, refs []string) (string, []inbox.Contact, error) {
	seen := map[string]bool{}
	var tags []inbox.Contact
	for _, ref := range refs {
		c, err := resolveMember(s, roster, ref)
		if err != nil {
			return "", nil, err
		}
		if seen[c.ID] {
			return "", nil, errors.New("duplicate mention")
		}
		seen[c.ID] = true
		tags = append(tags, c)
		user, _, _ := strings.Cut(c.ID, "@")
		token := "@" + user
		handle := "@" + strings.TrimPrefix(ref, "@")
		re, err := regexp.Compile(`(^|[[:space:]])` + regexp.QuoteMeta(handle) + `([[:space:],.!?:;]|$)`)
		if err != nil {
			return "", nil, errors.New("invalid mention handle")
		}
		if re.MatchString(text) {
			text = re.ReplaceAllString(text, "$1"+token+"$2")
		} else {
			text += " " + token
		}
	}
	return text, tags, nil
}
