// Package daemon manages a per-user service for a single updawg context.
package daemon

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/downstairs-dawgs/updawg/internal/inbox"
)

type runner func(context.Context, string, ...string) (string, error)

type service struct {
	platform, label, domain string
	file, temporary         string
	args                    []string
	run                     runner
}

func newService(s *inbox.Store) (service, error) {
	bin, err := os.Executable()
	if err != nil {
		return service{}, err
	}
	root, err := filepath.EvalSymlinks(filepath.Dir(filepath.Dir(s.Dir)))
	if err != nil {
		return service{}, err
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return service{}, err
	}
	if runtime.GOOS == "darwin" {
		home, err := os.UserHomeDir()
		if err != nil {
			return service{}, err
		}
		config = filepath.Join(home, "Library")
	}
	return definition(runtime.GOOS, config, bin, filepath.Join(root, "contexts", s.Name), s.Name)
}

func definition(platform, config, bin, dir, name string) (service, error) {
	if !filepath.IsAbs(config) || !filepath.IsAbs(dir) || !filepath.IsAbs(bin) || strings.ContainsAny(bin+dir, "\x00\r\n") {
		return service{}, errors.New("service paths must be absolute and single-line")
	}
	// Different -D roots can contain contexts with the same name.
	hash := sha256.Sum256([]byte(dir))
	label := fmt.Sprintf("com.downstairs-dawgs.updawg.%x", hash[:10])
	d := service{platform: platform, label: label, run: execute,
		args: []string{bin, "serve", "-D", filepath.Dir(filepath.Dir(dir)), "-C", name}}
	switch platform {
	case "darwin":
		d.domain = fmt.Sprintf("gui/%d", os.Getuid())
		d.file = filepath.Join(config, "LaunchAgents", label+".plist")
		d.temporary = filepath.Join(dir, label+".plist")
	case "linux":
		d.file = filepath.Join(config, "systemd", "user", label+".service")
	default:
		return service{}, errors.New("daemon management requires macOS or Linux")
	}
	return d, nil
}

func execute(ctx context.Context, bin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, args...).CombinedOutput()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return strings.TrimSpace(string(out)), err
}

func (d service) command(ctx context.Context, args ...string) (string, error) {
	bin := "launchctl"
	if d.platform == "linux" {
		bin = "systemctl"
		args = append([]string{"--user"}, args...)
	}
	out, err := d.run(ctx, bin, args...)
	if err != nil {
		return out, fmt.Errorf("%s %s: %w (%s)", bin, args[0], err, out)
	}
	return out, nil
}

func (d service) marker() string {
	if d.platform == "darwin" {
		return "<!-- updawg " + d.label + " -->"
	}
	return "# updawg " + d.label
}

func (d service) content() string {
	var b bytes.Buffer
	if d.platform == "darwin" {
		fmt.Fprintf(&b, `<?xml version="1.0" encoding="UTF-8"?>
%s
<plist version="1.0"><dict>
<key>Label</key><string>%s</string>
<key>ProgramArguments</key><array>
`, d.marker(), d.label)
		for _, arg := range d.args {
			b.WriteString("<string>")
			xml.EscapeText(&b, []byte(arg))
			b.WriteString("</string>\n")
		}
		fmt.Fprintf(&b, `</array>
<key>EnvironmentVariables</key><dict><key>UPDAWG_SERVICE</key><string>%s</string></dict>
<key>RunAtLoad</key><true/>
<key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>
<key>ThrottleInterval</key><integer>15</integer>
<key>ExitTimeOut</key><integer>40</integer>
</dict></plist>
`, d.label)
		return b.String()
	}
	fmt.Fprintf(&b, `%s
[Unit]
Description=updawg WhatsApp daemon

[Service]
Type=exec
Environment=UPDAWG_SERVICE=%s
Restart=on-failure
RestartSec=15
TimeoutStopSec=40
UMask=0077
ExecStart=`, d.marker(), d.label)
	// systemd expands specifiers even inside quotes. The ':' prefix disables
	// environment substitution, including dollar signs in directory names.
	b.WriteByte(':')
	for i, arg := range d.args {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(strconv.Quote(strings.ReplaceAll(arg, "%", "%%")))
	}
	b.WriteString("\n\n[Install]\nWantedBy=default.target\n")
	return b.String()
}

// Only replace or remove definitions generated for this context.
func (d service) owned(path string) (bool, error) {
	if path == "" {
		return false, nil
	}
	st, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !st.Mode().IsRegular() {
		return false, fmt.Errorf("refusing non-regular service file %s", path)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	if !bytes.Contains(body, []byte(d.marker()+"\n")) {
		return false, fmt.Errorf("refusing unrelated service file %s", path)
	}
	return true, nil
}

func (d service) write(path string) error {
	if _, err := d.owned(path); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".updawg-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(d.content())
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func (d service) remove(path string) error {
	ok, err := d.owned(path)
	if err != nil || !ok {
		return err
	}
	return os.Remove(path)
}

func (d service) installed(ctx context.Context) (bool, error) {
	ok, err := d.owned(d.file)
	if err != nil || !ok || d.platform == "darwin" {
		return ok, err
	}
	out, err := d.command(ctx, "is-enabled", filepath.Base(d.file))
	switch out {
	case "enabled":
		return true, nil
	case "disabled", "enabled-runtime":
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return false, fmt.Errorf("unexpected systemd enablement state %q", out)
}

func (d service) start(ctx context.Context, installed bool) error {
	if d.platform == "darwin" {
		path := d.temporary
		if installed {
			path = d.file
		}
		if err := d.write(path); err != nil {
			return err
		}
		_, err := d.command(ctx, "bootstrap", d.domain, path)
		if err != nil && !installed {
			return errors.Join(err, d.remove(path))
		}
		return err
	}
	if err := d.write(d.file); err != nil {
		return err
	}
	if _, err := d.command(ctx, "daemon-reload"); err != nil {
		return err
	}
	_, err := d.command(ctx, "start", filepath.Base(d.file))
	return err
}

// Enable login startup only after the local socket answers. Promoting a
// running service must not disconnect the linked device.
func (d service) enable(ctx context.Context) error {
	if d.platform == "darwin" {
		if err := d.write(d.file); err != nil {
			return err
		}
		return d.remove(d.temporary)
	}
	_, err := d.command(ctx, "enable", filepath.Base(d.file))
	return err
}

func (d service) stop(ctx context.Context) error {
	declared, err := d.owned(d.file)
	if err != nil {
		return err
	}
	transient, err := d.owned(d.temporary)
	if err != nil {
		return err
	}
	if !declared && !transient {
		return nil
	}
	if d.platform == "darwin" {
		target := d.domain + "/" + d.label
		if _, err := d.command(ctx, "print", target); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 113 {
				return err
			}
		} else if _, err := d.command(ctx, "bootout", target); err != nil {
			return err
		}
		return d.remove(d.temporary)
	}
	_, err = d.command(ctx, "stop", filepath.Base(d.file))
	return err
}

func (d service) uninstall(ctx context.Context) error {
	ok, err := d.owned(d.file)
	if err != nil || !ok {
		return err
	}
	if d.platform == "darwin" {
		return d.remove(d.file)
	}
	if _, err = d.command(ctx, "disable", filepath.Base(d.file)); err != nil {
		return err
	}
	if err = d.remove(d.file); err != nil {
		return err
	}
	_, err = d.command(ctx, "daemon-reload")
	return err
}
