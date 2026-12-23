package cli

import (
	"bytes"
	"encoding/json"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func invoke(dir string, args ...string) (string, error) {
	c := Root()
	var b bytes.Buffer
	c.SetOut(&b)
	c.SetErr(&bytes.Buffer{})
	c.SetArgs(append([]string{"-D", dir}, args...))
	e := c.Execute()
	return b.String(), e
}
func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, e := invoke(dir, args...)
	if e != nil || !json.Valid([]byte(out)) {
		t.Fatalf("%v: %v %q", args, e, out)
	}
	return out
}
func TestLocal(t *testing.T) {
	d := t.TempDir()
	run(t, d, "config", "init", "lab", "--demo")
	run(t, d, "config", "init", "real")
	for _, a := range [][]string{{"demo", "receive", "-m", "no", "-C", "real"}, {"config", "init", "../bad"}, {"read", "-u", "@lost"}, {"read", "-c", "a", "-u", "b"}} {
		if _, e := invoke(d, a...); e == nil {
			t.Fatal(a)
		}
	}
	run(t, d, "demo", "receive", "-m", "red gate", "--id", "one")
	run(t, d, "demo", "receive", "-m", "duplicate", "--id", "one")
	run(t, d, "demo", "receive", "-m", "blue gate", "--id", "two")
	run(t, d, "rolodex", "add", "alice", "-T", "user", "-t", "alice@s.whatsapp.net")
	if _, e := invoke(d, "rolodex", "add", "alice", "-T", "user", "-t", "alice@s.whatsapp.net"); e == nil {
		t.Fatal("replaced pinned alias")
	}
	for _, tc := range []struct {
		args         []string
		want, absent string
	}{
		{[]string{"recent"}, "blue gate", "red gate"},
		{[]string{"read", "-u", "@alice"}, "red gate", "duplicate"},
		{[]string{"search", "-q", "red"}, "red gate", "blue gate"},
		{[]string{"recent", "-C", "real"}, `"messages":[]`, "gate"},
	} {
		got := run(t, d, tc.args...)
		if !strings.Contains(got, tc.want) || strings.Contains(got, tc.absent) {
			t.Fatal(got)
		}
	}
	run(t, d, "config", "switch", "-C", "real")
	if got := run(t, d, "config", "info"); !strings.Contains(got, `"demo":false`) {
		t.Fatal(got)
	}
}

func TestListenAndPreview(t *testing.T) {
	d := t.TempDir()
	run(t, d, "config", "init", "lab", "--demo")
	run(t, d, "demo", "receive", "--id", "m", "-m", "hi")
	target := "alice@s.whatsapp.net"
	if got := run(t, d, "send", "-u", target, "-m", "hey", "--reply-to", "m", "--dry-run"); !strings.Contains(got, "dry_run") {
		t.Fatal(got)
	}
	if _, e := invoke(d, "send", "-u", target, "-m", "hey", "--reply-to", "other", "--dry-run"); e == nil || ExitCode(e) != 5 {
		t.Fatal(e)
	}
	if got := run(t, d, "listen", target, "--after", "0", "--timeout", "1"); !strings.Contains(got, "hi") {
		t.Fatal(got)
	}
	if _, e := invoke(d, "listen", target, "--after", "2"); e == nil || ExitCode(e) != 6 {
		t.Fatal(e)
	}
}

// Read one request and lose its acknowledgement. A retry would reach the
// listener a second time and risk delivering a duplicate WhatsApp message.
func TestLostAck(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")
	d := t.TempDir()
	run(t, d, "config", "init", "lab", "--demo")
	run(t, d, "demo", "receive", "-m", "hello")
	path := filepath.Join(d, "contexts", "lab", "device.sock")
	ln, e := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if e != nil {
		t.Fatal(e)
	}
	defer ln.Close()
	done := make(chan int, 1)
	go func() {
		count := 0
		defer func() { done <- count }()
		ln.SetDeadline(time.Now().Add(3 * time.Second))
		for {
			conn, e := ln.Accept()
			if e != nil {
				return
			}
			var req map[string]any
			if json.NewDecoder(conn).Decode(&req) == nil {
				count++
			}
			conn.Close()
		}
	}()
	out, e := invoke(d, "send", "-u", "alice@s.whatsapp.net", "-m", "hi")
	ln.Close()
	if attempts := <-done; attempts != 1 || e == nil || ExitCode(e) != 7 || out != "" {
		t.Fatalf("attempts=%d out=%q error=%v", attempts, out, e)
	}
}

func TestDaemonCommands(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")
	dir := t.TempDir()
	run(t, dir, "config", "init", "lab", "--demo")
	for _, op := range []string{"start", "stop", "restart", "status", "install", "uninstall"} {
		out, err := invoke(dir, "daemon", op, "--help")
		if err != nil || !strings.Contains(out, "updawg daemon "+op) {
			t.Fatal(op, out, err)
		}
	}
	got := run(t, dir, "daemon", "status")
	if !strings.Contains(got, `"running":false`) || !strings.Contains(got, `"installed":false`) {
		t.Fatal(got)
	}
	run(t, dir, "config", "init", "unpaired")
	if _, err := invoke(dir, "daemon", "install", "-C", "unpaired"); err == nil || !strings.Contains(err.Error(), "auth login") {
		t.Fatal("expected pairing guidance", err)
	}
}
