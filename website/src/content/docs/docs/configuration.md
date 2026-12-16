---
title: Configuration
description: Choose services, ports, resources and local credentials in pyahu.yaml.
---

The default project file is `pyahu.yaml`. The CLI searches for it from the
current directory upward. Use `--file` or `-f` to point to another path.

## Minimal example

```yaml
apiVersion: cli.pyahu.io/v1alpha1
kind: Stack
metadata:
  name: local-dev
services:
  postgres:
    enabled: true
    ports:
      primary: 5432
    databases:
      - name: app
```

## Complete stack

```yaml
apiVersion: cli.pyahu.io/v1alpha1
kind: Stack
metadata:
  name: platform
services:
  postgres:
    enabled: true
  zitadel:
    enabled: true
    externalURL: https://zitadel.localhost
  rabbitmq:
    enabled: true
  redis:
    enabled: true
  kafka:
    enabled: true
  kafkaConnect:
    enabled: true
    connectors:
      - name: app-cdc
        type: source
        kind: debezium.postgres
        tables:
          include:
            - public.orders
  kafkaUI:
    enabled: true
```

## Ports

**TCP** services expose a host port within the service that owns the endpoint:

```yaml
services:
  postgres:
    ports:
      primary: 15432
  kafka:
    ports:
      bootstrap: 19092
  redis:
    ports:
      client: 16379
```

The **HTTP UIs** (ZITADEL, RabbitMQ, Kafka UI) have no port of their own: they share host ports 80 and
443 through Traefik, the cluster's HTTP router, with `*.localhost` hostnames (`https://kafka-ui.localhost`,
`https://rabbitmq.localhost`, `https://zitadel.localhost`). To change the ZITADEL
domain, use `services.zitadel.externalURL`.

When another program already holds 80 or 443, move the shared entrypoints. The URLs then carry the port,
such as `https://zitadel.localhost:8443`:

```yaml
cluster:
  ingress:
    http: 8080
    https: 8443
```

All host port mappings bind to the IPv4 loopback address (`127.0.0.1`) so the
local services are not published on LAN or other external interfaces.

## Databases and seeds

Each entry under `services.postgres.databases` becomes a database. `pyahu up` creates the ones the server does
not have yet, so a database you add later is created on the next `up` without touching the others.

A `seed` runs once per database, in one transaction, right after the database is created. `seedVariables` are
passed as psql variables, so a seed can be the same script production runs, with its secrets as variables:

```yaml
services:
  postgres:
    image: postgres:18.7@sha256:64c8b0d31e4ab6ea665e8426ea406a94bf52de3c05b3a4a8bf713704eefa9328
    databases:
      - name: orders
        seed: db/roles.sql          # reads :'app_password' and :'migrator_password'
        seedVariables:
          app_password: local
          migrator_password: local
```

If the seed fails, nothing of it stays and the next `up` runs it again. `image` takes a full reference, such as
the one production runs; without it the CLI runs `postgres:<version>-alpine`.

## Sign-in for your app

ZITADEL can come up with your app's project, its OIDC client and a user to sign in with:

```yaml
services:
  zitadel:
    projects:
      - id: shop                     # tokens carry it in aud
        roles: [orders.viewer, orders.operator]
        initialGrants:
          developer: [orders.operator]
        apps:
          - name: shop-web
            redirectURIs: [http://localhost:3001/api/auth/oauth2/callback/oidc]
            envFile: frontends/web/.env.pyahu
    users:
      - username: developer
        password: Password1!
```

`pyahu up` writes the app's client ID and secret, the issuer and the Node trust settings to `envFile`. Keep the
file out of git and sign in as `developer`. Next.js reads `.env.development.local` on its own; a Node app run by
hand takes `node --env-file=.env.pyahu ...`. A Java service trusts the local CA with
`-Djavax.net.ssl.trustStore=.pyahu/local/certs/truststore.p12 -Djavax.net.ssl.trustStorePassword=pyahu-local`.

For a local portal that manages access, add `initialProjectOwners: [developer]` to the project.
This optional setting grants ZITADEL's PROJECT_OWNER to an existing local test user once. The owner
can administer the entire project. Use a dedicated test stack and leave this out for regular app users.
Removing a membership in ZITADEL survives later runs against the same stack.

With `roles`, the CLI creates missing project roles and enables role assertions on the project and its
JWT clients. `initialGrants` seeds one assignment per declared user and project on the first successful
setup. Manage subsequent changes in ZITADEL. Running `pyahu up` again against the same cluster leaves
edits and revocations in place. A fresh stack starts with the declared assignments.

Read `urn:zitadel:iam:org:project:shop:roles` for this project and match the organization ID from
`OIDC_ORGANIZATION_ID` in the app's env file. [ZITADEL role claims](https://zitadel.com/docs/guides/integrate/retrieve-user-roles)
describe the token format.

## Run your app in the cluster

Your app normally runs on the host. To check its own manifests, its probes, mounted Secrets or NetworkPolicy,
deploy it into the stack's namespace, `<name>-dev`, next to its dependencies. There they answer on their service
names, such as `postgres:5432` and `lgtm:4318`, and three things work as they do on the host:

- **Images.** A registry runs next to the cluster on `127.0.0.1:5111`. Push `localhost:5111/orders:1` from the host
  and name the same image in the manifests; the nodes pull it from the registry. Adding it, or changing its port,
  recreates the cluster.

  ```yaml
  cluster:
    registry:
      enabled: true
      port: 5111        # the default
  ```

- **Host names.** Inside the cluster the host of every HTTP service resolves to the ingress, so a pod reaches
  `https://zitadel.localhost` with the same certificate and the same issuer as the browser.
