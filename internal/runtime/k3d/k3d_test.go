package k3d

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pyahu/cli/pkg/schema"
)

func TestRenderConfigIncludesPostgresReadPortWhenReadReplicasEnabled(t *testing.T) {
	stack := &schema.Stack{
		Metadata: schema.Metadata{Name: "demo"},
		Services: schema.Services{
			Postgres: &schema.PostgresService{
				Enabled:      schema.Bool(true),
				ReadReplicas: 1,
			},
		},
	}
	stack.SetDefaults()

	data, err := RenderConfig(stack)
	if err != nil {
		t.Fatal(err)
	}
	config := string(data)
	if !strings.Contains(config, "127.0.0.1:5432:30543") {
		t.Fatalf("missing postgres primary port:\n%s", config)
	}
	if !strings.Contains(config, "127.0.0.1:5433:30544") {
		t.Fatalf("missing postgres read port:\n%s", config)
	}
}

func TestRenderConfigIncludesKafkaConnectPortWhenEnabled(t *testing.T) {
	stack := &schema.Stack{
		Metadata: schema.Metadata{Name: "demo"},
		Services: schema.Services{
			Kafka:        &schema.KafkaService{Enabled: schema.Bool(true)},
			KafkaConnect: &schema.KafkaConnectService{Enabled: schema.Bool(true)},
		},
	}
	stack.SetDefaults()

	data, err := RenderConfig(stack)
	if err != nil {
		t.Fatal(err)
	}
	config := string(data)
	if !strings.Contains(config, "127.0.0.1:8083:30083") {
		t.Fatalf("missing kafka connect port:\n%s", config)
	}
}

func TestRenderConfigRoutesKafkaUIThroughTraefikEntrypoints(t *testing.T) {
	stack := &schema.Stack{
		Metadata: schema.Metadata{Name: "demo"},
		Services: schema.Services{
			Kafka:   &schema.KafkaService{Enabled: schema.Bool(true)},
			KafkaUI: &schema.KafkaUIService{Enabled: schema.Bool(true)},
		},
	}
	stack.SetDefaults()

	data, err := RenderConfig(stack)
	if err != nil {
		t.Fatal(err)
	}
	config := string(data)
	if !strings.Contains(config, "127.0.0.1:80:80") || !strings.Contains(config, "127.0.0.1:443:443") {
		t.Fatalf("missing traefik entrypoints for kafka-ui:\n%s", config)
	}
	if strings.Contains(config, "8084") {
		t.Fatalf("kafka-ui should not map its own host port:\n%s", config)
	}
}

func TestRenderConfigOmitsZitadelHTTPSPortWhenLocalTLSDisabled(t *testing.T) {
	stack := &schema.Stack{
		Metadata: schema.Metadata{Name: "demo"},
		LocalTLS: schema.LocalTLSConfig{Enabled: schema.Bool(false)},
		Services: schema.Services{
			Postgres: &schema.PostgresService{Enabled: schema.Bool(true)},
			Zitadel:  &schema.ZitadelService{Enabled: schema.Bool(true)},
		},
	}
	stack.SetDefaults()

	data, err := RenderConfig(stack)
	if err != nil {
		t.Fatal(err)
	}
	config := string(data)
	if !strings.Contains(config, "127.0.0.1:80:80") {
		t.Fatalf("missing traefik web entrypoint:\n%s", config)
	}
	if strings.Contains(config, "127.0.0.1:443:443") {
		t.Fatalf("unexpected traefik websecure entrypoint:\n%s", config)
	}
}

func TestConfigurationDriftDetectsNewHostPort(t *testing.T) {
	dir := t.TempDir()
	existingPath := filepath.Join(dir, "k3d.yaml")
	existing := []byte(`apiVersion: k3d.io/v1alpha5
kind: Simple
ports:
  - port: 8080:80
`)
	if err := os.WriteFile(existingPath, existing, 0o644); err != nil {
		t.Fatal(err)
	}
	desired := []byte(`apiVersion: k3d.io/v1alpha5
kind: Simple
ports:
  - port: 8080:80
  - port: 8443:443
`)

	drift, err := configurationDrift(existingPath, desired)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 1 || drift[0] != "missing port 8443:443" {
		t.Fatalf("configuration drift = %#v", drift)
	}
}

