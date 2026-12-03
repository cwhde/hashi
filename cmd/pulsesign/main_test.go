package main

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSign(t *testing.T) {
	dir := t.TempDir()
	for _, a := range []string{"amd64", "arm64"} {
		if err := os.WriteFile(filepath.Join(dir, "hashi-pulse-"+a), []byte("binary "+a), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	pub, priv, _ := ed25519.GenerateKey(nil)
	t.Setenv("PULSE_SIGNING_KEY", base64.StdEncoding.EncodeToString(priv.Seed()))
	mpriv, _ := mldsa.GenerateKey(mldsa.MLDSA65())
	t.Setenv("PULSE_SIGNING_KEY_MLDSA", base64.StdEncoding.EncodeToString(mpriv.Bytes()))
	if err := run([]string{"sign", dir, "v1.2.3"}); err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{"amd64", "arm64"} {
		raw, _ := os.ReadFile(filepath.Join(dir, "hashi-pulse-"+a+".sig"))
		sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
		sum := sha256.Sum256([]byte("binary " + a))
		if err != nil || !ed25519.Verify(pub, Message("v1.2.3", a, sum[:]), sig) {
			t.Fatalf("%s: signature does not verify", a)
		}
		raw, _ = os.ReadFile(filepath.Join(dir, "hashi-pulse-"+a+".mldsa.sig"))
		msig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
		if err != nil || mldsa.Verify(mpriv.PublicKey(), Message("v1.2.3", a, sum[:]), msig, &mldsa.Options{Context: MLDSAContext}) != nil {
			t.Fatalf("%s: ML-DSA signature does not verify", a)
		}
	}
	keyfile := filepath.Join(dir, "signing_key.go")
	writeKeys := func(ed ed25519.PublicKey, ml []byte) {
		src := "package main\n\nconst releaseKey = \"" + base64.StdEncoding.EncodeToString(ed) + "\"\n\nconst releaseKeyMLDSA = \"" + base64.StdEncoding.EncodeToString(ml) + "\"\n"
		if err := os.WriteFile(keyfile, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeKeys(pub, mpriv.PublicKey().Bytes())
	if err := run([]string{"verify", dir, "v1.2.3", keyfile}); err != nil {
		t.Fatalf("verify: %v", err)
	}
	other, _ := mldsa.GenerateKey(mldsa.MLDSA65())
	writeKeys(pub, other.PublicKey().Bytes())
	if err := run([]string{"verify", dir, "v1.2.3", keyfile}); err == nil {
		t.Fatal("a secret that doesn't match the agent's ML-DSA key must fail")
	}
	writeKeys(pub, mpriv.PublicKey().Bytes())
	if err := run([]string{"verify", dir, "v1.2.4", keyfile}); err == nil {
		t.Fatal("another version must fail")
	}
	t.Setenv("PULSE_SIGNING_KEY_MLDSA", "")
	if err := run([]string{"sign", dir, "v1"}); err == nil {
		t.Fatal("signing without the ML-DSA key must fail")
	}
	t.Setenv("PULSE_SIGNING_KEY_MLDSA", base64.StdEncoding.EncodeToString(mpriv.Bytes()))
	t.Setenv("PULSE_SIGNING_KEY", "")
	if err := run([]string{"sign", dir, "v1"}); err == nil {
		t.Fatal("signing without a key must fail")
	}
}
