package httpapi

import (
	"context"
	"sync/atomic"

	"git.juzo.io/juzo/hashi/internal/settings"
)

// LockdownCache keeps the lockdown level forward auth reads on every request (06 §19).
type LockdownCache struct {
	level atomic.Int32
	set   atomic.Bool
}

// Set replaces the cached level.
func (c *LockdownCache) Set(v settings.Lockdown) {
	c.level.Store(int32(v.Level)) //nolint:gosec // 0, 1 or 2 (settings.Lockdown.Validate)
	c.set.Store(true)
}

// lockdownLevel is the current level. A level that can't be read counts as Level 1: forward auth never opens up
// because a read failed.
func (s *Server) lockdownLevel(ctx context.Context) int {
	if s.Lockdown != nil && s.Lockdown.set.Load() {
		return int(s.Lockdown.level.Load())
	}
	v, err := settings.Get[settings.Lockdown](ctx, s.Store.R)
	if err != nil {
		s.Log.Error("lockdown level", "err", err)
		return settings.LockdownSignIn
	}
	return v.Level
}
