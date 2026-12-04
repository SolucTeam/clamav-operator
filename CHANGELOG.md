# Changelog

All notable changes to this project will be documented in this file.

## Unreleased

## 🚀 Features

* feat: read-only MCP server (`cmd/mcp-server`) exposing scans, infections, schedules and policies to AI agents (`list_scans`, `get_scan`, `list_infections`, `get_cluster_status`, `list_schedules`, `list_policies`)
* feat: MCP server HTTP transport (`--transport=http`) for in-cluster team deployment, with Bearer token authentication via the Kubernetes TokenReview API (per-user RBAC) and `--auth=none` for local dev
* feat: MCP audit logging — one structured JSON line per tool call (caller identity, arguments, outcome, counters, duration), never containing secrets
* feat: Helm chart `mcpServer.enabled` — Deployment, Service, dedicated ServiceAccount, read-only Role on the 4 CRDs, `system:auth-delegator` binding, optional Ingress (TLS) and NetworkPolicy
* docs: HTTP-first onboarding for AI agents (client config, per-user ServiceAccount manifests)
* build: multi-arch `clamav-operator-mcp` image (`build/Dockerfile.mcp`, distroless), `docker-build-mcp`/`docker-push-mcp` targets, dedicated GHCR CI job


## [v0.11.1] - 2026-12-04

## 🚀 Features

_No new features_

## 🐛 Bug Fixes

