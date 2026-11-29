package schema

import (
	"net/url"
	"strings"
	"testing"
)

func TestSetDefaultsUsesSupportedK3SImage(t *testing.T) {
	stack := &Stack{Metadata: Metadata{Name: "demo"}}

	stack.SetDefaults()

	if stack.Cluster.K3SVersion != DefaultK3SImage {
		t.Fatalf("cluster k3sVersion = %q, want %q", stack.Cluster.K3SVersion, DefaultK3SImage)
	}
}

func TestConnectionURLsEscapeCredentials(t *testing.T) {
	stack := &Stack{
		Metadata: Metadata{Name: "demo"},
		Services: Services{
			Postgres: &PostgresService{
				Enabled:   Bool(true),
				Auth:      AuthConfig{Username: "app", Password: "p@ss:/word"},
				Databases: []DatabaseConfig{{Name: "orders"}},
			},
			RabbitMQ: &RabbitMQService{
				Enabled: Bool(true),
				Auth:    AuthConfig{Username: "app@local", Password: "p@ss:/word"},
			},
			Redis: &RedisService{
				Enabled: Bool(true),
				Auth:    RedisAuth{Password: "p@ss:/word"},
			},
		},
	}
	stack.SetDefaults()

	env := stack.ConnectionEnv()
	tests := []struct {
		name     string
		rawURL   string
		username string
		password string
	}{
		{name: "postgres", rawURL: env["POSTGRES_URL"], username: "app", password: "p@ss:/word"},
		{name: "rabbitmq", rawURL: env["RABBITMQ_URL"], username: "app@local", password: "p@ss:/word"},
		{name: "redis", rawURL: env["REDIS_URL"], username: "", password: "p@ss:/word"},
		{name: "internal postgres", rawURL: stack.PostgresInternalURL("zitadel"), username: "app", password: "p@ss:/word"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parsed, err := url.Parse(tt.rawURL)
			if err != nil {
				t.Fatal(err)
			}
			if parsed.User.Username() != tt.username {
				t.Fatalf("username = %q", parsed.User.Username())
			}
			password, ok := parsed.User.Password()
			if !ok || password != tt.password {
				t.Fatalf("password = %q, present = %t", password, ok)
			}
			if parsed.User.String() == tt.username+":"+tt.password {
				t.Fatalf("credentials were not escaped in %q", tt.rawURL)
			}
		})
	}
}

func TestLocalTLSRequiredForEveryIngressService(t *testing.T) {
	tests := []struct {
		name     string
		services Services
		want     bool
	}{
		{name: "no ingress", services: Services{Postgres: &PostgresService{}}, want: false},
		{name: "zitadel", services: Services{Zitadel: &ZitadelService{}}, want: true},
		{name: "rabbitmq management", services: Services{RabbitMQ: &RabbitMQService{}}, want: true},
		{name: "kafka ui", services: Services{Kafka: &KafkaService{}, KafkaUI: &KafkaUIService{}}, want: true},
		{name: "disabled TLS", services: Services{Kafka: &KafkaService{}, KafkaUI: &KafkaUIService{}}, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stack := &Stack{Metadata: Metadata{Name: "demo"}, Services: test.services}
			if test.name == "disabled TLS" {
				stack.LocalTLS.Enabled = Bool(false)
			}
			stack.SetDefaults()
			if got := stack.LocalTLSRequired(); got != test.want {
				t.Fatalf("LocalTLSRequired() = %t, want %t", got, test.want)
			}
		})
	}
}

func TestLocalTLSDomainsNameEveryIngressHost(t *testing.T) {
	stack := &Stack{
		Metadata: Metadata{Name: "demo"},
		Services: Services{
			Postgres: &PostgresService{Enabled: Bool(true)},
			Zitadel:  &ZitadelService{Enabled: Bool(true)},
			RabbitMQ: &RabbitMQService{Enabled: Bool(true)},
			Kafka:    &KafkaService{Enabled: Bool(true)},
			KafkaUI:  &KafkaUIService{Enabled: Bool(true)},
		},
	}
	stack.SetDefaults()

	got := stack.LocalTLSDomains()
	want := []string{"localhost", "*.localhost", "zitadel.localhost", "rabbitmq.localhost", "kafka-ui.localhost"}
	if len(got) != len(want) {
		t.Fatalf("LocalTLSDomains() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("LocalTLSDomains() = %v, want %v", got, want)
		}
	}
	if errs := stack.Validate(); errs != nil {
		t.Fatalf("Validate() = %v", errs)
	}
}