func TestConfigurationDriftAllowsExistingExtraPorts(t *testing.T) {
	dir := t.TempDir()
	existingPath := filepath.Join(dir, "k3d.yaml")
	existing := []byte(`apiVersion: k3d.io/v1alpha5
kind: Simple
ports:
  - port: 8080:80
  - port: 8443:443
`)
	if err := os.WriteFile(existingPath, existing, 0o644); err != nil {
		t.Fatal(err)
	}
	desired := []byte(`apiVersion: k3d.io/v1alpha5
kind: Simple
ports:
  - port: 8080:80
`)

	drift, err := configurationDrift(existingPath, desired)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 0 {
		t.Fatalf("configuration drift = %#v", drift)
	}
}

func TestConfigurationDriftRejectsUnboundExistingMapping(t *testing.T) {
	dir := t.TempDir()
	existingPath := filepath.Join(dir, "k3d.yaml")
	existing := []byte(`apiVersion: k3d.io/v1alpha5
kind: Simple
ports:
  - port: 5432:30543
`)
	if err := os.WriteFile(existingPath, existing, 0o644); err != nil {
		t.Fatal(err)
	}
	desired := []byte(`apiVersion: k3d.io/v1alpha5
kind: Simple
ports:
  - port: 127.0.0.1:5432:30543
`)

	drift, err := configurationDrift(existingPath, desired)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 1 || drift[0] != "missing port 127.0.0.1:5432:30543" {
		t.Fatalf("configuration drift = %#v", drift)
	}
}

func TestConfigurationDriftDetectsImmutableClusterChanges(t *testing.T) {
	dir := t.TempDir()
	existingPath := filepath.Join(dir, "k3d.yaml")
	existing := []byte(`apiVersion: k3d.io/v1alpha5
kind: Simple
metadata:
  name: demo
servers: 1
agents: 0
image: rancher/k3s:v1.35.8-k3s1
network: demo-net
volumes:
  - volume: /old/storage:/var/lib/rancher/k3s/storage
    nodeFilters: ["server:*"]
`)
	if err := os.WriteFile(existingPath, existing, 0o644); err != nil {
		t.Fatal(err)
	}
	desired := []byte(`apiVersion: k3d.io/v1alpha5
kind: Simple
metadata:
  name: demo
servers: 2
agents: 1
image: rancher/k3s:v1.36.4-k3s1
network: replacement-net
volumes:
  - volume: /new/storage:/var/lib/rancher/k3s/storage
    nodeFilters: ["server:*"]
`)

	drift, err := configurationDrift(existingPath, desired)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"servers 1 -> 2",
		"agents 0 -> 1",
		`image "rancher/k3s:v1.35.8-k3s1" -> "rancher/k3s:v1.36.4-k3s1"`,
		`network "demo-net" -> "replacement-net"`,
		"persistent volume mapping changed",
	}
	if strings.Join(drift, "|") != strings.Join(want, "|") {
		t.Fatalf("configuration drift = %#v, want %#v", drift, want)
	}
}

func TestConfigurationDriftDetectsChangedPortNodeFilter(t *testing.T) {
	dir := t.TempDir()
	existingPath := filepath.Join(dir, "k3d.yaml")
	existing := []byte(`apiVersion: k3d.io/v1alpha5
kind: Simple
ports:
  - port: 127.0.0.1:5432:30543
    nodeFilters: ["loadbalancer"]
`)
	if err := os.WriteFile(existingPath, existing, 0o644); err != nil {
		t.Fatal(err)
	}
	desired := []byte(`apiVersion: k3d.io/v1alpha5
kind: Simple
ports:
  - port: 127.0.0.1:5432:30543
    nodeFilters: ["server:0"]
`)

	drift, err := configurationDrift(existingPath, desired)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 1 || drift[0] != "missing port 127.0.0.1:5432:30543" {
		t.Fatalf("configuration drift = %#v", drift)
	}
}

func TestRenderConfigIncludesRedisPortWhenEnabled(t *testing.T) {
	stack := &schema.Stack{
		APIVersion: schema.APIVersion,
		Kind:       schema.Kind,
		Metadata:   schema.Metadata{Name: "demo"},
		Cluster:    schema.ClusterConfig{Runtime: "k3d", Name: "demo", Namespace: "demo-dev", Servers: 1},
		Services: schema.Services{
			Redis: &schema.RedisService{Enabled: schema.Bool(true), Ports: schema.RedisPorts{Client: 6380}},
		},
	}
	stack.SetDefaults()

	data, err := RenderConfig(stack)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "port: 127.0.0.1:6380:30379") {
		t.Fatalf("redis port mapping missing:\n%s", data)
	}
}

