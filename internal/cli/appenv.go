package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pyahu/cli/internal/certs"
	"github.com/pyahu/cli/internal/kube"
)

// appEnvHeader marks a file the CLI owns, so it never overwrites one it did not
// write.
const appEnvHeader = "# Written by `pyahu up` from the stack file. Do not edit it, and keep it out of git."

// writeAppEnv writes the dotenv file of a ZITADEL app: its OIDC client and the
// settings that make Node trust the local CA (Node reads NODE_OPTIONS from
// --env-file; NODE_EXTRA_CA_CERTS it would ignore there). Values are single
// quoted, which Node's and the common dotenv parsers read literally.
func writeAppEnv(stackDir string, envFile string, creds kube.ZitadelAppCredentials, trust *certs.TrustPaths) error {
	path := filepath.Join(stackDir, envFile)
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s is a symbolic link; the CLI writes only regular files", envFile)
		}
		current, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !strings.HasPrefix(string(current), appEnvHeader) {
			return fmt.Errorf("%s exists and was not written by pyahu; move it or choose another envFile", envFile)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	values := [][2]string{
		{"OIDC_ISSUER_URI", creds.Issuer},
		{"OIDC_CLIENT_ID", creds.ClientID},
		{"OIDC_CLIENT_SECRET", creds.ClientSecret},
	}
	if creds.OrganizationID != "" {
		values = append(values, [2]string{"OIDC_ORGANIZATION_ID", creds.OrganizationID})
	}
	if trust != nil {
		values = append(values, [2]string{"NODE_OPTIONS", "--use-openssl-ca"}, [2]string{"SSL_CERT_FILE", trust.Bundle})
	}
	var b strings.Builder
	b.WriteString(appEnvHeader + "\n")
	for _, kv := range values {
		if strings.ContainsAny(kv[1], "'\n") {
			return fmt.Errorf("%s for %s holds a quote or a line break", kv[0], envFile)
		}
		b.WriteString(kv[0] + "='" + kv[1] + "'\n")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.WriteString(b.String()); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
