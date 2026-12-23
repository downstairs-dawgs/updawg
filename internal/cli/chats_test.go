package cli

import (
	"encoding/json"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestChatArchive(t *testing.T) {
	d := t.TempDir()
	run(t, d, "config", "init", "lab", "--demo")
	run(t, d, "demo", "receive", "--chat", "team@g.us", "-m", "hello")
	run(t, d, "demo", "receive", "-m", "hello")
	got := run(t, d, "chats", "-q", "@g.us", "-l", "1")
	if !strings.Contains(got, `"data":["team@g.us"]`) {
		t.Fatal(got)
	}
	for _, args := range [][]string{{"chats", "--groups"}, {"chats", "-l", "0"}, {"chats", "--groups", "--order", "invalid"}} {
		if _, err := invoke(d, args...); err == nil || ExitCode(err) != 2 {
			t.Fatal(args, err)
		}
	}
}

// A real socket and an empty archive ensure group discovery depends only on
// the daemon response. No WhatsApp session or account is needed.
func TestLiveGroups(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")
	d := t.TempDir()
	run(t, d, "config", "init", "lab", "--demo")
	run(t, d, "config", "init", "linked")
	args := []string{"chats", "--groups", "-C", "linked"}
	if _, err := invoke(d, args...); err == nil || ExitCode(err) != 4 {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", filepath.Join(d, "contexts", "linked", "device.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	groups := []map[string]string{{"name": "Team", "chat_id": "3@g.us", "community_name": "Club"}, {"name": "team", "chat_id": "2@g.us"}}
	for i := range 105 {
		groups = append(groups, map[string]string{"name": fmt.Sprintf("Room %03d", i), "chat_id": fmt.Sprintf("%d@g.us", 100+i)})
	}
	serve := func(reply any) {
		t.Helper()
		go func() {
			conn, e := ln.Accept()
			if e != nil {
				return
			}
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(3 * time.Second))
			var req struct{ Op string }
			if json.NewDecoder(conn).Decode(&req) != nil || req.Op != "groups" {
				return
			}
			if reply != nil {
				json.NewEncoder(conn).Encode(reply)
			}
		}()
	}
	for _, tc := range []struct {
		extra []string
		count int
		first string
	}{
		{nil, 107, "100@g.us"},
		{[]string{"-q", "TEAM"}, 2, "2@g.us"},
		{[]string{"-q", "team", "--order", "desc", "-l", "1"}, 1, "3@g.us"},
		{[]string{"-q", "cLuB"}, 1, "3@g.us"},
		{[]string{"-q", "183@g.us"}, 1, "183@g.us"},
		{[]string{"-q", "absent"}, 0, ""},
	} {
		serve(result{"connected": true, "groups": groups})
		out := run(t, d, append(args, tc.extra...)...)
		var resp struct {
			Context string
			Data    []map[string]string
		}
		if json.Unmarshal([]byte(out), &resp) != nil || resp.Context != "linked" || resp.Data == nil ||
			len(resp.Data) != tc.count || tc.count > 0 && resp.Data[0]["chat_id"] != tc.first {
			t.Fatal(tc, out)
		}
	}
	for _, reply := range []any{nil, result{"error": "device disconnected"}, result{"error": "invalid request"}, result{"connected": true}} {
		serve(reply)
		out, err := invoke(d, args...)
		if err == nil || ExitCode(err) != 4 || out != "" || strings.Contains(err.Error(), "send outcome") {
			t.Fatal(out, err)
		}
	}
}
