---
title: Local certificates
description: How the Pyahu CLI generates and installs local TLS for localhost and *.localhost.
---

When at least one HTTP UI is enabled, Pyahu CLI generates a local certificate authority (CA), creates a
certificate for `localhost` and `*.localhost`, and writes the certificate and its private key to the
Kubernetes Secret `pyahu-local-tls`. A public CA cannot issue certificates for
these local names.

The certificate names `localhost`, `*.localhost` and the host of every enabled HTTP UI behind Traefik
(`zitadel.localhost`, `kafka-ui.localhost`, `rabbitmq.localhost`). Browsers accept the wildcard for these
hosts, but curl, OpenSSL and Node refuse a wildcard over a single label, so each host is named as well.
Trusting the CA once covers them all.

## Status

```bash
pyahu certs status
```

Expected example after trusting the CA:

```text
local CA:      ~/Library/Application Support/pyahu/certs/ca.crt
CA status:     valid until 2036-06-19
host trust:    trusted
certificate:   .pyahu/local/certs/localhost.crt
cert status:   valid until 2027-07-24
domains:       *.localhost, localhost
```

## Trust the CA on the host

```bash
pyahu certs trust
```

On macOS, the command uses the system trust store and may ask for a password.
After that, command-line clients and browsers should accept the enabled local
UIs over HTTPS.

```bash
curl https://zitadel.localhost/debug/healthz
```

Expected response:

```text
ok
```

## Rotate

```bash
pyahu certs rotate
pyahu certs trust
pyahu up
```

After rotation, run `pyahu up` to update the TLS Secret in the cluster.

## Local paths

| Item | Linux | macOS |
| --- | --- | --- |
| Local CA | `~/.config/pyahu/certs` | `~/Library/Application Support/pyahu/certs` |
| Project certificate | `.pyahu/local/certs` | `.pyahu/local/certs` |
