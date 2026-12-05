// Package firewalltest is an in-memory firewall host for tests, `make dev` and the E2E suite: it answers the probe from
// a captured fixture (testdata/contracts/firewall), keeps written files, "loads" the table when nft runs it, and
// reports NetBird as connected. Nothing here touches a real host.
package firewalltest

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"git.juzo.io/juzo/hashi/internal/firewall"
	"git.juzo.io/juzo/hashi/internal/scripts"
	"git.juzo.io/juzo/hashi/internal/sshx"
)

// Host is one fake firewall host; every address reaches it.
type Host struct {
	mu        sync.Mutex
	probe     string
	key       sshx.HostKey
	rawKey    []byte
	files     map[string][]byte
	loaded    []byte // the table nft last loaded
	ran       []string
	stateFile string
}

type hostState struct {
	RawKey []byte            `json:"raw_key"`
	Files  map[string][]byte `json:"files"`
	Loaded []byte            `json:"loaded,omitempty"`
}

// NewHost returns a host whose probe prints probe (a testdata/contracts/firewall fixture).
func NewHost(probe string) (*Host, error) {
	return NewHostWithState(probe, "")
}

// NewHostWithState returns a fake host whose SSH key, files, and loaded nft table persist to stateFile (when non-empty).
func NewHostWithState(probe, stateFile string) (*Host, error) {
	if stateFile != "" {
		if data, err := os.ReadFile(stateFile); err == nil { //nolint:gosec // dev-only state path in cfg.DataDir
			var st hostState
			if err := json.Unmarshal(data, &st); err == nil && len(st.RawKey) > 0 {
				hk, err := sshx.ParseHostKey(st.RawKey)
				if err != nil {
					return nil, err
				}
				if st.Files == nil {
					st.Files = map[string][]byte{}
				}
				return &Host{probe: probe, key: hk, rawKey: st.RawKey, files: st.Files, loaded: st.Loaded, stateFile: stateFile}, nil
			}
		}
	}
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	sp, err := ssh.NewPublicKey(pub)
	if err != nil {
		return nil, err
	}
	raw := sp.Marshal()
	hk, err := sshx.ParseHostKey(raw)
	if err != nil {
		return nil, err
	}
	h := &Host{probe: probe, key: hk, rawKey: raw, files: map[string][]byte{}, stateFile: stateFile}
	h.saveLocked()
	return h, nil
}

func (h *Host) saveLocked() {
	if h.stateFile == "" {
		return
	}
	b, err := json.Marshal(hostState{RawKey: h.rawKey, Files: h.files, Loaded: h.loaded})
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(h.stateFile), 0o700)
	tmp := h.stateFile + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, h.stateFile)
	}
}

// Scan returns the host key, like sshx.Scan.
func (h *Host) Scan(context.Context, string, time.Duration) (sshx.HostKey, error) { return h.key, nil }

// Key is the host key (tests pin it directly).
func (h *Host) Key() sshx.HostKey { return h.key }

// Connect logs in when the pinned key is this host's, like sshx.Dial.
func (h *Host) Connect(_ context.Context, c sshx.Config) (firewall.Conn, error) {
	if c.Pinned.Fingerprint != h.key.Fingerprint {
		return nil, sshx.ErrHostKeyMismatch
	}
	return conn{h}, nil
}

// Ran returns the commands run so far.
func (h *Host) Ran() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.ran...)
}

// Loaded is the table the host holds now (nil before the first apply).
func (h *Host) Loaded() []byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.loaded
}

type conn struct{ h *Host }

func (conn) Close() error { return nil }

