package daemon

import (
	"context"
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/downstairs-dawgs/updawg/internal/device"
	"github.com/downstairs-dawgs/updawg/internal/inbox"
)

func fixture(t *testing.T, platform string) (service, *inbox.Store) {
	t.Helper()
	t.Setenv("TMPDIR", "/tmp")
	root := t.TempDir()
	if err := inbox.Create(root, "bird", true); err != nil {
		t.Fatal(err)
	}
	s, err := inbox.Open(root, "bird")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	d, err := definition(platform, root, "/bin/up dawg", s.Dir, s.Name)
	if err != nil {
		t.Fatal(err)
	}
	d.run = func(context.Context, string, ...string) (string, error) {
		t.Fatal("unexpected manager call")
		return "", nil
	}
	return d, s
}

func TestDefinitions(t *testing.T) {
	root := `/home/my & "test" %i $USER`
	dir := filepath.Join(root, "contexts", "work")
	mac, e := definition("darwin", "/cfg", "/path with spaces/updawg", dir, "work")
	if e != nil {
		t.Fatal(e)
	}
	var plist struct {
		Args []string `xml:"dict>array>string"`
	}
	if e = xml.Unmarshal([]byte(mac.content()), &plist); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(plist.Args, []string{"/path with spaces/updawg", "serve", "-D", root, "-C", "work"}) {
		t.Fatal(plist.Args)
	}
	linux, e := definition("linux", "/cfg", mac.args[0], dir, "work")
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(linux.content(), `ExecStart=:"/path with spaces/updawg" "serve" "-D" "/home/my & \"test\" %%i $USER" "-C" "work"`) {
		t.Fatal(linux.content())
	}
	other, e := definition("linux", "/cfg", mac.args[0], "/other/contexts/work", "work")
	if e != nil || other.file == linux.file {
		t.Fatal("service name collision", e)
	}
}

func TestManagedLifecycle(t *testing.T) {
	for _, platform := range []string{"darwin", "linux"} {
		t.Run(platform, func(t *testing.T) {
			d, s := fixture(t, platform)
			t.Setenv("UPDAWG_SERVICE", d.label)
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			var stop context.CancelFunc
			var starts int
			var enabled bool
			done := make(chan error, 1)
			shutdown := func() {
				if stop == nil {
					return
				}
				stop()
				stop = nil
				if err := <-done; !errors.Is(err, context.Canceled) {
					t.Errorf("daemon: %v", err)
				}
			}
			defer shutdown()
			d.run = func(_ context.Context, tool string, args ...string) (string, error) {
				if platform == "linux" {
					if tool != "systemctl" || args[0] != "--user" {
						t.Fatal(tool, args)
					}
					args = args[1:]
				} else if tool != "launchctl" {
					t.Fatal(tool)
				}
				switch args[0] {
				case "bootstrap", "start":
					if stop != nil {
						t.Fatal("duplicate start")
					}
					starts++
					var c context.Context
					c, stop = context.WithCancel(ctx)
					go func() { done <- device.Serve(c, s) }()
				case "bootout", "stop":
					shutdown()
				case "is-enabled":
					if enabled {
						return "enabled", nil
					}
					return "disabled", errors.New("disabled")
				case "enable":
					enabled = true
				case "disable":
					enabled = false
				case "print", "daemon-reload":
				default:
					t.Fatal(args)
				}
				return "", nil
			}
			for _, step := range []struct {
				action             string
				running, installed bool
				starts             int
			}{
				{"status", false, false, 0},
				{"start", true, false, 1}, {"start", true, false, 1},
				{"install", true, true, 1}, {"install", true, true, 1},
				{"restart", true, true, 2}, {"stop", false, true, 2},
				{"start", true, true, 3}, {"uninstall", false, false, 3},
				{"uninstall", false, false, 3}, {"install", true, true, 4},
				{"uninstall", false, false, 4},
			} {
				got, e := d.control(ctx, s, step.action)
				if e != nil || got.Running != step.running || got.Managed != step.running || got.Connected != step.running || got.Installed != step.installed || starts != step.starts {
					t.Fatalf("%+v got %+v starts=%d err=%v", step, got, starts, e)
				}
			}
			if _, e := os.Stat(d.file); !os.IsNotExist(e) || enabled {
				t.Fatal("service still installed")
			}
			if _, e := os.Stat(filepath.Join(s.Dir, "archive.db")); e != nil {
				t.Fatal(e)
			}
		})
	}
}

func TestForegroundProtected(t *testing.T) {
	d, s := fixture(t, "darwin")
	t.Setenv("UPDAWG_SERVICE", "")
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	done := make(chan error, 1)
	go func() { done <- device.Serve(ctx, s) }()
	defer func() { cancel(); <-done }()
	for {
		state, err := d.control(ctx, s, "status")
		if err != nil {
			t.Fatal(err)
		}
		if state.Running && !state.Managed {
			break
		}
		if ctx.Err() != nil {
			t.Fatal(ctx.Err())
		}
		time.Sleep(10 * time.Millisecond)
	}
	for _, op := range []string{"start", "stop", "restart", "install", "uninstall"} {
		if _, err := d.control(ctx, s, op); err == nil || !strings.Contains(err.Error(), "foreground") {
			t.Fatal(op, err)
		}
	}
}

func TestFailedRegistration(t *testing.T) {
	d, s := fixture(t, "darwin")
	fail := errors.New("launchctl failed")
	d.run = func(context.Context, string, ...string) (string, error) { return "", fail }
	if _, e := d.control(t.Context(), s, "install"); !errors.Is(e, fail) {
		t.Fatal(e)
	}
	for _, path := range []string{d.file, d.temporary} {
		if _, e := os.Stat(path); !os.IsNotExist(e) {
			t.Fatal("left registration", path)
		}
	}
}

func TestProtectUnrelatedFiles(t *testing.T) {
	d, s := fixture(t, "linux")
	if e := os.MkdirAll(filepath.Dir(d.file), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(d.file, []byte("unrelated"), 0600); e != nil {
		t.Fatal(e)
	}
	for _, op := range []string{"install", "uninstall"} {
		if _, e := d.control(t.Context(), s, op); e == nil {
			t.Fatal(op)
		}
	}
	b, e := os.ReadFile(d.file)
	if e != nil || string(b) != "unrelated" {
		t.Fatal("unrelated file changed", e)
	}
}
