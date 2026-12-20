# The first alpha: `v0.1.0-alpha.1`

This page says what the first alpha release is, how to install it, what it does
not promise and what is known to be wrong with it. The plan behind it is
[Phase 47](roadmap.md) of the roadmap.

**The tag waits for the gate.** `v0.1.0-alpha.1` is tagged once Phases 37, 38,
39, 40, 41, 47, 50, 51, 52 and 53 are all Completed on main. The owner pushes
the tag; no automation creates one. Until then nothing below exists as a
release, and the commands are the ones the workflows will run for it, not output
anyone has installed.

## What it contains

The gate phases, as the roadmap states their goals:

- **Phase 37, any run can be stopped at any time.** The owner's requirement of
  2026-10-10, so that a run started by mistake can be stopped.
- **Phase 38, what was required and not done.** The record of a finished run
  says, for each success criterion, how it ended.
- **Phase 39, autonomous domain packs behind one gateway.** Every tool call goes
  through one MCP gateway, and the software pack keeps its workspaces, adapters
  and secrets behind it.
- **Phase 40, streams that run without a coordinator.** The four standing
  streams are governed and run by Karakuri itself; a person defines an
  objective, reads what it did, merges or closes its pull requests, and pauses
  it.
- **Phase 41, success a machine can check.** An objective carries success
  criteria that a machine can check.
- **Phase 47, this release.** `GET /api/v1/health` says only that the server is
  up, `/metrics` needs a scrape token, a test keeps every route behind a login,
  what an agent wrote runs without the server's secrets or the operator's `krk`
  session, every build says its version, and a tag publishes the release.
- **Phase 50, an approved action is re-checked when it runs.** An approval that
  waited is checked against the limits in force when the action runs.
- **Phase 51, a model call has one deadline, retries included.**
- **Phase 52, the audit row records the model that answered.** A mismatch with
  the requested model is visible.
- **Phase 53, streams plan their quota and hand off through checkpoints.** The
  deployment manages its coding agent's quota on its own and continues when it
  comes back.

Nothing in the alpha answers a caller who has not logged in, beyond what
logging in needs: `GET /api/v1/health` (`{"status":"ok"}`), the login and
refresh endpoints, and the single sign-on routes.

## Install it

A release for tag `v0.1.0-alpha.1` carries (from
[`release.yml`](../.github/workflows/release.yml)):

- `karakuri_v0.1.0-alpha.1_<os>_<arch>.tar.gz` for `linux` and `darwin`, on
  `amd64` and `arm64`. Each holds `karakuri` (the server) and `krk` (the CLI).
- `SHA256SUMS`, the checksums of those archives.
- `sbom.cdx.json`, the CycloneDX SBOM.
- Release notes, marked as a prerelease because the tag has a suffix.

### Binaries

```bash
VERSION=v0.1.0-alpha.1
OS=linux     # or darwin
ARCH=amd64   # or arm64
BASE=https://github.com/bsenel/karakuri/releases/download/${VERSION}

curl -fsSLO "${BASE}/karakuri_${VERSION}_${OS}_${ARCH}.tar.gz"
curl -fsSLO "${BASE}/SHA256SUMS"

# Checks the archives that are present and ignores the rest of the file.
sha256sum --ignore-missing -c SHA256SUMS      # on macOS: shasum -a 256 --ignore-missing -c SHA256SUMS

tar -xzf "karakuri_${VERSION}_${OS}_${ARCH}.tar.gz"
./krk version
```

`krk version` prints the CLI's version, and the server's too once you have a
session. The server needs the environment of the
[README's "Required env vars"](../README.md#required-env-vars) before it
starts: `KARAKURI_AUTH_JWT_SECRET` (a signing key; there is no default) and, on
a database with no principals, `KARAKURI_AUTH_BOOTSTRAP_PASSWORD`.

### Container image

```bash
docker pull ghcr.io/bsenel/karakuri:0.1.0-alpha.1
```

The image tag is the version without its `v`, for both `linux/amd64` and
`linux/arm64`. A prerelease gets no `latest` tag, so `ghcr.io/bsenel/karakuri:latest`
is not this release.

### Helm chart

[`release-helm.yml`](../.github/workflows/release-helm.yml) publishes the chart
on the same tag, with the chart version and app version both `0.1.0-alpha.1`.
The chart's image tag defaults to its app version, so it installs the image
above.

The chart reads one Secret, `karakuri-secrets`, into the container's
environment. Create it first. The signing key and, for the first start, the
bootstrap password are required; the scrape token is required only when the
Prometheus exporter is enabled (`/metrics` refuses to start without it).

```bash
kubectl create namespace karakuri
kubectl create secret generic karakuri-secrets -n karakuri \
  --from-literal=ANTHROPIC_API_KEY="${ANTHROPIC_API_KEY}" \
  --from-literal=KARAKURI_AUTH_JWT_SECRET="$(openssl rand -base64 32)" \
  --from-literal=KARAKURI_AUTH_BOOTSTRAP_PASSWORD="choose-something" \
  --from-literal=KARAKURI_METRICS_SCRAPE_TOKEN="$(openssl rand -base64 32)"

helm upgrade --install karakuri oci://ghcr.io/bsenel/charts/karakuri \
  --version 0.1.0-alpha.1 -n karakuri
```

No image override is needed: the chart's `image.pullPolicy` defaults to
`IfNotPresent`, so the cluster pulls from GHCR. Then
`kubectl port-forward svc/karakuri 8080:8080 -n karakuri` and log in as
described in the README's "Authentication".

## What it does not promise

- **No migration guarantee between alpha versions.** A later alpha may change
  the database schema, the configuration or the API without a migration path.
  Keep what matters outside the deployment.
- **No `latest` image tag.** A prerelease is published under its version only.
- **No stable API.** [`openapi.yaml`](openapi.yaml) describes this version.

## Known issues

- **GO-2026-6909 (`crewjam/saml` v0.5.1).** The library has no fix. `auth/saml`
  refuses the shapes the advisory abuses (`guardResponse` and `parseResponse`,
  pinned by `advisory_test.go`), so the vulnerable path is guarded, not removed.
  CI lets `govulncheck` report it through an exception in
  [`.govulncheck-exceptions`](../.govulncheck-exceptions), and that exception
  lapses on 2026-12-07. Renewing it, or removing the exception once a fix
  exists, is the owner's decision; after the date the SCA check fails until
  then. If you do not use SAML sign-in, leave it unconfigured.
- **An agent's process can still open the operator's files by absolute path.**
  A coding agent runs with a `HOME` of its own and without the server's
  secrets, so it no longer picks up the operator's `krk` session by default
  (the case found in commit dc0f62c). That is not a boundary against a process
  of the same OS user that looks for the file. The boundary is running the
  server as an OS user that is not the operator's. Do that for any deployment
  other than a developer's own machine.
