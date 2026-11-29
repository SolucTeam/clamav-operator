# MCP Server (read-only)

The ClamAV Operator ships a **read-only MCP (Model Context Protocol) server** that lets
AI agents (Claude Code, Claude Desktop, OpenCode, ...) inspect and reason about
your antivirus scans.

The server is deployed **in-cluster as a shared team service** (HTTP transport).
AI agents connect to it over the network with a Kubernetes token: no local build,
no local kubeconfig for the agent, and updates are rolled out by GitOps like the
rest of the operator.

| Transport | Use case | Authentication |
|---|---|---|
| `http` — **standard mode** | Shared team service deployed in-cluster; how every user connects from their workstation | `tokenreview` (default): Kubernetes Bearer token, per-user RBAC — or `oidc`: JWT from an external authorization server, group impersonation |
| `stdio` | Development only: run the binary locally against your kubeconfig | Ambient kubeconfig |

In both modes the server is **strictly read-only** (Kubernetes `get`/`list` only) and
**audit-logged**: every tool call produces a structured JSON entry with the caller
identity, arguments, outcome and duration.

## Tools

| Tool | Description |
|---|---|
| `list_scans` | List `NodeScan`s or `ClusterScan`s, optionally filtered by namespace and phase |
| `get_scan` | Full status of one scan: phase, timing, counters, per-node breakdown, failure reason |
| `list_infections` | Infected files aggregated across scans: node, path, viruses, size, detection time |
| `get_cluster_status` | Operational overview: scans by phase, totals, infected nodes, active schedules |
| `list_schedules` | `ScanSchedule`s: cron expression, suspension state, last/next run |
| `list_policies` | `ScanPolicy`s: paths, exclusions, limits, quarantine and notification config |

Access is governed by the RBAC of **the caller's own token**: an agent can never see
more than the user behind the request.

## Deploy with Helm (ops)

```yaml
# values-mcp.yaml
mcpServer:
  enabled: true
  ingress:
    enabled: true
    host: mcp.clamav.example.com
```

```bash
helm upgrade --install clamav-operator ./helm/clamav-operator \
  -f values-mcp.yaml -n clamav-system
```

This creates a dedicated Deployment + Service, a read-only `Role` on the four CRDs
(`nodescans`, `clusterscans`, `scanschedules`, `scanpolicies`), the
`system:auth-delegator` ClusterRoleBinding (needed for TokenReview), and an optional
Ingress with cert-manager TLS.

### Alternative: `auth: oidc` (external authorization server)