func TestPostgresImageReplacesTheAlpineDefault(t *testing.T) {
	stack := &Stack{Metadata: Metadata{Name: "demo"}, Services: Services{Postgres: &PostgresService{Enabled: Bool(true)}}}
	stack.SetDefaults()
	if got, want := stack.PostgresImage(), "postgres:"+DefaultPostgresVersion+"-alpine"; got != want {
		t.Fatalf("PostgresImage() = %q, want %q", got, want)
	}
	stack.Services.Postgres.Image = "postgres:18.7@sha256:64c8b0d31e4ab6ea665e8426ea406a94bf52de3c05b3a4a8bf713704eefa9328"
	if got := stack.PostgresImage(); got != stack.Services.Postgres.Image {
		t.Fatalf("PostgresImage() = %q, want the configured image", got)
	}
}

func TestSeedVariablesNeedASeedAndPsqlNames(t *testing.T) {
	stack := &Stack{
		Metadata: Metadata{Name: "demo"},
		Services: Services{Postgres: &PostgresService{
			Enabled: Bool(true),
			Databases: []DatabaseConfig{
				{Name: "orders", SeedVariables: map[string]string{"app_password": "local"}},
				{Name: "billing", Seed: "db/roles.sql", SeedVariables: map[string]string{"bad-name": "x"}},
			},
		}},
	}
	stack.SetDefaults()
	err := stack.Validate()
	if err == nil {
		t.Fatal("Validate() = nil, want errors")
	}
	for _, want := range []string{"databases[0].seedVariables needs a seed", "databases[1].seedVariables.bad-name must be a psql variable name"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("Validate() = %v, want %q", err, want)
		}
	}
}

func TestZitadelEntitiesAreValidated(t *testing.T) {
	stack := &Stack{
		Metadata: Metadata{Name: "demo"},
		Services: Services{
			Postgres: &PostgresService{Enabled: Bool(true)},
			Zitadel: &ZitadelService{
				Enabled: Bool(true),
				Projects: []ZitadelProject{
					{ID: "shop", Apps: []ZitadelApp{{Name: "shop-web", RedirectURIs: []string{"http://localhost:3001/cb"}, EnvFile: "../outside.env"}}},
					{ID: "Shop_2", Apps: []ZitadelApp{{Name: "shop-web"}}},
				},
				Users: []ZitadelUser{{Username: "developer"}},
			},
		},
	}
	stack.SetDefaults()
	err := stack.Validate()
	if err == nil {
		t.Fatal("Validate() = nil, want errors")
	}
	for _, want := range []string{
		"projects[0].apps[0].envFile must be a path inside the project",
		"projects[1].id must be lowercase",
		"projects[1].apps[0].name repeats shop-web of project shop",
		"projects[1].apps[0].redirectURIs needs at least one URI",
		"users[0].password is required",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("Validate() = %v, want %q", err, want)
		}
	}
	if got := stack.Services.Zitadel.Users[0].Email; got != "developer@example.com" {
		t.Fatalf("default email = %q", got)
	}
}

func TestSecretValuesTakeOneSourceIncludingALiteral(t *testing.T) {
	stack := &Stack{
		Metadata: Metadata{Name: "demo"},
		Services: Services{Postgres: &PostgresService{Enabled: Bool(true)}},
		Secrets: map[string]SecretDefinition{
			"orders-db-app": {StringData: map[string]SecretValue{
				"username": {Value: "orders_app"},
				"password": {Value: "local", FromEnv: "PASSWORD"},
			}},
		},
	}
	stack.SetDefaults()
	err := stack.Validate()
	if err == nil || !strings.Contains(err.Error(), "secrets.orders-db-app.stringData.password must define exactly one source") {
		t.Fatalf("Validate() = %v", err)
	}
	if strings.Contains(err.Error(), "stringData.username") {
		t.Fatalf("a literal alone is one source: %v", err)
	}
}

func TestTheRegistryPortCannotTakeAnotherServicesPort(t *testing.T) {
	stack := &Stack{
		Metadata: Metadata{Name: "demo"},
		Cluster:  ClusterConfig{Registry: RegistryConfig{Enabled: Bool(true), Port: 5432}},
		Services: Services{Postgres: &PostgresService{Enabled: Bool(true)}},
	}
	stack.SetDefaults()
	err := stack.Validate()
	if err == nil || !strings.Contains(err.Error(), "cluster.registry.port") {
		t.Fatalf("Validate() = %v", err)
	}
	if stack.RegistryHost() != "localhost:5432" {
		t.Fatalf("RegistryHost() = %s", stack.RegistryHost())
	}
}