- **Trust and credentials.** The ConfigMap `pyahu-local-ca` holds `ca.crt`, `ca-bundle.pem` and `truststore.p12`
  (password `pyahu-local`), the local CA with the public roots: mount it and point the JVM or Node at it. A Secret
  with literal values gives the app the credentials its database seed created:

  ```yaml
  secrets:
    orders-db-app:
      stringData:
        username: {value: orders_app}
        password: {value: local}
  ```

## Apply or recreate?

`pyahu up` reconciles the Kubernetes resources generated from the current
file. It updates service configuration, images, Secrets, ConfigMaps, workloads,
topics and connector registrations without requiring a new cluster.

Some settings belong to k3d itself and are fixed at cluster creation:

- cluster name, server and agent counts;
- k3s image and Docker network;
- the persistent storage bind;
- host port mappings;
- the image registry.

If one of these settings changes, `pyahu up` reports the exact drift. Recreate
the cluster to apply it:

```bash
pyahu down
pyahu up
```

Plain `pyahu down` retains the bound service data, so this is the normal path
for adding a service that needs a new host port. Removing services does not
silently remove their persistent volume claims.

## Kubernetes version

Pyahu defaults to `rancher/k3s:v1.36.4-k3s1`, matching the Kubernetes 1.36
`client-go` dependency used by the CLI. The real smoke workflow tests that
default and the previous supported minor, currently k3s 1.35.

You can set `cluster.k3sVersion` to another image tag when necessary, but
versions outside that tested window are best effort. The default and the tested
previous minor are updated as Kubernetes support moves forward.

## Resource requirements

The CLI and its generated control layer are lightweight, but the services are
the real databases, brokers, and identity server. Their current configured
resources are:

| Preset | Pod CPU requests | Pod memory requests | Pod memory limits | Persistent storage |
| --- | ---: | ---: | ---: | ---: |
| `minimal` | 50m | 128Mi | 512Mi | 2Gi |
| `platform` | 560m | 1,488Mi | 4,896Mi | 9Gi |

These totals exclude k3s, Traefik, container images, build cache, and transient
Jobs. Actual memory use is normally below the limits, but Docker must have room
for bursts and Kubernetes system components. For the complete `platform`
preset, start with at least 4 CPU cores, 8GiB of memory available to the
container runtime, and 15GiB of free disk. The `minimal` PostgreSQL preset is the
better starting point on constrained machines.

Pyahu does not currently enforce host CPU, memory, or disk minimums in
`doctor`; inspect the resources assigned to Docker Desktop, Colima, or your
other container runtime if pods remain pending or are OOM-killed.

Do not use `cluster.ports` in new files. The CLI accepts the legacy format for
compatibility, but service-owned port fields are the supported surface.

:::caution[Upgrading from an old `pyahu.yaml`]
`pyahu init` already generates the new format. If your file was created by an
earlier version, it may have `externalURL: https://zitadel.localhost:8443` with a
hardcoded port, and ZITADEL will insist on `:8443`, which is no longer mapped. Replace it
with `externalURL: https://zitadel.localhost` (without the port) and run `pyahu up`. The
`zitadel.ports`, `rabbitmq.ports.management`, and `kafkaUI.ports.http` fields are still
accepted, but they are ignored.
:::

## Valkey (service key `redis`)

The `redis` service runs a single Valkey instance (Redis-compatible), with append-only file (AOF)
persistence enabled by default:

```yaml
services:
  redis:
    enabled: true
    image: valkey/valkey     # use `redis` for the official Redis image
    version: 8.1-alpine
    ports:
      client: 6379
    auth:
      password: ""           # empty starts the server without --requirepass
    appendOnly: true
    storage: 1Gi
```

`appendOnly: true` is the default because an application that uses the `WAITAOF`
durability barrier fails **every write** when AOF is off — it does not merely
lose durability.

Inside the cluster, other workloads (Kafka Connect, for example) reach Redis at
`redis.<namespace>.svc.cluster.local:6379`. The host port is only for processes
on your machine.

Adding Redis to a cluster that is already running requires `pyahu down` and
`pyahu up`: the host port mapping is fixed when the cluster is created.

## Global config

You can define global defaults in the system configuration directory:

| System | Typical path |
| --- | --- |
| Linux | `~/.config/pyahu.yaml` |
| macOS | `~/Library/Application Support/pyahu.yaml` |

The global file is loaded first; the project's `pyahu.yaml` overrides the values.

Set `PYAHU_NO_GLOBAL_CONFIG=1`, or pass `--no-global-config`, to load the project's file alone: in CI, or when a
team wants the file in the repository to be the whole stack.

## Local credentials

PostgreSQL, ZITADEL and RabbitMQ credentials can live in the project
`pyahu.yaml` or in the global config.
Credentials embedded in PostgreSQL, RabbitMQ, and Redis connection URLs are
percent-encoded, so passwords containing characters such as `@`, `:`, or `/`
remain valid. The separate password environment variables retain their original
unencoded values.

Command summaries mask credentials. Run `pyahu env` when an application needs
the real values.

For PostgreSQL, changing the password after the volume already exists updates
the Secret and CLI output, but the user inside the database may keep the old
password. Change the role password inside PostgreSQL or reset the stored data.

## Data lifecycle

`pyahu down` removes the k3d cluster and retains local data under
`~/.pyahu/clusters/<cluster>/storage`. `pyahu down --purge-data` permanently
removes that directory after confirmation.

For Kafka Connect, a successful `pyahu up` records the connector names managed
by the stack. A previously managed connector is deleted when its name is
removed from `pyahu.yaml`; connectors registered manually are left alone.
Kafka topics and service volumes are retained unless you explicitly purge the
stack data.