func TestRenderConfigPublishesIngressOnConfiguredPorts(t *testing.T) {
	stack := &schema.Stack{
		Metadata: schema.Metadata{Name: "demo"},
		Cluster:  schema.ClusterConfig{Ingress: schema.IngressPorts{HTTP: 8880, HTTPS: 8443}},
		Services: schema.Services{
			Postgres: &schema.PostgresService{Enabled: schema.Bool(true)},
			Zitadel:  &schema.ZitadelService{Enabled: schema.Bool(true)},
		},
	}
	stack.SetDefaults()

	data, err := RenderConfig(stack)
	if err != nil {
		t.Fatal(err)
	}
	config := string(data)
	if !strings.Contains(config, "127.0.0.1:8880:80") || !strings.Contains(config, "127.0.0.1:8443:443") {
		t.Fatalf("missing configured ingress ports:\n%s", config)
	}
	if got, want := stack.Services.Zitadel.ExternalURL, "https://zitadel.localhost:8443"; got != want {
		t.Fatalf("zitadel externalURL = %q, want %q", got, want)
	}
}

func TestRenderConfigPublishesOTLPWhenLGTMEnabled(t *testing.T) {
	stack := &schema.Stack{
		Metadata: schema.Metadata{Name: "demo"},
		Services: schema.Services{LGTM: &schema.LGTMService{Enabled: schema.Bool(true)}},
	}
	stack.SetDefaults()

	data, err := RenderConfig(stack)
	if err != nil {
		t.Fatal(err)
	}
	config := string(data)
	for _, want := range []string{"127.0.0.1:4318:30318", "127.0.0.1:4317:30317", "127.0.0.1:443:443"} {
		if !strings.Contains(config, want) {
			t.Fatalf("missing %s:\n%s", want, config)
		}
	}
	if got := stack.ConnectionEnv()["OTEL_EXPORTER_OTLP_ENDPOINT"]; got != "http://localhost:4318" {
		t.Fatalf("OTEL_EXPORTER_OTLP_ENDPOINT = %q", got)
	}
	if got := stack.LocalTLSDomains(); got[len(got)-1] != "grafana.localhost" {
		t.Fatalf("LocalTLSDomains() = %v, want grafana.localhost", got)
	}
}

func TestRenderConfigCreatesTheRegistryAndItsMirror(t *testing.T) {
	stack := &schema.Stack{
		Metadata: schema.Metadata{Name: "orders"},
		Cluster:  schema.ClusterConfig{Registry: schema.RegistryConfig{Enabled: schema.Bool(true)}},
		Services: schema.Services{LGTM: &schema.LGTMService{Enabled: schema.Bool(true)}},
	}
	stack.SetDefaults()

	data, err := RenderConfig(stack)
	if err != nil {
		t.Fatal(err)
	}
	config := string(data)
	for _, want := range []string{
		"name: orders-registry",
		"host: 127.0.0.1",
		`hostPort: "5111"`,
		`"localhost:5111":`,
		"http://orders-registry:5000",
	} {
		if !strings.Contains(config, want) {
			t.Fatalf("missing %q:\n%s", want, config)
		}
	}
}

func TestRenderConfigHasNoRegistryByDefault(t *testing.T) {
	stack := &schema.Stack{
		Metadata: schema.Metadata{Name: "orders"},
		Services: schema.Services{LGTM: &schema.LGTMService{Enabled: schema.Bool(true)}},
	}
	stack.SetDefaults()

	data, err := RenderConfig(stack)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "registries:") {
		t.Fatalf("unexpected registry:\n%s", data)
	}
}

func TestConfigurationDriftDetectsANewRegistry(t *testing.T) {
	stack := &schema.Stack{
		Metadata: schema.Metadata{Name: "orders"},
		Services: schema.Services{LGTM: &schema.LGTMService{Enabled: schema.Bool(true)}},
	}
	stack.SetDefaults()
	existing, err := RenderConfig(stack)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "k3d.yaml")
	if err := os.WriteFile(path, existing, 0o600); err != nil {
		t.Fatal(err)
	}
	stack.Cluster.Registry.Enabled = schema.Bool(true)
	desired, err := RenderConfig(stack)
	if err != nil {
		t.Fatal(err)
	}
	drift, err := configurationDrift(path, desired)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 1 || drift[0] != "image registry changed" {
		t.Fatalf("drift = %v", drift)
	}
}
