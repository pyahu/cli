package schema

import (
	"fmt"
	"net/url"
	"strings"
)

func (s *Stack) EnabledServices() []string {
	services := make([]string, 0, 6)
	if s.PostgresEnabled() {
		services = append(services, "postgres")
	}
	if s.ZitadelEnabled() {
		services = append(services, "zitadel")
	}
	if s.RabbitMQEnabled() {
		services = append(services, "rabbitmq")
	}
	if s.RedisEnabled() {
		services = append(services, "redis")
	}
	if s.KafkaEnabled() {
		services = append(services, "kafka")
	}
	if s.KafkaConnectEnabled() {
		services = append(services, "kafka-connect")
	}
	if s.KafkaUIEnabled() {
		services = append(services, "kafka-ui")
	}
	if s.LGTMEnabled() {
		services = append(services, "lgtm")
	}
	return services
}

func (s *Stack) LGTMEnabled() bool {
	return s.Services.LGTM != nil && enabled(s.Services.LGTM.Enabled)
}

// GrafanaExternalURL is where the browser reaches the Grafana of the LGTM pod.
func (s *Stack) GrafanaExternalURL() string {
	return s.LocalURL("grafana.localhost")
}

func (s *Stack) PostgresEnabled() bool {
	return s.Services.Postgres != nil && enabled(s.Services.Postgres.Enabled)
}

func (s *Stack) ZitadelEnabled() bool {
	return s.Services.Zitadel != nil && enabled(s.Services.Zitadel.Enabled)
}

func (s *Stack) RabbitMQEnabled() bool {
	return s.Services.RabbitMQ != nil && enabled(s.Services.RabbitMQ.Enabled)
}

func (s *Stack) RedisEnabled() bool {
	return s.Services.Redis != nil && enabled(s.Services.Redis.Enabled)
}

func (s *Stack) KafkaEnabled() bool {
	return s.Services.Kafka != nil && enabled(s.Services.Kafka.Enabled)
}

func (s *Stack) KafkaConnectEnabled() bool {
	return s.Services.KafkaConnect != nil && enabled(s.Services.KafkaConnect.Enabled)
}

func (s *Stack) KafkaUIEnabled() bool {
	return s.Services.KafkaUI != nil && enabled(s.Services.KafkaUI.Enabled)
}

// RabbitMQManagementEnabled reports whether the management UI is served (default on).
func (s *Stack) RabbitMQManagementEnabled() bool {
	return s.RabbitMQEnabled() && (s.Services.RabbitMQ.Management == nil || *s.Services.RabbitMQ.Management)
}

// HTTPIngressEnabled reports whether any service is exposed through Traefik on the
// shared host entrypoints (80/443). TCP services are exposed via NodePort instead.
func (s *Stack) HTTPIngressEnabled() bool {
	return s.ZitadelEnabled() || s.KafkaUIEnabled() || s.RabbitMQManagementEnabled() || s.LGTMEnabled()
}

// PostgresImage is the image of every PostgreSQL container.
func (s *Stack) PostgresImage() string {
	if s.Services.Postgres == nil {
		return ""
	}
	if s.Services.Postgres.Image != "" {
		return s.Services.Postgres.Image
	}
	return "postgres:" + s.Services.Postgres.Version + "-alpine"
}

// RegistryEnabled tells whether the cluster gets an image registry.
func (s *Stack) RegistryEnabled() bool {
	return s.Cluster.Registry.Enabled != nil && *s.Cluster.Registry.Enabled
}

// RegistryPort is the host port of the registry, on 127.0.0.1.
func (s *Stack) RegistryPort() int {
	return defaultPort(s.Cluster.Registry.Port, 0, DefaultRegistryPort)
}

// RegistryHost is the name images carry, on the host and in the cluster.
func (s *Stack) RegistryHost() string {
	return fmt.Sprintf("localhost:%d", s.RegistryPort())
}

// IngressHTTPPort and IngressHTTPSPort are the host ports of the Traefik
// entrypoints.
func (s *Stack) IngressHTTPPort() int {
	return defaultPort(s.Cluster.Ingress.HTTP, 0, DefaultHTTPPort)
}

func (s *Stack) IngressHTTPSPort() int {
	return defaultPort(s.Cluster.Ingress.HTTPS, 0, DefaultHTTPSPort)
}

// LocalURL is the browser-facing URL of an HTTP service behind Traefik, with
// the entrypoint's port when it is not the scheme's default.
func (s *Stack) LocalURL(host string) string {
	scheme, port, standard := "http", s.IngressHTTPPort(), DefaultHTTPPort
	if s.LocalTLSEnabled() {
		scheme, port, standard = "https", s.IngressHTTPSPort(), DefaultHTTPSPort
	}
	if port != standard {
		return fmt.Sprintf("%s://%s:%d", scheme, host, port)
	}
	return scheme + "://" + host
}

func (s *Stack) KafkaUIExternalURL() string {
	return s.LocalURL("kafka-ui.localhost")
}