When your tokens are **not** Kubernetes tokens but JWTs from an OAuth2/OIDC
authorization server (Keycloak, Dex, Auth0, or a self-hosted token issuer), use
`auth: oidc`. The MCP server validates the JWT itself — signature via the
issuer's JWKS, `iss`, `aud`, `exp`, optional revocation introspection — and
then impersonates the token's **groups**, so callers are bound by the group's
RBAC. This allows *one token per environment, valid on every cluster of that
environment* (each cluster's MCP server accepts its own audience).

```yaml
# values-mcp.yaml
mcpServer:
  enabled: true
  ingress:
    enabled: true
    host: mcp.clamav.example.com
  auth: oidc
  oidc:
    issuerUrl: https://issuer.example.com   # must match the token "iss"
    audience: clamav-prod                   # scope tokens per environment
    requiredGroup: clamav-mcp-users         # group the token must carry
    # introspectionUrl: https://issuer.example.com/introspect  # optional revocation checks
    # caSecret: issuer-ca                   # Secret with the issuer CA (private CA)
    # egressCIDRs: ["10.36.0.0/16"]         # issuer reachability (NetworkPolicy)
```

With `auth: oidc`, the chart additionally creates:

- an impersonation `ClusterRole` for the MCP ServiceAccount, **restricted by
  `resourceNames` to the single expected group** — a compromised MCP server
  cannot impersonate any other user or group;
- the reader `Role` bound to that **group** (not the ServiceAccount), so every
  caller runs under the same read-only permissions.

Token requirements: signed by the issuer (`RS256`/`ES256`/...), `iss` =
`issuerUrl`, `aud` = `audience`, not expired, and carrying `requiredGroup` in
the groups claim (`oidc.groupsClaim`, default `groups`).

> Token revocation: without `introspectionUrl`, revocation relies on token
> expiry. With it, results are cached ~1 minute and an unreachable issuer
> fails **open** — already-issued tokens keep working when the issuer is down.

## Onboard a user (admin)

Each user gets a dedicated ServiceAccount bound to a read-only role:

```yaml
# mcp-user-alice.yaml
apiVersion: v1
kind: ServiceAccount
metadata:
  name: mcp-alice
  namespace: clamav-system
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: mcp-alice-reader
  namespace: clamav-system
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: clamav-operator-mcp-reader   # the read-only Role created by the chart
subjects:
- kind: ServiceAccount
  name: mcp-alice
  namespace: clamav-system
```

> Adjust the Role name to the release name (`<release>-mcp-reader`).
> To scope a user to a single namespace, create the RoleBinding in that namespace
> instead, or set `mcpServer.namespace` on a dedicated MCP instance.

## Connect an AI agent (user)

### 1. Get a token

Quick start:

```bash
export CLAMAV_MCP_TOKEN=$(kubectl create token mcp-alice -n clamav-system --duration=12h)
```

### 2. Configure the client

**OpenCode** (`opencode.jsonc`):

```jsonc
{
  "mcp": {
    "servers": {
      "clamav-operator": {
        "type": "remote",
        "url": "https://mcp.clamav.example.com/mcp",
        "oauth": false,
        "headers": {
          "Authorization": "Bearer {env:CLAMAV_MCP_TOKEN}"
        }
      }
    }
  }
}
```

**Claude Code**:

```bash
claude mcp add clamav-operator \
  --transport http --url https://mcp.clamav.example.com/mcp \
  --header "Authorization: Bearer $CLAMAV_MCP_TOKEN"
```

**Claude Desktop / other clients**: add a remote MCP server pointing at the same URL
with the same `Authorization` header.

### How authentication works

1. The caller sends `Authorization: Bearer <token>`.
2. The MCP server validates it via the **TokenReview** API.
3. The request is then executed with a Kubernetes client bound to **that exact
   token**: each caller is restricted by their own RBAC, per request, per cluster.
4. Tokens are never logged or persisted.

Unauthenticated requests get `401` before any MCP processing. The MCP ServiceAccount
needs `system:auth-delegator` — a sensitive but standard delegation right, scoped
to this dedicated ServiceAccount.

### Multi-cluster: one MCP server for a whole environment

A single MCP server can expose **several clusters at once**. Pass one
mono-context kubeconfig file per target cluster, comma-separated:

```bash
clamav-operator-mcp --transport=http --auth=oidc \
  --oidc-issuer-url=https://issuer.example.com \
  --oidc-audience=clamav-prod \
  --kubeconfig=/etc/clusters/main/kubeconfig,/etc/clusters/dmz/kubeconfig,/etc/clusters/observability/kubeconfig
```

The **cluster name is the kubeconfig context name** — each file must hold
exactly one context (or set `current-context`). Deployment-wise, each
kubeconfig lives in a Secret (typically synced from Vault by an
ExternalSecret) and the chart wires everything:

```yaml
mcpServer:
  enabled: true
  auth: oidc
  # ... oidc block ...
  clusterKubeconfigs:
  - name: main
    secretName: kubeconfig-zex-prod-main
  - name: dmz
    secretName: kubeconfig-zex-prod-dmz
```

In multi-cluster mode:

- listing tools (`list_scans`, `list_infections`, `get_cluster_status`,
  `list_schedules`, `list_policies`) **aggregate every cluster**; each
  result entry carries a `cluster` field;
- `cluster` is also an **optional input** to target one cluster;
- `get_scan` **requires** `cluster` (a scan name is only unique within a
  cluster);
- `get_cluster_status` returns one entry per cluster plus aggregated
  `totals`.

Single-cluster deployments (no `clusterKubeconfigs`) keep the exact same
output shape as before — no `cluster` field, no required parameter.

> Multi-cluster requires `auth: oidc` (or `none` for local development):
> `tokenreview` validates tokens against one local API server and cannot
> span clusters. The remote clusters must hold a ServiceAccount whose only
> extra right is impersonating the expected group (see the
> `clamav-mcp-agent` pattern in the GitOps repository); the kubeconfig
> carries that agent's token.

## Flags

| Flag | Description | Modes |
|---|---|---|
| `--transport` | `http` (deployment) or `stdio` (development) | both |
| `--http-addr` | HTTP listen address (default `:8080`) | http |
| `--auth` | `tokenreview` (default), `oidc` or `none` | http |
| `--namespace` | Restrict every tool to this namespace (default: all readable namespaces) | both |
| `--oidc-issuer-url` | OIDC issuer whose tokens are accepted (required in `oidc`) | http |
| `--oidc-audience` | Expected token audience (required in `oidc`) | http |
| `--oidc-jwks-url` | JWKS URL override (default: OIDC discovery) | http |
| `--oidc-groups-claim` | Claim carrying the caller's groups (default `groups`) | http |
| `--oidc-username-claim` | Claim used as the audit identity (default `preferred_username`) | http |
| `--oidc-required-group` | Group the token must carry (empty disables the check) | http |
| `--oidc-introspection-url` | RFC 7662 introspection endpoint for revocation checks (optional) | http |
| `--oidc-client-id` / `--oidc-client-secret` | Introspection credentials (optional) | http |
| `--oidc-ca-file` | PEM CA bundle verifying the issuer TLS certificate (optional) | http |
| `--kubeconfig` | Kubeconfig path(s), comma-separated for multi-cluster mode (one mono-context kubeconfig per cluster, name = context name; defaults to `$KUBECONFIG`, in-cluster, then `~/.kube/config`) | both |
| `--version` | Print version and exit | both |

## Development mode (stdio)

For local development against your own kubeconfig — operator contributors only:

```bash
make build-mcp
# -> bin/clamav-operator-mcp
claude mcp add clamav-operator -- /path/to/bin/clamav-operator-mcp
```

In this mode the agent runs with your kubeconfig credentials (renewal handled by the
kubeconfig itself, e.g. OIDC/exec plugins). It is not the team distribution channel.

## Audit log

Every tool call emits one structured JSON line (stdout in HTTP mode for container
log collection, stderr in stdio mode):

```json
{
  "level": "info",
  "ts": "2026-11-28T10:42:17Z",
  "logger": "mcp-audit",
  "msg": "tool_call",
  "user": "system:serviceaccount:security:mcp-alice",
  "tool": "list_infections",
  "arguments": {"nodeName": "node-a"},
  "result": "ok",
  "count": 3,
  "durationMs": 84
}
```

- `user` is the TokenReview-authenticated principal — answer *who* listed *what*,
  *when*.
- No secrets are ever logged: tokens and headers never reach the audit layer.
- `ScanPolicy` is only served in `v1alpha1` (no `v1beta1` version exists); the other
  resources are read through `v1beta1` (the storage/hub version).

## Example prompts

- *"What is the current antivirus status of my cluster?"* → `get_cluster_status`
- *"Which files were infected by the last scan on node-a?"* → `list_infections --nodeName node-a`
- *"Show me the failed scans of the last cluster scan"* → `get_scan --name <cluster-scan>`

## Notes

- In **stdio** mode all logging goes to **stderr**; stdout is reserved for the MCP
  protocol. In **http** mode logs go to **stdout** for container log collection.
- MCP Streamable HTTP sessions are stateful (`Mcp-Session-Id`): keep 1 replica or use
  a sticky-session load balancer.
- Infected-file lists in `NodeScan.status` are capped by the operator (first 100
  entries); `list_infections` reports `truncated: true` when that limit was hit.
