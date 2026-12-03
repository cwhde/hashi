// Command pulsesign signs Pulse release binaries (ADR 0003, 08 §6) with two keys, Ed25519 and ML-DSA-65; an agent
// needs both signatures (README invariant 23).
//
//	pulsesign keygen          prints a new Ed25519 private key (base64) to stdout and its public key to stderr
//	pulsesign keygen-mldsa    the same for an ML-DSA-65 key (the private key is its 32-byte seed)
//	pulsesign sign DIR VERSION signs DIR/hashi-pulse-<arch> with $PULSE_SIGNING_KEY into <file>.sig and with
//	                           $PULSE_SIGNING_KEY_MLDSA into <file>.mldsa.sig
//	pulsesign verify DIR VERSION KEYFILE checks both signatures against the public keys in KEYFILE
//	                           (agents/pulse/signing_key.go), so a secret that doesn't match the agent fails the release
package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

// Message is what a signature vouches for; agents/pulse checks the same text.
func Message(version, arch string, sum []byte) []byte {
	return []byte("hashi-pulse " + version + " " + arch + " " + hex.EncodeToString(sum))
}

// MLDSAContext separates these signatures from any other use of the key; agents/pulse uses the same.
const MLDSAContext = "hashi-pulse"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "pulsesign:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	switch {
	case len(args) == 1 && args[0] == "keygen":
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return err
		}
		fmt.Println(base64.StdEncoding.EncodeToString(priv.Seed()))
		fmt.Fprintln(os.Stderr, "public key:", base64.StdEncoding.EncodeToString(pub))
		return nil
	case len(args) == 1 && args[0] == "keygen-mldsa":
		priv, err := mldsa.GenerateKey(mldsa.MLDSA65())
		if err != nil {
			return err
		}
		fmt.Println(base64.StdEncoding.EncodeToString(priv.Bytes()))
		fmt.Fprintln(os.Stderr, "public key:", base64.StdEncoding.EncodeToString(priv.PublicKey().Bytes()))
		return nil
	case len(args) == 3 && args[0] == "sign":
		seed, err := base64.StdEncoding.DecodeString(os.Getenv("PULSE_SIGNING_KEY"))
		if err != nil || len(seed) != ed25519.SeedSize {
			return errors.New("PULSE_SIGNING_KEY must hold the base64 Ed25519 private key")
		}
		key := ed25519.NewKeyFromSeed(seed)
		mseed, err := base64.StdEncoding.DecodeString(os.Getenv("PULSE_SIGNING_KEY_MLDSA"))
		if err != nil || len(mseed) != mldsa.PrivateKeySize {
			return errors.New("PULSE_SIGNING_KEY_MLDSA must hold the base64 ML-DSA-65 private key")
		}
		mkey, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), mseed)
		if err != nil {
			return fmt.Errorf("PULSE_SIGNING_KEY_MLDSA: %w", err)
		}
		for _, arch := range []string{"amd64", "arm64"} {
			file := filepath.Join(args[1], "hashi-pulse-"+arch)
			b, err := os.ReadFile(file) //nolint:gosec // the release's own build output
			if err != nil {
				return err
			}
			sum := sha256.Sum256(b)
			msg := Message(args[2], arch, sum[:])
			msig, err := mkey.Sign(nil, msg, &mldsa.Options{Context: MLDSAContext})
			if err != nil {
				return err
			}
			for name, sig := range map[string][]byte{file + ".sig": ed25519.Sign(key, msg), file + ".mldsa.sig": msig} {
				if err := os.WriteFile(name, []byte(base64.StdEncoding.EncodeToString(sig)+"\n"), 0o644); err != nil { //nolint:gosec // a public signature
					return err
				}
			}
		}
		return nil
	case len(args) == 4 && args[0] == "verify":
		return verify(args[1], args[2], args[3])
	}
	return errors.New("usage: pulsesign keygen | pulsesign keygen-mldsa | pulsesign sign DIR VERSION | pulsesign verify DIR VERSION KEYFILE")
}

var keyConst = regexp.MustCompile(`(?m)^const (releaseKey|releaseKeyMLDSA) = "([A-Za-z0-9+/=]+)"$`)

// verify checks DIR's signatures the way an agent built from KEYFILE will.
func verify(dir, version, keyfile string) error {
	src, err := os.ReadFile(keyfile) //nolint:gosec // the repo's own key file
	if err != nil {
		return err
	}
	keys := map[string][]byte{}
	for _, m := range keyConst.FindAllStringSubmatch(string(src), -1) {
		if keys[m[1]], err = base64.StdEncoding.DecodeString(m[2]); err != nil {
			return fmt.Errorf("%s: %w", m[1], err)
		}
	}
	if len(keys["releaseKey"]) != ed25519.PublicKeySize {
		return errors.New(keyfile + ": no Ed25519 releaseKey")
	}
	mpub, err := mldsa.NewPublicKey(mldsa.MLDSA65(), keys["releaseKeyMLDSA"])
	if err != nil {
		return fmt.Errorf("%s: releaseKeyMLDSA: %w", keyfile, err)
	}
	for _, arch := range []string{"amd64", "arm64"} {
		file := filepath.Join(dir, "hashi-pulse-"+arch)
		b, err := os.ReadFile(file) //nolint:gosec // the release's own build output
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		msg := Message(version, arch, sum[:])
		sig, err := readSig(file + ".sig")
		if err != nil {
			return err
		}
		if !ed25519.Verify(ed25519.PublicKey(keys["releaseKey"]), msg, sig) {
			return errors.New(file + ".sig does not match the agent's Ed25519 key")
		}
		if sig, err = readSig(file + ".mldsa.sig"); err != nil {
			return err
		}
		if mldsa.Verify(mpub, msg, sig, &mldsa.Options{Context: MLDSAContext}) != nil {
			return errors.New(file + ".mldsa.sig does not match the agent's ML-DSA key")
		}
	}
	return nil
}

func readSig(name string) ([]byte, error) {
	raw, err := os.ReadFile(name) //nolint:gosec // the release's own output
	if err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(string(bytes.TrimSpace(raw)))
}
