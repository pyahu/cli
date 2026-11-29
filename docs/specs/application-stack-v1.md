# The stack an application runs against locally

Status: implemented in v0.13 to v0.16, 2026-11-28.

## Why

The Pyahu Initializer (initializer.pyahu.io) generates a `pyahu.yaml` with every project it produces, one service
or a monorepo of services, and makes `pyahu up` the default way to start the project's local dependencies. A
generated project needs more than the services running: a database per service with the two roles production uses,
an identity provider with the project's OIDC client and a test user already there, a telemetry backend, and the
application's processes on the host (`./gradlew bootRun`, `next dev`) able to connect over HTTPS without manual
steps. The stack file reference (`stack-file-v1alpha1.md`) describes each field; this page records why they exist
and what was measured.

## What was wrong in v0.12.3

Checked against a running stack with ZITADEL v4.15.2:

- The local certificate named only `*.localhost` and `localhost`. curl (LibreSSL), OpenSSL and Node refuse a
  wildcard over a single label, so `curl https://zitadel.localhost` failed although the docs said it worked.
- ZITADEL wrote the service account's and the login client's PATs once into an emptyDir. A new pod (a restart of
  the laptop, a changed template) found it empty, the Login V2 sidecar never got ready, and the pod and the API
  stayed down. The `iam-admin-pat` Secret was also missing from the desired inventory, so pruning deleted it.
- ZITADEL had no declarative projects, applications or users, so a generated project could not sign in.
- PostgreSQL always ran `postgres:<version>-alpine` without a digest, databases and seeds ran only when the volume
  was first initialised, and seeds got no psql variables.
- There was no telemetry service, and the ingress host ports were fixed at 80 and 443.
- On macOS the certificate tests rotated the developer's real CA: they isolated `XDG_CONFIG_HOME` only, and
  `os.UserConfigDir` reads `HOME` there.

## Decisions

1. **Certificates name every host** of an enabled HTTP service, besides `*.localhost` and `localhost`.
2. **`cluster.ingress.http` and `cluster.ingress.https`** move the shared Traefik entrypoints; URLs then carry the
   port. Changing them recreates the cluster, as for every host port.
3. **ZITADEL survives a new pod**: both PATs live in `iam-admin-pat`, are saved from the running pod before a new
   template replaces it, and a `restore-pats` init container copies them back.
4. **PostgreSQL**: `image` takes a full reference and is used by every PostgreSQL container. Every `up` creates the
   missing databases; a seed runs once per database in one transaction with its `seedVariables` as psql variables,
   and `public.pyahu_seeds` records the seeds that committed. A failed seed rolls back and runs again. A volume made
   by an earlier CLI, which seeded in its init script, has its databases counted as seeded. Two `up` running at the
   same time are not supported.
5. **`services.lgtm`** runs `grafana/otel-lgtm`: OTLP on `127.0.0.1:4318/4317`, Grafana at
   `https://grafana.localhost`.
6. **ZITADEL projects, apps and users.** A project is created with a chosen ID (v2 `CreateProject` accepts
   `project_id`). Measured: the JWT access token of a web app of that project carries
   `"aud": ["<client id>", "<project id>"]`, so a service keeps a fixed audience, the same in every environment if
   production names its project the same way. Apps are web OIDC apps (code flow with refresh tokens, client secret
   basic, JWT access tokens, development mode for `http://localhost` redirects); ZITADEL generates the client ID and
   shows the secret once, so the CLI keeps both in `pyahu-zitadel-apps` and regenerates a lost secret. Redirect URIs
   and passwords are set again on every `up`; ZITADEL answers an update without changes with 400
   `COMMAND-1m88i`, which counts as success. Nothing is deleted when it leaves the file.
7. **What an application reads.** No shared env file and no `JDK_JAVA_OPTIONS`: each process gets only what it
   needs.
   - A web app's `envFile` receives `OIDC_ISSUER_URI`, `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET`,
     `NODE_OPTIONS=--use-openssl-ca` and `SSL_CERT_FILE` (mode 0600, values single quoted, written atomically). The
     CLI never replaces a file it did not write and refuses a symbolic link. Measured on Node 26:
     `NODE_EXTRA_CA_CERTS` is ignored when it comes from `--env-file`; `NODE_OPTIONS=--use-openssl-ca` with
     `SSL_CERT_FILE` works and public sites keep working.
   - A Java service needs no secret: its local settings are the generated project's defaults. It gets the trust
     store, `.pyahu/local/certs/truststore.p12` (password `pyahu-local`, which protects nothing: public certificates
     only), through system properties its build passes to `bootRun`. Measured on Java 25: ZITADEL and a public site
     answer with the trust store, and the handshake fails without it.
   - Both trust files hold the NSS public roots (`golang.org/x/crypto/x509roots/fallback`) plus the local CA,
     written again on every `up`. Roots NSS trusts only with extra constraints are left out; a corporate CA of the
     host is not included.
8. **`pyahu token`** signs a declared user in to a declared app without a browser (a ZITADEL session checked with
   the password, the auth request finalised with the login client's PAT, the code exchanged with the app's secret)
   and prints the access token alone on stdout.
9. **`PYAHU_NO_GLOBAL_CONFIG=1`** or `--no-global-config` loads the project file alone.

## The application in the cluster (v0.18)

The application runs on the host for daily work. To check its own manifests (probes, mounted Secrets,
NetworkPolicy) it is deployed into the stack namespace next to its dependencies. Measured on k3d 5.9 with
k3s 1.36 before the change: inside a pod `zitadel.localhost` had no answer (the JVM threw UnknownHostException,
Node returned ENOTFOUND), there was no registry, and the CA ConfigMap held only `ca.crt`.

10. **Every ingress host resolves inside the cluster.** `pyahu up` writes `pyahu.override` into k3s's
    `kube-system/coredns-custom` ConfigMap, one `rewrite ... answer auto` per host to Traefik's Service, and rolls
    CoreDNS when the rewrites change. Other keys of that ConfigMap are kept. Measured: a JVM pod resolves
    `zitadel.localhost` to Traefik and reads `/.well-known/openid-configuration` over HTTPS, issuer
    `https://zitadel.localhost`, the same as on the host.
11. **The CA ConfigMap carries the trust files**: `ca.crt`, `ca-bundle.pem` and `truststore.p12` (binary data,
    password `pyahu-local`), the same local CA and public roots the host gets. Workloads mount it.
12. **An optional registry** (`cluster.registry`): k3d creates it with the cluster and a mirror from
    `localhost:<port>` to its container, so the host pushes and the manifests pull the same image name.
    Measured: an image pushed to `localhost:5111` started in a pod. It is part of the k3d configuration, so adding
    it recreates the cluster.
13. **Literal Secret values** (`value`), for credentials the stack file already holds, such as the role passwords
    a seed takes from `seedVariables`. Deploying the application itself stays outside the CLI.

## Limits

- The application itself runs on the host over plain HTTP (`http://localhost:3001` for a Next.js app); only the
  dependencies are served over HTTPS. Secure cookies and HTTPS redirects of the app are not exercised locally.
- `pyahu up --skip-wait` provisions no database, seed, ZITADEL entity or env file.
- The browser trusts the local CA only after `pyahu certs trust`, once per machine.

## Tests

Unit tests cover the schema, the manifests, the init script, the env file and the trust files. Each change was also
run against a real k3d cluster: a seed failing and running again, a database added on a second `up`, a volume
without `pyahu_seeds`, ZITADEL's pod deleted and back with its login, a lost app secret regenerated, an OTLP span
found in Tempo through Grafana, and `pyahu token` returning a JWT whose `aud` holds the project ID.
