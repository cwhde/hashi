package httpapi

import (
	"context"
	"errors"
	"fmt"

	"git.juzo.io/juzo/hashi/internal/audit"
	"git.juzo.io/juzo/hashi/internal/clientip"
	"git.juzo.io/juzo/hashi/internal/firewall"
	"git.juzo.io/juzo/hashi/internal/httpapi/gen"
	"git.juzo.io/juzo/hashi/internal/settings"
	"git.juzo.io/juzo/hashi/internal/store/db"
	hsync "git.juzo.io/juzo/hashi/internal/sync"
	"git.juzo.io/juzo/hashi/internal/traefik"
)

func (s *Server) lockdownBody(ctx context.Context, level int) gen.Lockdown {
	ri := info(ctx)
	return gen.Lockdown{Level: gen.LockdownLevel(level), PrivateSource: ri.ip.IsValid() && clientip.Private(ri.ip),
		SignInReady: s.SSO != nil && s.SSO.DefaultProviderID(ctx) != ""}
}

func (s *Server) GetLockdown(ctx context.Context, _ gen.GetLockdownRequestObject) (gen.GetLockdownResponseObject, error) {
	v, err := settings.Get[settings.Lockdown](ctx, s.Store.R)
	if err != nil {
		return nil, err
	}
	return gen.GetLockdown200JSONResponse(s.lockdownBody(ctx, v.Level)), nil
}

// lockdownSubjects are the notification subjects per level.
var lockdownSubjects = map[int]string{
	settings.LockdownOff:    "Lockdown off",
	settings.LockdownSignIn: "Lockdown level 1: sign-in for everything public",
	settings.LockdownClosed: "Lockdown level 2: public ports closed",
}

// PutLockdown switches the level (06 §19.4): stored, audited and notified in one transaction, then every managed
// firewall host and Traefik host is planned and its plan applied at once. The switch is the approval.
func (s *Server) PutLockdown(ctx context.Context, req gen.PutLockdownRequestObject) (gen.PutLockdownResponseObject, error) {
	ri := info(ctx)
	level := int(req.Body.Level)
	body := s.lockdownBody(ctx, level)
	switch {
	case level >= settings.LockdownSignIn && !body.SignInReady:
		return nil, conflict("Level 1 needs a default sign-in provider.")
	case level == settings.LockdownClosed && !body.PrivateSource:
		// The person switching keeps the path they are on (06 §19.3).
		return nil, forbidden("Level 2 can only be turned on from a private network.")
	}
	cur, err := settings.Get[settings.Lockdown](ctx, s.Store.R)
	if err != nil {
		return nil, err
	}
	v := settings.Lockdown{Level: level}
	if cur.Level != level {
		err = s.Store.Tx(ctx, func(q *db.Queries) error {
			if err := settings.Put(ctx, q, v); err != nil {
				return err
			}
			if err := s.Audit.Record(ctx, q, audit.Event{Actor: s.actor(ri), Action: "lockdown.switched", IP: ri.ipString(),
				Detail: map[string]any{"from": cur.Level, "to": level}}); err != nil {
				return err
			}
			if s.Notify == nil {
				return nil
			}
			kind := "lockdown_on"
			if level == settings.LockdownOff {
				kind = "lockdown_off"
			}
			return s.Notify.Event(ctx, q, kind, lockdownSubjects[level], fmt.Sprintf("Switched by %s from level %d.", s.actor(ri), cur.Level))
		})
		if err != nil {
			return nil, err
		}
		if s.Settings != nil {
			s.Settings.Notify(v)
		}
	}
	plans, err := s.lockdownApply(ctx)
	if err != nil {
		s.Log.Warn("lockdown plans", "err", err)
	}
	out := gen.PutLockdown200JSONResponse{Lockdown: body, Plans: make([]gen.SyncPlan, 0, len(plans))}
	for _, p := range plans {
		out.Plans = append(out.Plans, s.planBody(ctx, p))
	}
	return out, nil
}

// lockdownApply plans every managed firewall host and installed Traefik host, then approves and applies what waits for
// approval: the switch is the approval (06 §19.4). Firewall plans run under the rescue timer like any other.
func (s *Server) lockdownApply(ctx context.Context) ([]*hsync.Plan, error) {
	if s.Sync == nil {
		return nil, nil
	}
	ri := info(ctx)
	actor := s.actor(ri)
	var errs []error
	if s.Firewall != nil {
		if _, err := s.Firewall.PlanAll(ctx, s.Sync, actor); err != nil {
			errs = append(errs, err)
		}
	}
	if s.Traefik != nil {
		if err := s.Traefik.PlanAll(ctx, s.Sync, actor); err != nil {
			errs = append(errs, err)
		}
	}
	open, err := s.Sync.Open(ctx)
	if err != nil {
		return nil, errors.Join(append(errs, err)...)
	}
	var out []*hsync.Plan
	for _, p := range open {
		if (p.Subsystem != firewall.Subsystem && p.Subsystem != traefik.Subsystem) ||
			(p.Status != hsync.StatusPending && p.Status != hsync.StatusApproved) {
			continue
		}
		if p.Status == hsync.StatusPending {
			if err := s.Sync.Approve(ctx, p.ID, actor, ri.ipString()); err != nil {
				errs = append(errs, err)
				continue
			}
		}
		done, err := s.Sync.Apply(ctx, p.ID, actor, ri.ipString())
		if err != nil {
			errs = append(errs, fmt.Errorf("%s %s: %w", p.Subsystem, p.Target, err))
		}
		if done != nil {
			out = append(out, done)
		}
	}
	return out, errors.Join(errs...)
}
