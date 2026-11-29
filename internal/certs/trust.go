package certs

import (
	"bytes"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/crypto/x509roots/fallback/bundle"
	pkcs12 "software.sslmate.com/src/go-pkcs12"
)

const (
	trustBundleFile = "ca-bundle.pem"
	trustStoreFile  = "truststore.p12"
	// TrustStorePassword protects nothing: the trust store holds public
	// certificates only. Java needs a password to check the file's integrity.
	TrustStorePassword = "pyahu-local"
)

// TrustPaths are the files an application on the host points its TLS client
// at to trust the local CA as well as the public roots.
type TrustPaths struct {
	// Bundle is a PEM file for OpenSSL-based clients (Node with
	// --use-openssl-ca and SSL_CERT_FILE, curl --cacert, Python).
	Bundle string `json:"bundle"`
	// TrustStore is a PKCS12 trust store for the JVM
	// (-Djavax.net.ssl.trustStore, type PKCS12, password TrustStorePassword).
	TrustStore string `json:"trustStore"`
}

// WriteTrust writes the public roots of the NSS trust store (the one Firefox
// ships, as packaged by golang.org/x/crypto/x509roots) and the local CA into
// .pyahu/local/certs. Every `pyahu up` writes them again, so a rotated CA
// reaches them. Roots that NSS only trusts with extra constraints are left
// out: a JVM or OpenSSL trust store cannot carry those constraints.
func WriteTrust(stackDir string, caPEM []byte) (TrustPaths, error) {
	paths, err := PathsFor(stackDir)
	if err != nil {
		return TrustPaths{}, err
	}
	bundlePEM, store, err := TrustFiles(caPEM)
	if err != nil {
		return TrustPaths{}, err
	}

	out := TrustPaths{
		Bundle:     filepath.Join(paths.ProjectDir, trustBundleFile),
		TrustStore: filepath.Join(paths.ProjectDir, trustStoreFile),
	}
	if out.Bundle, err = filepath.Abs(out.Bundle); err != nil {
		return TrustPaths{}, err
	}
	if out.TrustStore, err = filepath.Abs(out.TrustStore); err != nil {
		return TrustPaths{}, err
	}
	if err := os.MkdirAll(paths.ProjectDir, 0o700); err != nil {
		return TrustPaths{}, err
	}
	if err := writeFileAtomic(out.Bundle, bundlePEM, 0o644); err != nil {
		return TrustPaths{}, err
	}
	if err := writeFileAtomic(out.TrustStore, store, 0o644); err != nil {
		return TrustPaths{}, err
	}
	return out, nil
}

// TrustFiles returns the PEM bundle and the PKCS12 trust store that hold the
// local CA and the public roots, for the host and for workloads in the cluster.
func TrustFiles(caPEM []byte) (bundlePEM []byte, store []byte, err error) {
	block, _ := pem.Decode(caPEM)
	if block == nil {
		return nil, nil, errors.New("local CA is not PEM")
	}
	ca, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, nil, fmt.Errorf("parse local CA: %w", err)
	}

	certs := []*x509.Certificate{ca}
	var pemData bytes.Buffer
	pemData.Write(caPEM)
	for root := range bundle.Roots() {
		if root.Constraint != nil {
			continue
		}
		cert, err := x509.ParseCertificate(root.Certificate)
		if err != nil {
			continue
		}
		certs = append(certs, cert)
		if err := pem.Encode(&pemData, &pem.Block{Type: "CERTIFICATE", Bytes: root.Certificate}); err != nil {
			return nil, nil, err
		}
	}
	store, err = pkcs12.Modern.EncodeTrustStore(certs, TrustStorePassword)
	if err != nil {
		return nil, nil, fmt.Errorf("encode trust store: %w", err)
	}
	return pemData.Bytes(), store, nil
}

// writeFileAtomic replaces path with data through a temporary file in the
// same directory, so a reader never sees half a file.
func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
