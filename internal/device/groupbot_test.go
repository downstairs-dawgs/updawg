package device

import (
	"testing"
	"time"

	"github.com/downstairs-dawgs/updawg/internal/inbox"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func TestGroupEnvelope(t *testing.T) {
	root := t.TempDir()
	if err := inbox.Create(root, "lab", true); err != nil {
		t.Fatal(err)
	}
	s, err := inbox.Open(root, "lab")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Exec("INSERT INTO bindings(chat,bot,since) VALUES('1@g.us','scripted',0)"); err != nil {
		t.Fatal(err)
	}
	self := types.NewJID("11", types.DefaultUserServer)
	self.Device = 2
	lid := types.NewJID("22", types.HiddenUserServer)
	d := &device{Client: &whatsmeow.Client{Store: &store.Device{ID: &self, LID: lid}}}
	info := &waE2E.ContextInfo{}
	ext := &waE2E.ExtendedTextMessage{Text: new("@11 hello"), ContextInfo: info}
	v := &events.Message{Message: &waE2E.Message{ExtendedTextMessage: ext}}
	v.Info.Chat = types.NewJID("1", types.GroupServer)
	v.Info.Timestamp = time.Now()
	v.Info.Sender = types.NewJID("33", types.HiddenUserServer)
	send := func(id, mention string, want int) {
		t.Helper()
		v.Info.ID = id
		info.MentionedJID = []string{mention}
		if err := receive(t.Context(), d, s, v); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := s.QueryRow("SELECT count(*) FROM jobs").Scan(&n); err != nil || n != want {
			t.Fatal(id, n, err)
		}
	}
	send("peer", "11@lid", 0)
	send("text", "@11", 0)
	send("phone", "11@s.whatsapp.net", 1)
	send("lid", lid.String(), 2)
	send("lid", lid.String(), 2)
	info.IsForwarded = new(true)
	send("forward", lid.String(), 2)
	info.IsForwarded = nil
	v.Info.SenderAlt = types.NewJID("assistant", types.BotServer)
	send("bot", lid.String(), 2)
	v.Info.SenderAlt = types.EmptyJID
	v.Info.MsgBotInfo.EditType = types.EditTypeFirst
	send("bot-edit", lid.String(), 2)
	v.Info.MsgBotInfo = types.MsgBotInfo{}
	send("third", lid.String(), 3)
	send("fourth", lid.String(), 4)
	send("fifth", lid.String(), 5)
	send("sixth", lid.String(), 5)
	peer := v.Info.Sender
	v.Info.Sender = types.NewJID("44", types.HiddenUserServer)
	send("different", lid.String(), 6)
	v.Info.Sender = peer
	v.Info.Timestamp = v.Info.Timestamp.Add(30 * time.Second)
	send("later", lid.String(), 7)
	if got := inbox.GroupText("Rex, ask @123"); got != "ask @member" {
		t.Fatal(got)
	}
}
