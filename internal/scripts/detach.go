package scripts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"sort"

	"git.juzo.io/juzo/hashi/internal/audit"
	"git.juzo.io/juzo/hashi/internal/store/db"
)

// A host leaves the scripts when its login goes or the host is deleted (09 §1). Each script it runs is touched one way.
const (
	EffectOff     = "off"     // the host was its only listed host: the script turns off
	EffectDropped = "dropped" // it lists other hosts too: this one leaves its list
	EffectStops   = "stops"   // a script for every host: it no longer runs there
)

// Impact is one script a host leaving touches.
type Impact struct {
	ID, Name, Effect string
}

// Impacts lists the scripts that run on the host now (enabled, targeting it), by name.
func (s *Service) Impacts(ctx context.Context, hostID string) ([]Impact, error) {
	all, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	hosts, err := s.st.R.ListFirewallHosts(ctx)
	if err != nil {
		return nil, err
	}
	out := []Impact{}
	for _, sc := range all {
		if sc.Enabled == 0 || !slices.Contains(sc.targets(hosts), hostID) {
			continue
		}
		out = append(out, Impact{ID: sc.ID, Name: sc.Name, Effect: impactOf(sc, hostID)})
	}
	return out, nil
}

func impactOf(sc Script, hostID string) string {
	switch {
	case sc.AllHosts == 1:
		return EffectStops
	case len(sc.Hosts) == 1 && sc.Hosts[0] == hostID:
		return EffectOff
	default:
		return EffectDropped
	}
}

// Clear takes every Hashi script off the host over SSH: timers disabled first, then the files and the manifest go, and
// the manifest is read back to prove it is gone. Only what the manifest lists is Hashi's, so nothing else is touched.
func (s *Service) Clear(ctx context.Context, hostID string) error {
	h, err := s.dial(ctx, hostID)
	if err != nil {
		return err
	}
	defer func() { _ = h.Close() }()
	b, err := h.ReadFile(Manifest)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", Manifest, err)
	}
	var man ManifestDoc
	if err := json.Unmarshal(b, &man); err != nil {
		return fmt.Errorf("%s is not Hashi's manifest: %w", Manifest, err)
	}
	paths := make([]string, 0, len(man.Files))
	for p := range man.Files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	if man.Files == nil {
		man.Files = map[string]string{}
	}
	if err := (sub{s}).removeAfterDisable(ctx, h, man.Timers, append(paths, Manifest), man); err != nil {
		return err
	}
	if _, err := h.ReadFile(Manifest); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s is still on the host after removing it", Manifest)
	}
	return nil
}

// Detach takes the host out of every script's list (09 §1): a script left with no listed host turns off. A script for
// every host needs no change: a host without a login is not one of its targets. filesLeft records that Clear could not
// reach the host and the admin went ahead anyway.
func (s *Service) Detach(ctx context.Context, actor, ip, hostID string, filesLeft bool) error {
	imp, err := s.Impacts(ctx, hostID)
	if err != nil {
		return err
	}
	all, err := s.List(ctx)
	if err != nil {
		return err
	}
	now := s.now().UnixMilli()
	return s.st.Tx(ctx, func(q *db.Queries) error {
		for _, sc := range all {
			if sc.AllHosts == 1 || !slices.Contains(sc.Hosts, hostID) {
				continue
			}
			if err := q.DeleteScriptTarget(ctx, db.DeleteScriptTargetParams{ScriptID: sc.ID, HostID: hostID}); err != nil {
				return err
			}
			if len(sc.Hosts) == 1 && sc.Enabled == 1 {
				if err := q.SetScriptEnabled(ctx, db.SetScriptEnabledParams{Enabled: 0, UpdatedAt: now, ID: sc.ID}); err != nil {
					return err
				}
			}
		}
		if len(imp) == 0 && !filesLeft {
			return nil
		}
		names := map[string]string{}
		for _, i := range imp {
			names[i.Name] = i.Effect
		}
		return s.audit.Record(ctx, q, audit.Event{Actor: actor, Action: "script.host_detached", IP: ip,
			Target: "firewall_host:" + hostID, Outcome: audit.Success,
			Detail: map[string]any{"scripts": names, "files_left": filesLeft}})
	})
}

// HostChanged plans the host again after its login was added or changed: the scripts for it go there (09 §1). A host
// no enabled script runs on gets no plan: the runner alone is nothing the admin asked for.
func (s *Service) HostChanged(ctx context.Context, hostID, actor string) {
	if imp, err := s.Impacts(ctx, hostID); err != nil || len(imp) == 0 {
		return
	}
	s.replan(ctx, []string{hostID}, actor)
}