func (c conn) Run(_ context.Context, cmd string, _ io.Reader) (sshx.Result, error) {
	h := c.h
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ran = append(h.ran, cmd)
	ok := func(out string) (sshx.Result, error) { return sshx.Result{Stdout: []byte(out)}, nil }
	switch {
	case cmd == firewall.ProbeCommand:
		return ok(h.probe)
	case cmd == `echo "$SSH_CONNECTION"`:
		return ok("10.32.0.6 50122 198.18.3.1 22\n")
	case cmd == firewall.SetupRulesetCommand:
		return ok("### nft -j list ruleset\n{\"nftables\": [{\"metainfo\": {\"json_schema_version\": 1}}]}\n")
	case cmd == "netbird status --json":
		return ok(`{"daemonVersion":"0.81.3","netbirdIp":"10.31.0.1/16","usesKernelInterface":true,"wireguardPort":51820,` +
			`"management":{"connected":true},"signal":{"connected":true}}`)
	case cmd == "nft list tables":
		if h.loaded == nil {
			return ok("")
		}
		return ok("table inet " + firewall.TableName + "\n")
	case strings.HasPrefix(cmd, "systemctl is-enabled "+firewall.UnitName):
		if _, ok := h.files[firewall.UnitFile]; !ok {
			return sshx.Result{Stdout: []byte("disabled\n"), ExitCode: 1}, nil
		}
		return ok("enabled\n")
	case strings.HasSuffix(cmd, " -j list table inet "+firewall.TableName):
		if h.loaded == nil {
			return sshx.Result{ExitCode: 1, Stderr: []byte("Error: No such file or directory")}, nil
		}
		return sshx.Result{Stdout: h.loaded}, nil // a rendered batch reads like a listing for Verify
	case strings.HasSuffix(cmd, " -j -f "+firewall.TableFile):
		h.loaded = h.files[firewall.TableFile]
		h.saveLocked()
		return ok("")
	case strings.HasPrefix(cmd, "systemctl is-enabled "+scripts.UnitPrefix):
		return ok("enabled\n")
	case strings.HasPrefix(cmd, "systemctl is-active "+scripts.UnitPrefix):
		return ok("active\n")
	case strings.HasPrefix(cmd, "rm -f '"):
		for _, f := range strings.Split(strings.TrimPrefix(cmd, "rm -f "), " ") {
			delete(h.files, strings.Trim(strings.ReplaceAll(f, `'\''`, "'"), "'"))
		}
		h.saveLocked()
		return ok("")
	case strings.HasPrefix(cmd, "find "+scripts.Spool+" "):
		var out []string
		for p := range h.files {
			if strings.HasPrefix(p, scripts.Spool+"/") && strings.HasSuffix(p, ".done") {
				out = append(out, p)
			}
		}
		slices.Sort(out)
		return ok(strings.Join(out, "\n"))
	case strings.HasPrefix(cmd, scripts.Wrapper+" "):
		f := strings.Fields(cmd)
		if _, installed := h.files[scripts.Dir+"/"+f[1]+".sh"]; !installed {
			return sshx.Result{Stdout: []byte("run.sh: " + f[1] + " is not installed\n"), ExitCode: 2}, nil
		}
		return ok("fake run of " + f[1] + "\n")
	}
	return ok("") // sysctl, systemctl, systemd-run: succeed
}

// Put writes a file on the host as if something there had (a scheduled run's spool, a foreign file).
func (h *Host) Put(p string, data []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.files[p] = append([]byte(nil), data...)
	h.saveLocked()
}

// File reads a file on the host; ok is false when it is missing.
func (h *Host) File(p string) ([]byte, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	b, ok := h.files[p]
	return b, ok
}

func (c conn) ReadFile(p string) ([]byte, error) {
	c.h.mu.Lock()
	defer c.h.mu.Unlock()
	b, ok := c.h.files[p]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return b, nil
}

func (c conn) WriteFileAtomic(p string, data []byte, _ fs.FileMode) (bool, error) {
	if p == "" {
		return false, errors.New("empty path")
	}
	c.h.mu.Lock()
	defer c.h.mu.Unlock()
	c.h.files[p] = append([]byte(nil), data...)
	c.h.saveLocked()
	return true, nil
}

func (conn) MkdirAll(string, fs.FileMode) error { return nil }
