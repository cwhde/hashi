package settings

// Lockdown levels (06 §19). Each level includes the one below.
const (
	LockdownOff = 0
	// LockdownSignIn: every public request needs an edge session; public TCP/UDP ports are closed.
	LockdownSignIn = 1
	// LockdownClosed: every public port forward is closed as well.
	LockdownClosed = 2
)

// Lockdown is the one global switch for the day a hole is published and there's no fix yet (06 §19). It has no
// per-service exceptions.
type Lockdown struct {
	Level int `json:"level"`
}

// Key names the row.
func (Lockdown) Key() string { return "lockdown" }

// Validate checks the level.
func (l Lockdown) Validate() error {
	if l.Level < LockdownOff || l.Level > LockdownClosed {
		return invalid("lockdown level is 0, 1 or 2")
	}
	return nil
}
