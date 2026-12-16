package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pyahu/cli/internal/certs"
	"github.com/pyahu/cli/internal/kube"
)

func TestWriteAppEnvWritesItsOwnFileOnly(t *testing.T) {
	dir := t.TempDir()
	creds := kube.ZitadelAppCredentials{OrganizationID: "org", Issuer: "https://zitadel.localhost", ClientID: "123", ClientSecret: "s3cret"}
	trust := &certs.TrustPaths{Bundle: "/path with spaces/ca-bundle.pem"}

	if err := writeAppEnv(dir, "web/.env.pyahu", creds, trust); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "web", ".env.pyahu")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"OIDC_ORGANIZATION_ID='org'", "OIDC_CLIENT_ID='123'", "OIDC_CLIENT_SECRET='s3cret'", "NODE_OPTIONS='--use-openssl-ca'", "SSL_CERT_FILE='/path with spaces/ca-bundle.pem'"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("env file lacks %s:\n%s", want, data)
		}
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, want 0600", info.Mode().Perm())
	}
	creds.ClientSecret = "rotated"
	if err := writeAppEnv(dir, "web/.env.pyahu", creds, trust); err != nil {
		t.Fatalf("rewriting its own file: %v", err)
	}

	foreign := filepath.Join(dir, "web", ".env.local")
	if err := os.WriteFile(foreign, []byte("BETTER_AUTH_SECRET=mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeAppEnv(dir, "web/.env.local", creds, trust); err == nil {
		t.Fatal("overwrote a file the CLI did not write")
	}
	if data, _ := os.ReadFile(foreign); string(data) != "BETTER_AUTH_SECRET=mine\n" {
		t.Fatalf("foreign file changed: %q", data)
	}
}
