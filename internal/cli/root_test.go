package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func invoke(dir string, args ...string) (string, error) {
	c := Root()
	var b bytes.Buffer
	c.SetOut(&b)
	c.SetErr(&b)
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