* fix(chart): unblock the MCP pod egress to NodeLocal DNS and the API server (#98) (750b558)

## 🔧 Other Changes

* chore: update CHANGELOG for v0.11.0 (e1dae0f)


## [v0.11.0] - 2026-11-29

## 🚀 Features

* feat: read-only MCP server (stdio + HTTP/TokenReview + audit + Helm) (#97) (b1f9c02)

## 🐛 Bug Fixes

_No bug fixes_

## 🔧 Other Changes

* feat: read-only MCP server (stdio + HTTP/TokenReview + audit + Helm) (#97) (b1f9c02)
* chore: update CHANGELOG for v0.10.0 (aac4d41)


## [v0.10.0] - 2026-11-09

## 🚀 Features

* feat: TLS CA bundle support for private signature registries (#94) (1530386)

## 🐛 Bug Fixes

_No bug fixes_

## 🔧 Other Changes

* chore: update CHANGELOG for v0.9.0 (984bc14)


## [v0.9.0] - 2026-11-06

## 🚀 Features

* feat: registry-based signature delivery for scanner Jobs (#91) (2c2682a)

## 🐛 Bug Fixes

_No bug fixes_

## 🔧 Other Changes

* ci(deps): bump actions/checkout from 4 to 6 (#4) (18df70a)
* build(docker): bump node in /scanner (#56) (4c98f08)
* chore: update CHANGELOG for v0.8.5 (1ddc0cb)


## [v0.8.5] - 2026-10-31

## 🚀 Features

_No new features_

## 🐛 Bug Fixes

* fix(ci): use merge-base in commit validation and sensitive-files checks (#82) (1c325ff)

## 🔧 Other Changes

* ci: auto-merge Dependabot majors for GitHub Actions, bump fetch-metadata to v3 (#81) (d67e920)


## [Unreleased]

## 🐛 Bug Fixes

* fix(rbac): regenerate ClusterRole — startup checks (namespaces, serviceaccounts,
  services, endpoints) and scanpolicies/status were missing from the kustomize
  path, causing exit(1) at startup
* fix(helm): certManager.enabled=false was a dead path (webhook Secret never
  rendered, empty caBundle + failurePolicy=Fail rejected all CR writes);
  BYO certificates now work and the render fails fast when misconfigured
* fix(helm): defaultScanPolicy scanner jobs now get mandatory memory defaults
  (requests 1Gi / limits 2Gi); operator resources defaulted; ghost
  scanner.resources value removed
* fix(helm): freshclam image 1.3 (EOL) → 1.4
* fix(api): IncrementalConfig (Enabled/Strategy/MinTimeBetweenScans/
  CacheExpiration) now survives v1alpha1↔v1beta1 conversion for objects
  created natively in v1beta1 — incremental scans were silently disabled
* fix(api): SSRF validation of Slack/Teams/webhook notification URLs
  (https-only, private/metadata/loopback/in-cluster targets rejected)
* fix(api): /host/proc-style paths no longer bypass the dangerous-paths check
* fix(security): webhook URLs (containing Slack/Teams tokens) redacted from
  logs and Kubernetes Events
* fix(security): scanner Jobs drop HostPID/HostIPC/SYS_ADMIN (audit: no file
  scanning use, pure attack surface)
* fix(kustomize): 2 operator replicas + PodDisruptionBudget (failurePolicy=Fail
  availability during drains)
* fix(metrics): per-ClusterScan gauge series purged on deletion (unbounded
  growth with schedule-created scans)

## 🔧 Other Changes

* chore: pin all floating images (manager placeholder restored for
  `kustomize edit set image`, helm test kubectl, controller-gen in release)
* chore: add helm.sh/resource-policy: keep to the packaged CRDs
* docs: sync installation docs (5 CRDs, operator.replicaCount, namespaces)

## [v0.8.3] - 2026-10-31

## 🚀 Features

_No new features_

## 🐛 Bug Fixes

* Merge pull request #80 from SolucTeam/fix/clamav-image-tag-removed-from-dockerhub (0282b1f)
* fix(helm): bump clamav image tag from removed 1.3 to 1.4 (6e5d130)

## 🔧 Other Changes

* Merge pull request #78 from SolucTeam/chore/community-foundations (f98537b)
* chore: add Artifact Hub repository ID to metadata file (e73e897)
* chore: add community foundation files (contributing, CoC, security, templates, adopters, artifacthub metadata) (5a60c30)
* chore: update CHANGELOG for v0.8.2 (e4a83aa)

## [v0.8.2] - 2026-10-09

## 🚀 Features

_No new features_

## 🐛 Bug Fixes

* Merge pull request #76 from SolucTeam/fix/nodescantemplate-optional-nodename (971cfaa)
* fix(chart+operator): make nodeName optional in clusterScan.nodeScanTemplate (5b11aeb)

## 🔧 Other Changes

* chore: update CHANGELOG for v0.8.1 (1b767c3)


## [v0.8.1] - 2026-10-09

## 🚀 Features

_No new features_

## 🐛 Bug Fixes

* Merge pull request #75 from SolucTeam/fix/incremental-crds-and-scan-failure-reporting (6373832)
* fix(chart+operator): auto-upgrade CRDs, propagate smart strategy, diagnose scan failures (3a649f3)

## 🔧 Other Changes

* chore: update CHANGELOG for v0.8.0 (47a8456)


## [v1.1.1] - 2026-10-09 (helm chart 1.1.1)

## 🐛 Bug Fixes

* fix(operator): diagnose never-started scan pods instead of "UnknownError (exit 0)"
  * `getJobFailureInfo` only read `State.Terminated`. A pod rejected by kubelet
    admission (node out of memory), unschedulable, or stuck on image pull has
    no terminated container, so every such failure was reported as
    `UnknownError (exit 0)`. It now reports the pod-level reason
    (OutOfmemory/Evicted/NodeLost), the PodScheduled=False reason
    (Unschedulable), the container Waiting reason (ImagePullBackOff, …) and
    the previous termination of a restarted container, with exit code -1 when
    the container never ran.
* fix(operator): PartiallyCompleted ClusterScans treated as successful for
  history retention and lastSuccessfulTime
  * A ClusterScan with a single failed node (PartiallyCompleted) was filed
    under the failed history: `lastSuccessfulTime` froze at the last 100%-clean
    run and history was pruned by `failedScansHistoryLimit` (3) instead of
    `successfulScansHistoryLimit` (5).
* fix(operator): stop logging "Reconciler error: … not found" on ClusterScan
  history pruning
  * The ScanSchedule history cleanup deletes old ClusterScans while the
    ClusterScan controller may still hold a queued reconcile for them; the
    status Patch then fails with NotFound and logs an error-level "Reconciler
    error". NotFound on the four ClusterScan patches is now treated as the
    benign race it is.
* fix(helm): CRDs never upgraded and smart strategy silently pruned
  * **Duplicate CRD manifests removed** — `crds/` shipped two divergent copies
    of each CRD (`nodescans.yaml` next to `clamav.io_nodescans.yaml`, …). Helm
    applies `crds/` alphabetically, so the stale copies (missing `smart`
    strategy, `maxAge` default 24) were applied LAST and won at install time.
    Only the canonical controller-gen files (`clamav.io_*.yaml`) remain.
  * **CRD auto-upgrade hook added** (`templates/crds-upgrade.yaml`, toggle
    `crdsUpgrade.enabled`) — Helm treats `crds/` as install-only and Flux
    helm-controller defaults to the same behaviour, so schema changes never
    reached existing clusters and the API server silently pruned new fields on
    admission. The hook applies the CRD manifests on every install/upgrade
    (`kubectl apply --server-side`) and waits for the Established condition,
    before the default ScanPolicy/ScanSchedule hooks run.
  * **default-scanschedule.yaml: strategy/incrementalConfig rendered at the
    wrong nesting level** — they were emitted directly under `clusterScan`
    while the CRDs (and Go types) expect them under
    `clusterScan.nodeScanTemplate`; the API server pruned them, every NodeScan
    fell back to the `full` strategy and incremental scanning never activated.
  * **`fullScanInterval` accepted as alias** of `baselineInterval` in
    `defaultScanSchedule.incrementalConfig` (matches the v1beta1 CRD field
    name; explicit values win over the chart default), and
    `skipUnchangedFiles` is only rendered when the key exists (an absent key
    previously rendered the literal string `<no value>`).


## [v0.8.0] - 2026-07-24

## 🚀 Features

* Merge pull request #74 from SolucTeam/fix/notifications-failure-alerting-and-operator-bugs (b29e732)
* feat(notifications): alert on scan failures + fix 8 operator bugs + update Helm chart (eb72c4b)

## 🐛 Bug Fixes

_No bug fixes_

## 🔧 Other Changes

* chore: update CHANGELOG for v0.7.4 (cc1409d)


## [v0.7.4] - 2026-07-20

## 🚀 Features

_No new features_

## 🐛 Bug Fixes

* Merge pull request #73 from SolucTeam/feat/clamav (8fec605)
* fix: resolve 5 critical security and validation bugs (bbb845d)

## 🔧 Other Changes

* chore: update CHANGELOG for v0.7.3 (515f1ad)


## [v0.7.3] - 2026-06-18

## 🚀 Features

_No new features_

## 🐛 Bug Fixes

* Merge pull request #67 from SolucTeam/feat/clamav (4b69af7)
* fix: clamav operator imcrementation config (7da6900)

## 🔧 Other Changes

* chore: update CHANGELOG for v0.7.2 (be2b023)


## [v0.7.2] - 2026-05-26

## 🚀 Features

_No new features_

## 🐛 Bug Fixes

* Merge pull request #60 from SolucTeam/fix/incremental-scan-and-helm-wiring (4614040)
* fix: incremental scan, helm wiring, and remove hardcoded resources (b5bb891)

## 🔧 Other Changes

* refactor(scanner): single clamscan --file-list per scan job (standalone) (57f4d46)
* chore: update CHANGELOG for v0.7.1 (8870fea)


## [v0.7.1] - 2026-05-07

## 🚀 Features

_No new features_

## 🐛 Bug Fixes

* Merge pull request #55 from SolucTeam/fix/crd-float64-cpu-field (205a8b9)
* fix(operator): rename ScannerCPUUserSeconds float64 to ScannerCPUUserMilliseconds int64 (35152d1)

## 🔧 Other Changes

_No other changes_


## [v0.6.1] - 2026-05-06

## 🚀 Features

_No new features_

## 🐛 Bug Fixes

* Merge pull request #53 from SolucTeam/fix/configurable-job-deadline (d3af41f)
* fix(operator): make scanner Job activeDeadlineSeconds configurable (9b83ffc)

## 🔧 Other Changes

* chore: update CHANGELOG for v0.6.0 (3e174b5)


## [v0.6.0] - 2026-05-06

## 🚀 Features

* Merge pull request #52 from SolucTeam/feat/scan-report-rotation (d8fe97b)
* feat(scanner): add automatic report rotation to prevent unbounded disk growth on hostPath (af9bbd8)

## 🐛 Bug Fixes

_No bug fixes_

## 🔧 Other Changes

* chore: update CHANGELOG for v0.5.8 (06d408c)


## [Unreleased]

## 🚀 Features

* feat(scanner): automatic rotation of scan reports on the node hostPath — keeps the N most recent JSON reports per node (default 30) and deletes older ones after each scan, preventing unbounded disk growth. Configurable via `scanner.incremental.maxScanReports` (Helm) or `MAX_SCAN_REPORTS` env var.
* feat(scanner): automatic pruning of stale incremental cache entries — files deleted from the node filesystem are removed from the cache at the end of each scan, keeping cache size proportional to the actual number of files on the node.
* feat(operator): `activeDeadlineSeconds` is now configurable via `--job-active-deadline-seconds` flag and `scanner.jobActiveDeadlineSeconds` Helm value (default 0 = keep 7200 s built-in). Allows operators with large filesystems to increase the Job timeout beyond 2 h.
* feat(observability): add 8 new Prometheus metrics — `clamav_scan_files_per_second`, `clamav_scanner_memory_rss_bytes`, `clamav_scanner_cpu_user_seconds`, `clamav_signature_db_age_seconds`, `clamav_job_oom_kills_total`, `clamav_parse_retries_total`, `clamav_cache_invalidations_total`, `clamav_cache_age_seconds`. Total metric count: 33.
* feat(observability): add 6 new PrometheusRule alerts — `ClamAVSignaturesStale`, `ClamAVOOMKillsElevated`, `ClamAVScanStuck`, `ClamAVHighScanDuration`, `ClamAVLowScanThroughput`, `ClamAVOperatorReconcileErrors`. Total alert count: 14.
* feat(observability): fix 3 existing alert bugs — `ClamAVScanFailed` false negatives (window/for mismatch), `ClamAVNoRecentScans` permanent trigger on nodes that never scanned (timestamp=0 guard), `ClamAVWebhookCertExpiringSoon` silent failure when cert-manager is not installed (`absent()` guard).
* feat(observability): raise `ClamAVScanStuck` threshold from 3 h to 10 h to avoid false positives on large filesystems.
* feat(scanner): emit `memory_rss_bytes` and `cpu_user_seconds` in the `scan_complete` log line — Node.js process resource usage at end of scan.
* feat(scanner): emit `signature_db_mtime_seconds` in the `scan_complete` log line — mtime of the newest `.cvd`/`.cld` file, used by the operator to compute `clamav_signature_db_age_seconds`.
* feat(scanner): emit `cache_age_seconds`, `cache_invalidation_reason`, `cache_tracked_files`, `cache_tracked_bytes` in the `scan_complete` log line — enables cache health metrics and invalidation tracking.
* feat(operator): surface `scannerMemoryRSSBytes` and `scannerCPUUserSeconds` in `NodeScan.Status` — persisted to the CRD and converted between v1alpha1/v1beta1.
* feat(operator): detect OOMKilled scanner pods (exit code 137) and increment `clamav_job_oom_kills_total`.
* feat(operator): call `removeForceFullScanAnnotation` in both the Completed and Failed handlers — annotation is now reliably cleaned up after every forced scan.
* feat(operator): `recordScanPolicyUsage` is now called on every reconcile that applies a ScanPolicy (was dead code).
* feat(operator): `recordScanCacheMetrics` is now called after each scan with logical cache size (was dead code — scanner never emitted the required fields).
* feat(dashboard): Grafana dashboard updated to 56 panels across 9 rows — add Performance & Resources and Security & Freshness rows with cAdvisor CPU/RAM, Node.js process metrics, signature age, OOMKills, cache invalidations, and node coverage ratio.
* feat(dashboard): dashboard is now multi-cluster ready — `cluster` variable with cascading `cluster → namespace → node` chain, `cluster=~"$cluster"` filter on all 62 PromQL expressions.
* feat(dashboard): all stat panels have colour thresholds (green/yellow/red), timeseries panels use smooth lines with fill opacity, overrides apply consistent per-series colours.

## 🐛 Bug Fixes

* fix(alerts): `ClamAVScanFailed` — changed `increase([5m]) for: 5m` to `increase([10m]) for: 0m` to prevent the counter window expiring before the `for` clause fires.
* fix(alerts): `ClamAVNoRecentScans` — removed the `> 0` guard that created a blind spot: nodes whose scans were attempted but never completed (e.g. unschedulable scanner pods, admission OOM) were never alerted. The operator now seeds `clamav_nodescan_last_completion_timestamp` at 0 when a scan attempt fails (without clobbering real completion timestamps), so a series only exists for nodes with at least one scan attempt.
* fix(alerts): implemented the missing `ClamAVNodeNeverScanned` alert referenced by the old `> 0` guard comment — alerts on nodes present in the cluster (kube_node_info) with no completion-timestamp series.
* fix(observability): zero-seed lazy metric series so dashboards and alerts can distinguish "0" from "series absent" — `clamav_files_scanned_total` / `clamav_files_infected_total` are now created on every completed scan (even with 0 files), `clamav_job_oom_kills_total` on every terminal phase, and `clamav_notifications_failed_total` on every notification attempt.
* fix(alerts): `ClamAVWebhookCertExpiringSoon` — wrapped with `unless absent(...)` to silence the alert when cert-manager is not installed and the metric does not exist.
* fix(dashboard): removed hardcoded `strategy="smart"` target from the strategy panel (scanner only emits `full` or `incremental`).
* fix(dashboard): datasource template variable — added `"query": "prometheus"` so Grafana correctly lists Prometheus datasources only.

## ⚠️ Known Limitations

_None_

## 🔧 Other Changes

* docs: add `MAX_SCAN_REPORTS` and incremental env vars to ENVIRONMENT.md
* docs: document report retention, cache pruning, and `maxFileAgeHours` pitfall in scanning-modes.md
* docs: correct `activeDeadlineSeconds` documentation in runbook — field is now configurable via `--job-active-deadline-seconds` / `scanner.jobActiveDeadlineSeconds`
* docs(monitoring): rewrite metrics reference — 33 metrics across 7 categories, 14 alerts across 3 categories, Grafana multi-cluster setup guide.
* docs(runbook): add alerts table with all 14 rules, add scenarios #12 (results dir too large) and #13 (low scan throughput), update OOMKill scenario with new metric.
* docs(crds): add `scannerMemoryRSSBytes`, `scannerCPUUserSeconds`, `duration`, `exitCode` to NodeScan status fields; document `clamav.io/force-full-scan` annotation.


## [v0.5.8] - 2026-05-06

## 🚀 Features

_No new features_

## 🐛 Bug Fixes

* Merge pull request #51 from SolucTeam/fix/nodescan-ttl-recreation-standalone-warning (b6896a6)
* fix: prevent job recreation for terminal NodeScans and gate ClamAV connectivity check on remote mode (0e8f32d)

## 🔧 Other Changes

* chore: update CHANGELOG for v0.5.7 (c3a0536)


## [v0.5.7] - 2026-04-30

## 🚀 Features

_No new features_

## 🐛 Bug Fixes

* Merge pull request #46 from SolucTeam/fix/standalone-oom-ha-hooks (86272a4)
* fix: standalone OOM, HA operator, chicken-and-egg CRD hooks (c5112aa)
* fix: standalone OOM, HA operator, chicken-and-egg CRD hooks (35f3d77)

## 🔧 Other Changes

* chore: update CHANGELOG for v0.5.6 (d900426)


## [v0.5.6] - 2026-04-29

## 🚀 Features

_No new features_

## 🐛 Bug Fixes

* Merge pull request #45 from SolucTeam/fix/crd-spec-to-scanner-wiring (6f49e2b)
* fix(operator): wire CRD spec fields to scanner Job and use Status Patch (1ef54c4)

## 🔧 Other Changes

* chore: update CHANGELOG for v0.5.5 (dfa7559)


## [v0.5.5] - 2026-04-28

## 🚀 Features

_No new features_

## 🐛 Bug Fixes

* Merge pull request #44 from SolucTeam/fix/controller-stability (ee41f43)
* fix: stabilize controllers and reduce CPU pressure (98d7fb6)

## 🔧 Other Changes

* chore: update CHANGELOG for v0.5.4 (edc7f44)


## [v0.5.4] - 2026-04-27

## 🚀 Features

_No new features_

## 🐛 Bug Fixes

* Merge pull request #43 from SolucTeam/fix/job-name-rfc1123-fqdn (7bd3f4b)
* fix(controller): trim trailing separators from job names, add observedGeneration to CRD schemas (6e29334)

## 🔧 Other Changes

* chore: update CHANGELOG for v0.5.3 (38bc5e0)


## [v0.5.3] - 2026-04-27

## 🚀 Features

_No new features_

## 🐛 Bug Fixes

* Merge pull request #42 from SolucTeam/fix/scanschedule-never (d5f1085)
* fix(release): skip self-triggered tag re-run and fix changelog range (634fe82)

## 🔧 Other Changes

* chore: update CHANGELOG for v0.5.2 (abb7236)


## [v0.5.2] - 2026-04-27

## 🚀 Features

_No new features_

## 🐛 Bug Fixes

* Merge pull request #41 from SolucTeam/fix/scanschedule-never-fires (b7303ec)
* fix(controller): seed cron loop from CreationTimestamp, remove GenerationChangedPredicate (f32e384)

## 🔧 Other Changes

* chore: update CHANGELOG for v0.5.1 (f0e5d19)


## [v0.5.1] - 2026-04-27

## 🚀 Features

_No new features_

## 🐛 Bug Fixes

* Merge pull request #40 from SolucTeam/fix/workflow-log (0416c5e)
* fix(release): fix changelog truncation, awk duplication, and rebuild CHANGELOG.md (7fd2824)

## 🔧 Other Changes

* chore: update CHANGELOG for v0.5.0 (e32e60f)


## [v0.5.0] - 2026-04-27

## 🚀 Features

* Merge pull request #39 from SolucTeam/feat/v1beta1-conversion-webhook (59952f1)
* feat(crds): activate v1beta1 storage version and fix CRD schemas (98e6bfd)

## 🐛 Bug Fixes


## 🔧 Other Changes

## [v0.4.3] - 2026-04-27

## 🚀 Features

## 🐛 Bug Fixes

* Merge pull request #35 from SolucTeam/feat/fix-label (55194e3)
* fix: label truncation for long node names + RBAC watch pods (99198c1)

## 🔧 Other Changes


## [v0.4.2] - 2026-04-22

## 🚀 Features

## 🐛 Bug Fixes

* Merge pull request #34 from SolucTeam/fix/config-ci (9e80f2a)
* fix: fix freshclam --datadir libfreshclam init failure in airgap job v2 (25076fe)

## 🔧 Other Changes


## [v0.4.1] - 2026-04-21

## 🚀 Features

## 🐛 Bug Fixes

* Merge pull request #32 from SolucTeam/fix/config-error (081e1ee)
* fix: networkpolicy freshclam egress policyTypes always rendered (5de0b50)

## 🔧 Other Changes


## [v0.4.0] - 2026-04-19

## 🚀 Features

* Merge pull request #29 from SolucTeam/feat/clamav-update (f5a53a3)
* feat: rendre l'image du crd-patcher configurable (repository, tag, imagePullSecrets) (fcd7338)

## 🐛 Bug Fixes

## 🔧 Other Changes


## [v0.3.1] - 2026-04-17

## 🚀 Features

## 🐛 Bug Fixes

* Merge pull request #28 from SolucTeam/fix/clamav (ceaa70a)
* fix: webhook scope Namespaced, WebhookConfig.Enabled, StartTime nil dereference (0abef35)

## 🔧 Other Changes


## [v0.3.0] - 2026-04-17

## 🚀 Features

* Merge pull request #27 from SolucTeam/feat/webhook-tls-and-operator-fixes (90faea9)
* feat: add cert-manager webhook TLS, fix race conditions and operator bugs (c5a5b92)

## 🐛 Bug Fixes

## 🔧 Other Changes


## [v0.2.1] - 2026-02-28

## 🚀 Features

## 🐛 Bug Fixes

* fix: replace float64 CacheHitRate with int32 for CRD compatibility (0fea2f6)
* fix: gofmt formatting on controller files (16b75bd)
* fix(helm): move CRDs to chart-root crds/ per Helm 3 conventions (61cf394)
* fix(lint+ci): fix gofmt, misspell, and helm lint path (9f025d9)
* fix(lint): resolve all golangci-lint errors (e897ad5)
* fix(helm): move test hook into templates/tests/ for Helm convention (6711437)
* fix: replace float64 CacheHitRate with int32 for CRD compatibility (2b15b07)

## 🔧 Other Changes
## [v0.2.0] - 2026-04-15

## 🚀 Features

## 🐛 Bug Fixes

## 🔧 Other Changes


## [v0.1.2] - 2026-03-01

## 🚀 Features

## 🐛 Bug Fixes

* fix: add id-token: write permission to release.yml for workflow_call (a6dae1a)
* fix: workflow error and bug (276360c)
* fix: workflow error and bug (6d9f4bb)
* fix: workflow error and bug (8af681b)
* fix: workflow error and bug (5a34742)
* fix: workflow error bug fetch branch main (4176689)
* fix: workflow error bug fetch main (11ef638)
* fix: workflow docker build bug (e3aec32)
* fix: workflow docker build bug (28ffebd)

## 🔧 Other Changes


## [v0.1.1] - 2026-03-01

## 🚀 Features

## 🐛 Bug Fixes

## 🔧 Other Changes


## [v0.1.0] - 2026-03-01

## 🚀 Features

* feat: initial reorganize and harden operator for prod (cd0a400)
* feat: initial reorganize and harden operator for prod (d3271a5)

## 🐛 Bug Fixes

## 🔧 Other Changes


