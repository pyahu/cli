package kube

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/pyahu/cli/internal/certs"
	"github.com/pyahu/cli/pkg/schema"
)

func (c *Client) applyLocalTLS(ctx context.Context, stack *schema.Stack, stackDir string) error {
	if !stack.LocalTLSRequired() {
		return nil
	}
	bundle, err := certs.Ensure(stackDir, stack.LocalTLSDomains())
	if err != nil {
		return err
	}
	labels := baseLabels(stack, "local-tls")
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      stack.LocalTLSSecretName(),
			Namespace: stack.Cluster.Namespace,
			Labels:    labels,
		},
		Type: corev1.SecretTypeTLS,
		StringData: map[string]string{
			corev1.TLSCertKey:       string(bundle.CertificatePEM),
			corev1.TLSPrivateKeyKey: string(bundle.PrivateKeyPEM),
		},
	}
	if err := c.applySecret(ctx, secret); err != nil {
		return err
	}
	// Workloads in the cluster mount the same trust files the host gets: a PEM
	// bundle for OpenSSL and Node, and a PKCS12 trust store for the JVM, both
	// with the local CA and the public roots.
	bundlePEM, store, err := certs.TrustFiles(bundle.CACertificatePEM)
	if err != nil {
		return err
	}
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      stack.LocalTLSCAConfigMapName(),
			Namespace: stack.Cluster.Namespace,
			Labels:    labels,
		},
		Data: map[string]string{
			"ca.crt":        string(bundle.CACertificatePEM),
			"ca-bundle.pem": string(bundlePEM),
		},
		BinaryData: map[string][]byte{
			"truststore.p12": store,
		},
	}
	return c.applyConfigMap(ctx, cm)
}