func (s *Stack) RabbitMQManagementExternalURL() string {
	return s.LocalURL("rabbitmq.localhost")
}

func (s *Stack) LocalTLSEnabled() bool {
	return enabled(s.LocalTLS.Enabled)
}

func (s *Stack) LocalTLSRequired() bool {
	return s.LocalTLSEnabled() && s.HTTPIngressEnabled()
}

func (s *Stack) LocalTLSDomains() []string {
	return normalizeLocalTLSDomains(append(append([]string{}, s.LocalTLS.Domains...), s.ingressHosts()...))
}

// IngressHosts lists the host of every HTTP service behind Traefik.
func (s *Stack) IngressHosts() []string {
	return s.ingressHosts()
}

// ingressHosts lists the host of every HTTP service behind Traefik. The
// certificate names each one, because OpenSSL, LibreSSL and Node refuse a
// wildcard over a single label such as *.localhost.
func (s *Stack) ingressHosts() []string {
	var hosts []string
	if s.ZitadelEnabled() {
		if parsed, err := url.Parse(s.Services.Zitadel.ExternalURL); err == nil && strings.HasSuffix(parsed.Hostname(), ".localhost") {
			hosts = append(hosts, parsed.Hostname())
		}
	}
	if s.RabbitMQManagementEnabled() {
		hosts = append(hosts, "rabbitmq.localhost")
	}
	if s.KafkaUIEnabled() {
		hosts = append(hosts, "kafka-ui.localhost")
	}
	if s.LGTMEnabled() {
		hosts = append(hosts, "grafana.localhost")
	}
	return hosts
}

func (s *Stack) LocalTLSSecretName() string {
	if s.LocalTLS.SecretName == "" {
		return DefaultLocalTLSSecretName
	}
	return s.LocalTLS.SecretName
}

func (s *Stack) LocalTLSCAConfigMapName() string {
	if s.LocalTLS.CAConfigMapName == "" {
		return DefaultLocalTLSCAConfigMap
	}
	return s.LocalTLS.CAConfigMapName
}

func DefaultLocalTLSDomains() []string {
	// Browsers accept *.localhost for zitadel.localhost, kafka-ui.localhost, ...;
	// OpenSSL-based clients do not, so LocalTLSDomains also names each enabled
	// host. localhost is kept because the wildcard does not match the bare host.
	return []string{"localhost", "*.localhost"}
}

func (s *Stack) ZitadelHTTPPort() int {
	if s.Services.Zitadel == nil || s.Services.Zitadel.Ports.HTTP == 0 {
		return DefaultZitadelHTTPPort
	}
	return s.Services.Zitadel.Ports.HTTP
}

func (s *Stack) ZitadelHTTPSPort() int {
	if s.Services.Zitadel == nil || s.Services.Zitadel.Ports.HTTPS == 0 {
		return DefaultZitadelHTTPSPort
	}
	return s.Services.Zitadel.Ports.HTTPS
}

func (s *Stack) PostgresPort() int {
	if s.Services.Postgres == nil || s.Services.Postgres.Ports.Primary == 0 {
		return DefaultPostgresPort
	}
	return s.Services.Postgres.Ports.Primary
}

func (s *Stack) PostgresReadPort() int {
	if s.Services.Postgres == nil || s.Services.Postgres.Ports.Read == 0 {
		return DefaultPostgresReadPort
	}
	return s.Services.Postgres.Ports.Read
}

func (s *Stack) RabbitMQPort() int {
	if s.Services.RabbitMQ == nil || s.Services.RabbitMQ.Ports.AMQP == 0 {
		return DefaultRabbitMQPort
	}
	return s.Services.RabbitMQ.Ports.AMQP
}

func (s *Stack) RabbitMQManagementPort() int {
	if s.Services.RabbitMQ == nil || s.Services.RabbitMQ.Ports.Management == 0 {
		return DefaultRabbitMQMgmtPort
	}
	return s.Services.RabbitMQ.Ports.Management
}

func (s *Stack) RedisPort() int {
	if s.Services.Redis == nil || s.Services.Redis.Ports.Client == 0 {
		return DefaultRedisPort
	}
	return s.Services.Redis.Ports.Client
}

func (s *Stack) RedisPassword() string {
	if s.Services.Redis == nil {
		return ""
	}
	return s.Services.Redis.Auth.Password
}

// RedisAppendOnly reports whether the server runs with AOF persistence (default on).
func (s *Stack) RedisAppendOnly() bool {
	return s.Services.Redis == nil || s.Services.Redis.AppendOnly == nil || *s.Services.Redis.AppendOnly
}

func (s *Stack) RedisImage() string {
	image := DefaultRedisImage
	version := DefaultRedisVersion
	if s.Services.Redis != nil {
		if s.Services.Redis.Image != "" {
			image = s.Services.Redis.Image
		}
		if s.Services.Redis.Version != "" {
			version = s.Services.Redis.Version
		}
	}
	return image + ":" + version
}

