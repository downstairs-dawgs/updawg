package device

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/downstairs-dawgs/updawg/internal/inbox"
	"go.mau.fi/whatsmeow/types"
)

type directoryFixture struct {
	group types.GroupInfo
	names map[types.JID]types.ContactInfo
	pairs map[types.JID]types.JID
}

func (f directoryFixture) GetGroupInfo(context.Context, types.JID) (*types.GroupInfo, error) {
	return &f.group, nil
}
func (f directoryFixture) GetContact(_ context.Context, id types.JID) (types.ContactInfo, error) {
	return f.names[id], nil
}
func (f directoryFixture) GetAltJID(_ context.Context, id types.JID) (types.JID, error) {
	return f.pairs[id], nil
}

func TestMentionResolution(t *testing.T) {
	root := t.TempDir()
	if err := inbox.Create(root, "lab", true); err != nil {
		t.Fatal(err)
	}
	s, err := inbox.Open(root, "lab")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	group := types.NewJID("1", types.GroupServer)
	alice := types.NewJID("2", types.HiddenUserServer)
	phone := types.NewJID("3", types.DefaultUserServer)
	bob := types.NewJID("4", types.HiddenUserServer)
	f := directoryFixture{
		group: types.GroupInfo{JID: group, Participants: []types.GroupParticipant{{JID: alice, PhoneNumber: phone}, {JID: bob}}},
		names: map[types.JID]types.ContactInfo{alice: {PushName: "Profile"}, phone: {FullName: "Alice A"}, bob: {PushName: "Bob"}},
		pairs: map[types.JID]types.JID{alice: phone},
	}
	ctx := t.Context()
	parent := inbox.Message{ID: "post", Chat: group.String(), Sender: "me", Mine: true, Text: "hello", At: time.Now()}
	if _, err = s.Save(parent); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SaveReaction(inbox.ReactionEvent{Chat: parent.Chat, Target: parent.ID, ID: "r", Reaction: inbox.Reaction{Sender: alice.String(), At: time.Now(), Emoji: "ok"}}); err != nil {
		t.Fatal(err)
	}
	if err = s.Pin("a", alice.String(), false); err != nil {
		t.Fatal(err)
	}
	got, err := syncContacts(ctx, s, f, group.String())
	if err != nil || len(got) != 1 || got[0].Name != "Alice A" || got[0].Source != "saved" || got[0].ID != alice.String() {
		t.Fatal(got, err)
	}
	rows, err := s.List(inbox.Query{Chat: parent.Chat, Limit: 1})
	if err != nil || len(rows) != 1 || len(rows[0].Reactions) != 1 || rows[0].Reactions[0].SenderName != "Alice A" {
		t.Fatal(rows, err)
	}
	updates, err := s.IncomingReactions(inbox.Query{Chat: parent.Chat})
	if err != nil || len(updates) != 1 || updates[0].SenderName != "Alice A" {
		t.Fatal(updates, err)
	}
	roster, err := members(ctx, f, group.String())
	if err != nil {
		t.Fatal(err)
	}
	text, tags, err := prepareMentions(s, roster, "Hi @a! mail@a @alice", []string{"@a", "Bob"})
	if err != nil || text != "Hi @2! mail@a @alice @4" || len(tags) != 2 || tags[1].Source != "profile" {
		t.Fatal(text, tags, err)
	}
	req := Request{Op: "send", Text: text, Mentions: []string{tags[0].ID, tags[1].ID}}
	for _, quote := range []inbox.Message{parent, {}} {
		msg, err := payload(nil, group, req, quote)
		ext := msg.GetExtendedTextMessage()
		info := ext.GetContextInfo()
		if err != nil || ext.GetText() != text || !slices.Equal(info.GetMentionedJID(), []string{alice.String(), bob.String()}) || info.GetStanzaID() != quote.ID {
			t.Fatal(msg, err)
		}
	}
	for _, ref := range []string{alice.String(), phone.String(), "@alice a"} {
		tag, err := resolveMember(s, roster, ref)
		if err != nil || tag.ID != alice.String() {
			t.Fatal(tag, err)
		}
	}
	roster[1].Name = "Alice A"
	for _, refs := range [][]string{{"Alice A"}, {"@a", phone.String()}, {"unknown"}, {"@"}, {"missing@lid"}} {
		if _, _, err := prepareMentions(s, roster, "hi", refs); err == nil {
			t.Fatal(refs)
		}
	}
	if _, err := resolveMember(s, roster[1:], "@a"); err == nil {
		t.Fatal("retargeted pinned alias")
	}
	if _, err := members(ctx, f, "8@g.us"); err == nil {
		t.Fatal("wrong group")
	}
	delete(f.names, phone)
	delete(f.names, alice)
	if _, err := syncContacts(ctx, s, f, group.String()); err != nil {
		t.Fatal(err)
	}
	if c, err := s.Contact(alice.String()); err != nil || c.Name != "" {
		t.Fatal(c, err)
	}
	if id, err := s.Alias("a"); err != nil || id != alice.String() {
		t.Fatal(id, err)
	}
	if _, _, err := prepareMentions(s, roster, "hi", []string{"@a", "@a"}); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatal(err)
	}
}
