package device

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/downstairs-dawgs/updawg/internal/inbox"
	"go.mau.fi/whatsmeow/types"
)

// Group excludes member lists, owners and descriptions from the socket response.
type Group struct {
	ID            string `json:"chat_id"`
	Name          string `json:"name"`
	CommunityID   string `json:"community_id,omitempty"`
	CommunityName string `json:"community_name,omitempty"`
	Announcements bool   `json:"announcements,omitempty"`
}

type groupSource interface {
	GetJoinedGroups(context.Context) ([]*types.GroupInfo, error)
}

func joinedGroups(ctx context.Context, source groupSource) Result {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	infos, err := source.GetJoinedGroups(ctx)
	if err != nil {
		return Result{Error: "list joined groups: " + err.Error()}
	}

	// Community parents label their subgroups but are not message targets.
	parents := make(map[types.JID]string)
	for _, info := range infos {
		if info == nil || info.JID.Server != types.GroupServer || info.JID.User == "" {
			return Result{Error: "invalid group in WhatsApp response"}
		}
		if info.IsParent {
			parents[info.JID] = info.Name
		}
	}
	groups := make([]Group, 0, len(infos))
	seen := make(map[types.JID]bool)
	for _, info := range infos {
		if info.IsParent || seen[info.JID] {
			continue
		}
		seen[info.JID] = true
		g := Group{ID: info.JID.String(), Name: info.Name, Announcements: info.IsDefaultSubGroup}
		if parent := info.LinkedParentJID; !parent.IsEmpty() {
			g.CommunityID = parent.String()
			g.CommunityName = parents[parent]
		}
		groups = append(groups, g)
	}
	return Result{Connected: true, Groups: groups}
}

func ListGroups(ctx context.Context, s *inbox.Store, query string, desc bool, limit int) ([]Group, error) {
	res, err := Call(ctx, s, Request{Op: "groups"})
	// Older daemons reject the new operation before decoding a group list.
	if res.Error == "invalid request" {
		return nil, errors.New("group discovery requires an updated daemon: restart updawg")
	}
	if err != nil {
		return nil, err
	}
	if !res.Connected || res.Groups == nil {
		return nil, errors.New("missing group list: update and restart the daemon")
	}
	query = strings.ToLower(query)
	groups := slices.DeleteFunc(res.Groups, func(g Group) bool {
		return !strings.Contains(strings.ToLower(g.Name), query) &&
			!strings.Contains(strings.ToLower(g.CommunityName), query) &&
			!strings.Contains(g.ID, query)
	})
	slices.SortFunc(groups, func(a, b Group) int {
		if desc {
			a, b = b, a
		}
		if cmp := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.ID, b.ID)
	})
	if limit > 0 && limit < len(groups) {
		groups = groups[:limit]
	}
	return groups, nil
}
