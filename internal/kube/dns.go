package kube

import (
	"context"
	"fmt"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/pyahu/cli/pkg/schema"
)

const (
	// k3s imports every *.override key of this ConfigMap into its CoreDNS
	// server block (https://docs.k3s.io/advanced#coredns-custom-configuration-imports).
	coreDNSCustomConfigMap = "coredns-custom"
	coreDNSOverrideKey     = "pyahu.override"
	traefikService         = "traefik.kube-system.svc.cluster.local"
)

// coreDNSOverride rewrites the host of every HTTP service to Traefik. Inside a
// pod *.localhost has no answer, so a workload in the cluster could not reach
// https://zitadel.localhost, the issuer the host and the tokens use. With the
// rewrite it reaches the same ingress, certificate and issuer as the host.
func coreDNSOverride(stack *schema.Stack) string {
	if !stack.HTTPIngressEnabled() {
		return ""
	}
	var b strings.Builder
	for _, host := range stack.IngressHosts() {
		fmt.Fprintf(&b, "rewrite stop name exact %s %s answer auto\n", host, traefikService)
	}
	return b.String()
}

func (c *Client) applyClusterDNS(ctx context.Context, stack *schema.Stack) error {
	desired := coreDNSOverride(stack)
	configMaps := c.clientset.CoreV1().ConfigMaps("kube-system")
	existing, err := configMaps.Get(ctx, coreDNSCustomConfigMap, metav1.GetOptions{})
	switch {
	case apierrors.IsNotFound(err):
		if desired == "" {
			return nil
		}
		cm := &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: coreDNSCustomConfigMap, Namespace: "kube-system"},
			Data:       map[string]string{coreDNSOverrideKey: desired},
		}
		if _, err := configMaps.Create(ctx, cm, metav1.CreateOptions{}); err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		if existing.Data[coreDNSOverrideKey] == desired {
			return nil
		}
		if existing.Data == nil {
			existing.Data = map[string]string{}
		}
		if desired == "" {
			delete(existing.Data, coreDNSOverrideKey)
		} else {
			existing.Data[coreDNSOverrideKey] = desired
		}
		if _, err := configMaps.Update(ctx, existing, metav1.UpdateOptions{}); err != nil {
			return err
		}
	}
	return c.restartCoreDNS(ctx)
}

// restartCoreDNS rolls CoreDNS, so it reads the imported files again at once
// instead of on its next reload.
func (c *Client) restartCoreDNS(ctx context.Context) error {
	patch := fmt.Sprintf(`{"spec":{"template":{"metadata":{"annotations":{"cli.pyahu.io/dns-changed-at":%q}}}}}`, time.Now().UTC().Format(time.RFC3339))
	_, err := c.clientset.AppsV1().Deployments("kube-system").Patch(ctx, "coredns", types.StrategicMergePatchType, []byte(patch), metav1.PatchOptions{})
	if apierrors.IsNotFound(err) {
		return nil
	}
	return err
}
