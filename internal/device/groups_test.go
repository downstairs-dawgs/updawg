package device

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"go.mau.fi/whatsmeow/types"
)

type groupFixture struct {
	infos []*types.GroupInfo
	err   error
}

func (f groupFixture) GetJoinedGroups(ctx context.Context) ([]*types.GroupInfo, error) {
	if _, ok := ctx.Deadline(); !ok {
		return nil, errors.New("missing deadline")
	}
	return f.infos, f.err
}

func TestJoinedGroups(t *testing.T) {
	group := func(id, name string) *types.GroupInfo {
		return &types.GroupInfo{JID: types.NewJID(id, types.GroupServer), GroupName: types.GroupName{Name: name}}
	}
	parent := group("1", "Club")
	parent.IsParent = true
	sub := group("2", "News")
	sub.LinkedParentJID = parent.JID
	sub.IsDefaultSubGroup = true
	sub.Topic = "private"
	sub.Participants = []types.GroupParticipant{{DisplayName: "private"}}
	other := group("3", "News")
	res := joinedGroups(t.Context(), groupFixture{infos: []*types.GroupInfo{sub, other, parent, sub}})
	if res.Error != "" || res.Groups == nil || len(res.Groups) != 2 {
		t.Fatal(res)
	}
	got := res.Groups
	if got[0] != (Group{ID: "2@g.us", Name: "News", CommunityID: "1@g.us", CommunityName: "Club", Announcements: true}) ||
		got[1] != (Group{ID: "3@g.us", Name: "News"}) {
		t.Fatal(got)
	}
	wire, err := json.Marshal(res)
	if err != nil || strings.Contains(string(wire), "private") {
		t.Fatal(string(wire), err)
	}
}

func TestGroupListFailures(t *testing.T) {
	for _, f := range []groupFixture{
		{err: errors.New("offline")},
		{infos: []*types.GroupInfo{nil}},
		{infos: []*types.GroupInfo{{JID: types.NewJID("1", types.DefaultUserServer)}}},
	} {
		if res := joinedGroups(t.Context(), f); res.Error == "" || res.Groups != nil {
			t.Fatal(res)
		}
	}
	empty := joinedGroups(t.Context(), groupFixture{})
	wire, err := json.Marshal(empty)
	if err != nil || !strings.Contains(string(wire), `"groups":[]`) {
		t.Fatal(string(wire), err)
	}
}
