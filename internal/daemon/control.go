package daemon

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/downstairs-dawgs/updawg/internal/device"
	"github.com/downstairs-dawgs/updawg/internal/inbox"
)

type Status struct {
	Installed bool   `json:"installed"`
	Running   bool   `json:"running"`
	Managed   bool   `json:"managed"`
	Connected bool   `json:"connected"`
	Service   string `json:"service"`
}

func (d service) probe(ctx context.Context, s *inbox.Store) (Status, error) {
	state := Status{Service: d.label}
	probe, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	res, err := device.Call(probe, s, device.Request{Op: "status"})
	if errors.Is(err, device.ErrUnavailable) {
		return state, nil
	}
	if err != nil {
		return state, fmt.Errorf("daemon status: %w", err)
	}
	state.Running = true
	state.Connected = res.Connected
	state.Managed = res.Service == d.label
	return state, nil
}

func (d service) wait(ctx context.Context, s *inbox.Store, running bool) (Status, error) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		state, err := d.probe(ctx, s)
		if err == nil && state.Running == running {
			if running {
				if !state.Managed {
					return state, errors.New("another server owns the session")
				}
				return state, nil
			}
			// launchd may return from bootout before the old process releases its lock.
			unlock, e := device.Lock(s, "session")
			if e == nil {
				unlock()
				return state, nil
			}
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return Status{}, fmt.Errorf("waiting for %s (running=%t): %w", d.label, running, ctx.Err())
		}
	}
}

func Control(ctx context.Context, s *inbox.Store, action string) (Status, error) {
	d, err := newService(s)
	if err != nil {
		return Status{}, err
	}
	return d.control(ctx, s, action)
}

func (d service) control(ctx context.Context, s *inbox.Store, action string) (Status, error) {
	if action != "status" {
		unlock, err := device.Lock(s, "daemon")
		if err != nil {
			return Status{}, err
		}
		defer unlock()
	}
	state, err := d.probe(ctx, s)
	if err != nil {
		return state, err
	}
	state.Installed, err = d.installed(ctx)
	if err != nil || action == "status" {
		return state, err
	}
	if state.Running && !state.Managed {
		return state, errors.New("foreground serve owns this context; stop it with Ctrl+C before managing the daemon")
	}
	switch action {
	case "start", "install":
		if state.Running {
			return d.finish(ctx, state, action)
		}
	case "restart", "stop", "uninstall":
	default:
		return state, errors.New("unknown daemon action")
	}
	// Unload inactive registrations too, including failed or throttled jobs.
	if err = d.stop(ctx); err != nil {
		return state, err
	}
	if _, err = d.wait(ctx, s, false); err != nil {
		return state, err
	}
	state.Running = false
	state.Managed = false
	state.Connected = false
	switch action {
	case "stop":
		return state, nil
	case "uninstall":
		if err = d.uninstall(ctx); err != nil {
			return state, err
		}
		state.Installed = false
		return state, nil
	}
	if !s.Demo {
		paired, e := device.Auth(ctx, s, "status")
		if e != nil {
			return state, e
		}
		if !paired {
			return state, errors.New("pair with auth login before starting the daemon")
		}
	}
	installed := state.Installed
	if err = d.start(ctx, installed); err != nil {
		return state, err
	}
	state, err = d.wait(ctx, s, true)
	if err != nil {
		if !installed {
			err = errors.Join(err, d.stop(context.WithoutCancel(ctx)))
		}
		return state, err
	}
	state.Installed = installed
	return d.finish(ctx, state, action)
}

func (d service) finish(ctx context.Context, state Status, action string) (Status, error) {
	if action == "install" && !state.Installed {
		if err := d.enable(ctx); err != nil {
			return state, err
		}
		enabled, err := d.installed(ctx)
		if err != nil {
			return state, err
		}
		if !enabled {
			return state, errors.New("daemon started but login startup is disabled")
		}
		state.Installed = true
	}
	return state, nil
}
