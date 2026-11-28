# Pyahu CLI Specifications

This directory contains the working specifications for the first Pyahu CLI
release.

Start here:

- [V1 local cluster product specification](pyahu-cli-v1.md)
- [V1 stack file schema](stack-file-v1alpha1.md)
- [V1 implementation plan](implementation-plan-v1.md)
- [Redis service, Kafka Connect plugins, and deferred connectors](redis-and-connect-plugins-v1.md) (v0.6.x)
- [The stack an application runs against locally](application-stack-v1.md) (v0.13 to v0.16): ZITADEL
  projects, apps and users, reconciled databases, Grafana LGTM and the trust files

The v1 scope is intentionally narrow: a local k3d cluster that provisions the
base infrastructure services developers need to start building on Pyahu:
PostgreSQL, ZITADEL, RabbitMQ, Kafka, Kafka Connect with Debezium, and Kafka UI.
v0.6.x adds Redis (Valkey), declarative Kafka Connect plugins, and deferred
connector registration.
