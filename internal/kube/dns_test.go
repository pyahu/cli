package kube

import (
	"context"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/pyahu/cli/pkg/schema"
)

func dnsStack() *schema.Stack {
	stack := &schema.Stack{
		Metadata: schema.Metadata{Name: "orders"},
		Services: schema.Services{
			Postgres: &schema.PostgresService{Enabled: schema.Bool(true)},
			Zitadel:  &schema.ZitadelService{Enabled: schema.Bool(true)},
			LGTM:     &schema.LGTMService{Enabled: schema.Bool(true)},
		},
	}
	stack.SetDefaults()
	return stack
}

func TestClusterDNSRewritesEveryIngressHostToTraefik(t *testing.T) {
	override := coreDNSOverride(dnsStack())
	for _, host := range []string{"zitadel.localhost", "grafana.localhost"} {
		want := "rewrite stop name exact " + host + " traefik.kube-system.svc.cluster.local answer auto"
		if !strings.Contains(override, want) {
			t.Fatalf("missing %q in:\n%s", want, override)
		}
	}
}

func TestClusterDNSKeepsOtherOverridesAndRestartsCoreDNSOnChange(t *testing.T) {
	clientset := fake.NewSimpleClientset(
		&corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: coreDNSCustomConfigMap, Namespace: "kube-system"},
			Data:       map[string]string{"team.override": "log"},
		},
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: "coredns", Namespace: "kube-system"}},
	)
	client := &Client{clientset: clientset}
	ctx := context.Background()
	if err := client.applyClusterDNS(ctx, dnsStack()); err != nil {
		t.Fatal(err)
	}
	cm, err := clientset.CoreV1().ConfigMaps("kube-system").Get(ctx, coreDNSCustomConfigMap, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if cm.Data["team.override"] != "log" || !strings.Contains(cm.Data[coreDNSOverrideKey], "zitadel.localhost") {
		t.Fatalf("unexpected data: %v", cm.Data)
	}
	deployment, err := clientset.AppsV1().Deployments("kube-system").Get(ctx, "coredns", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if deployment.Spec.Template.Annotations["cli.pyahu.io/dns-changed-at"] == "" {
		t.Fatal("CoreDNS was not restarted")
	}
}