// RedisInternalHost is the in-cluster DNS name other workloads (Kafka Connect,
// for example) use to reach Redis; the host port is only for the developer machine.
func (s *Stack) RedisInternalHost() string {
	return fmt.Sprintf("redis.%s.svc.cluster.local", s.Cluster.Namespace)
}

func (s *Stack) RedisURL() string {
	if password := s.RedisPassword(); password != "" {
		return credentialURL("redis", "", password, "localhost", s.RedisPort(), "", "")
	}
	return fmt.Sprintf("redis://localhost:%d", s.RedisPort())
}

func (s *Stack) KafkaPort() int {
	if s.Services.Kafka == nil || s.Services.Kafka.Ports.Bootstrap == 0 {
		return DefaultKafkaPort
	}
	return s.Services.Kafka.Ports.Bootstrap
}

func (s *Stack) KafkaConnectPort() int {
	if s.Services.KafkaConnect == nil || s.Services.KafkaConnect.Ports.REST == 0 {
		return DefaultKafkaConnectPort
	}
	return s.Services.KafkaConnect.Ports.REST
}

func (s *Stack) KafkaUIPort() int {
	if s.Services.KafkaUI == nil || s.Services.KafkaUI.Ports.HTTP == 0 {
		return DefaultKafkaUIPort
	}
	return s.Services.KafkaUI.Ports.HTTP
}

func (s *Stack) ZitadelAdminUser() string {
	if s.Services.Zitadel == nil || s.Services.Zitadel.Admin.Username == "" {
		return DefaultZitadelAdminUser
	}
	return s.Services.Zitadel.Admin.Username
}

func (s *Stack) PostgresUser() string {
	if s.Services.Postgres == nil || s.Services.Postgres.Auth.Username == "" {
		return DefaultPostgresUser
	}
	return s.Services.Postgres.Auth.Username
}

func (s *Stack) PostgresPassword() string {
	if s.Services.Postgres == nil || s.Services.Postgres.Auth.Password == "" {
		return DefaultPostgresPassword
	}
	return s.Services.Postgres.Auth.Password
}

func (s *Stack) PostgresReadReplicas() int {
	if s.Services.Postgres == nil {
		return 0
	}
	return s.Services.Postgres.ReadReplicas
}

func (s *Stack) PostgresReplicationUser() string {
	if s.Services.Postgres == nil || s.Services.Postgres.Replication.Username == "" {
		return DefaultPostgresReplUser
	}
	return s.Services.Postgres.Replication.Username
}

func (s *Stack) PostgresReplicationPassword() string {
	if s.Services.Postgres == nil || s.Services.Postgres.Replication.Password == "" {
		return DefaultPostgresReplPass
	}
	return s.Services.Postgres.Replication.Password
}

func (s *Stack) RabbitMQUser() string {
	if s.Services.RabbitMQ == nil || s.Services.RabbitMQ.Auth.Username == "" {
		return DefaultRabbitMQUser
	}
	return s.Services.RabbitMQ.Auth.Username
}

func (s *Stack) RabbitMQPassword() string {
	if s.Services.RabbitMQ == nil || s.Services.RabbitMQ.Auth.Password == "" {
		return DefaultRabbitMQPassword
	}
	return s.Services.RabbitMQ.Auth.Password
}

func (s *Stack) ZitadelAdminPassword() string {
	if s.Services.Zitadel == nil || s.Services.Zitadel.Admin.Password == "" {
		return DefaultZitadelPassword
	}
	return s.Services.Zitadel.Admin.Password
}

func (s *Stack) ZitadelMasterKey() string {
	if s.Services.Zitadel == nil || s.Services.Zitadel.MasterKey == "" {
		return DefaultZitadelMasterKey
	}
	return s.Services.Zitadel.MasterKey
}

func (s *Stack) KafkaInternalBootstrapServers() string {
	return fmt.Sprintf("kafka.%s.svc.cluster.local:9092", s.Cluster.Namespace)
}

func (s *Stack) KafkaConnectImage() string {
	image := DefaultKafkaConnectImage
	version := DefaultKafkaConnectVersion
	if s.Services.KafkaConnect != nil {
		if s.Services.KafkaConnect.Image != "" {
			image = s.Services.KafkaConnect.Image
		}
		if s.Services.KafkaConnect.Version != "" {
			version = s.Services.KafkaConnect.Version
		}
	}
	return image + ":" + version
}

func (s *Stack) KafkaUIImage() string {
	image := DefaultKafkaUIImage
	version := DefaultKafkaUIVersion
	if s.Services.KafkaUI != nil {
		if s.Services.KafkaUI.Image != "" {
			image = s.Services.KafkaUI.Image
		}
		if s.Services.KafkaUI.Version != "" {
			version = s.Services.KafkaUI.Version
		}
	}
	return image + ":" + version
}

func (s *Stack) KafkaConnectInternalURL() string {
	return fmt.Sprintf("http://kafka-connect.%s.svc.cluster.local:8083", s.Cluster.Namespace)
}

// PluginArtifactFormat reports how the installer unpacks an artifact: "zip",
// "tar.gz", or "jar".
