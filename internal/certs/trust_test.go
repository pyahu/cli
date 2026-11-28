package certs

import (
	"crypto/x509"
	"encoding/pem"
	"os"
	"testing"

	pkcs12 "software.sslmate.com/src/go-pkcs12"
)

func TestWriteTrustHoldsTheLocalCAAndThePublicRoots(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	_, caPEM, err := EnsureCA()
	if err != nil {
		t.Fatal(err)
	}
	paths, err := WriteTrust(t.TempDir(), caPEM)
	if err != nil {
		t.Fatal(err)
	}

	bundlePEM, err := os.ReadFile(paths.Bundle)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(bundlePEM) {
		t.Fatal("bundle has no certificates")
	}
	block, _ := pem.Decode(caPEM)
	ca, _ := x509.ParseCertificate(block.Bytes)
	if _, err := ca.Verify(x509.VerifyOptions{Roots: pool}); err != nil {
		t.Fatalf("bundle does not trust the local CA: %v", err)
	}
	if n := len(pool.Subjects()); n < 100 { //nolint:staticcheck // counting is enough here
		t.Fatalf("bundle holds %d certificates, want the public roots too", n)
	}

	store, err := os.ReadFile(paths.TrustStore)
	if err != nil {
		t.Fatal(err)
	}
	certs, err := pkcs12.DecodeTrustStore(store, TrustStorePassword)
	if err != nil {
		t.Fatal(err)
	}
	if len(certs) != len(pool.Subjects()) { //nolint:staticcheck // counting is enough here
		t.Fatalf("trust store holds %d certificates, bundle %d", len(certs), len(pool.Subjects())) //nolint:staticcheck // counting
	}
}
