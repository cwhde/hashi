// Package certs is Hashi's ACME client (03-dns.md §5.3): one account, DNS-01 through the DNS provider adapter,
// certificate keys in the vault, issue and renewal as `certificates` plans run by the certificates.renew job, and
// distribution through each Traefik host's `traefik` plan.
package certs

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"git.juzo.io/juzo/hashi/internal/secrets"
)

// ACME directories Hashi offers (testdata/contracts/acme/). "custom" takes any URL (tests, other CAs).
var Directories = map[string]string{
	"gts":         "https://dv.acme-v02.api.pki.goog/directory",
	"letsencrypt": "https://acme-v02.api.letsencrypt.org/directory",
}

// Renewal windows (03 §5.3): renew 30 days before expiry; warn at 21 days left, critical at 7. After a failed attempt
// the hourly job waits RetryAfter before trying again on its own (Renew now always tries).
const (
	RenewBefore    = 30 * 24 * time.Hour
	WarnBefore     = 21 * 24 * time.Hour
	CriticalBefore = 7 * 24 * time.Hour
	RetryAfter     = 4 * time.Hour
)

// JobInterval is how often certificates.renew runs. It plans nothing while every certificate is valid and not due.
const JobInterval = time.Hour

// Want is one certificate Hashi needs: its stable name and the SANs it covers.
type Want struct {
	Name  string
	Names []string
}

// Desired is the certificate set (03 §5.3): one certificate named after the root with the root, `*.<root>` and one
// wildcard per deeper parent of a served host name (`fra1.ns.<root>` needs `*.ns.<root>`). A host whose parent lies
// outside the managed zone (a custom name at the zone apex) is listed itself. Hosts outside the zone are skipped:
// DNS-01 can only be answered inside it, and service validation refuses them.
func Desired(root, zone string, hosts []string) []Want {
	clean := func(s string) string { return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), ".") }
	root, zone = clean(root), clean(zone)
	if root == "" {
		return nil
	}
	if zone == "" {
		zone = root
	}
	in := func(n string) bool { return n == zone || strings.HasSuffix(n, "."+zone) }
	seen := map[string]bool{root: true, "*." + root: true}
	var extra []string
	for _, h := range hosts {
		h = clean(h)
		if h == "" || !in(h) || h == root {
			continue
		}
		name := h
		if _, parent, ok := strings.Cut(h, "."); ok && in(parent) {
			name = "*." + parent
		}
		if !seen[name] {
			seen[name] = true
			extra = append(extra, name)
		}
	}
	slices.Sort(extra)
	return []Want{{Name: root, Names: append([]string{root, "*." + root}, extra...)}}
}

// Covers reports whether a certificate with names have serves every name in want. A wildcard no longer needed stays
// until the next renewal (03 §5.3: dropped at renewal, never mid-term).
func Covers(have, want []string) bool {
	for _, w := range want {
		if !slices.Contains(have, w) {
			return false
		}
	}
	return true
}

// SameNames reports whether two SAN lists cover the same names, in any order.
func SameNames(a, b []string) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}

// Level is how urgent a certificate's expiry is.
type Level string

// Levels (Overview and notifications use them; "" = fine).
const (
	LevelOK       Level = ""
	LevelWarning  Level = "warning"
	LevelCritical Level = "critical"
	LevelExpired  Level = "expired"
)

// LevelOf is the expiry level of a certificate that is valid until notAfter.
func LevelOf(now, notAfter time.Time) Level {
	left := notAfter.Sub(now)
	switch {
	case left <= 0:
		return LevelExpired
	case left <= CriticalBefore:
		return LevelCritical
	case left <= WarnBefore:
		return LevelWarning
	}
	return LevelOK
}

// Due reports whether a certificate valid until notAfter is inside the renewal window.
func Due(now, notAfter time.Time) bool { return notAfter.Sub(now) <= RenewBefore }

// Issued is a certificate as Hashi stores it.
type Issued struct {
	Names       []string
	CertPEM     []byte // leaf first, then the chain the CA sent
	KeyPEM      secrets.Value
	Issuer      string
	NotBefore   time.Time
	NotAfter    time.Time
	Fingerprint string // sha256 of the leaf DER, hex
}

// Fingerprint is the hex SHA-256 of a DER certificate, the value edges are verified against.
func Fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

// FromChain builds Issued from the DER chain an ACME server returned (leaf first) and the key the CSR was made with.
func FromChain(chain [][]byte, key secrets.Value) (Issued, error) {
	if len(chain) == 0 {
		return Issued{}, errors.New("the CA returned no certificate")
	}
	leaf, err := x509.ParseCertificate(chain[0])
	if err != nil {
		return Issued{}, fmt.Errorf("parse the issued certificate: %w", err)
	}
	var b []byte
	for _, der := range chain {
		b = append(b, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})...)
	}
	issuer := leaf.Issuer.CommonName
	if len(leaf.Issuer.Organization) > 0 {
		issuer = leaf.Issuer.Organization[0] + " " + issuer
	}
	return Issued{Names: leaf.DNSNames, CertPEM: b, KeyPEM: key, Issuer: strings.TrimSpace(issuer),
		NotBefore: leaf.NotBefore, NotAfter: leaf.NotAfter, Fingerprint: Fingerprint(chain[0])}, nil
}

// NewKey creates an ECDSA P-384 key (account and certificate keys) as a PKCS#8 PEM. Not P-256: the NSA's
// 2026-12 advisory accepts only P-384 or larger for ECDSA, and Chrome asks leaf keys to leave P-256. No public CA
// issues ML-DSA certificates yet (docs/bugs.md).
func NewKey() (*ecdsa.PrivateKey, secrets.Value, error) {
	k, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		return nil, secrets.Value{}, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return nil, secrets.Value{}, err
	}
	return k, secrets.New(string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))), nil
}

// WeakKey reports whether the leaf of a stored certificate chain has an ECDSA key smaller than P-384 (what NewKey
// made before 2026-12). Such a certificate is renewed at once. Unreadable PEM is not weak: it is left to the expiry
// check.
func WeakKey(certPEM string) bool {
	b, _ := pem.Decode([]byte(certPEM))
	if b == nil || b.Type != "CERTIFICATE" {
		return false
	}
	leaf, err := x509.ParseCertificate(b.Bytes)
	if err != nil {
		return false
	}
	k, ok := leaf.PublicKey.(*ecdsa.PublicKey)
	return ok && k.Curve.Params().BitSize < 384
}

// ParseKey reads a PKCS#8 PEM ECDSA key made by NewKey.
func ParseKey(v secrets.Value) (*ecdsa.PrivateKey, error) {
	b, _ := pem.Decode([]byte(v.Reveal()))
	if b == nil || b.Type != "PRIVATE KEY" {
		return nil, errors.New("not a PKCS#8 PEM key")
	}
	k, err := x509.ParsePKCS8PrivateKey(b.Bytes)
	if err != nil {
		return nil, err
	}
	ec, ok := k.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("not an ECDSA key")
	}
	return ec, nil
}
