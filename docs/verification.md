# Verification

This document describes the checks configured in `.github/workflows/verify.yml`
and what their results do—and do not—establish. A workflow definition is not a
test result. When citing verification for a change, use the logs for the same
commit, and record the tool versions and capabilities actually exercised.

## Automated gates

`Verify` runs only as part of a release. It has a single trigger,
`workflow_call`: `.github/workflows/release.yml` calls it when a `v*` tag is
pushed. Pull requests and pushes to `main` do **not** start it; test those
changes locally (see [Local checks and their limits](#local-checks-and-their-limits)).

For a pushed tag, the release creates its draft and starts its signed/update
builds only after every job in the called workflow has passed. The exception is
a release started by hand from `main` with `manually_verified` checked: it skips
`Verify`, so it has no verification logs of its own.

Every job uses `actions/setup-go` with `go-version-file: go.mod`:

| Job | What it runs |
| --- | --- |
| Format and vet | `gofmt -l cmd internal` and `go tool mygo vet .` |
| Test (packages outside the race run) | `CGO_ENABLED=0 go test` on every package except `internal/repository` and `internal/app`, then ten repeats of selected asynchronous UI tests in `internal/app` |
| Background effects | `scripts/test-without-race.sh`: the `internal/app` tests that are too heavy for the race detector and skip themselves there |
| Race | `go test -race` on `internal/repository` in two shards and `internal/app` in four, through `scripts/test-shard.sh` |
| Jujutsu integration | The `TestJJ` tests and `TestGitCommandAllowedInJJ` in both packages, with jj 0.48.0 and `LAZYGITGO_TEST_REQUIRE_JJ=1` |
| Build and smoke | The [native builds](#native-build-and-smoke-matrix) below |

`internal/repository` and `internal/app` are not run a second time in full
without the race detector. Sharding deals each test to exactly one job. Each
race job is limited to 40 minutes, with a 30-minute limit for `go test`.

The test and race jobs set `LAZYGITGO_TEST_REQUIRE_OPENSSH=1`, install
`build-essential`, `openssh-client`, and `openssh-server`, and check that they
are not root. Their repository fixtures use the runner-local
`lazygitGo CI <ci@lazygitgo.invalid>` Git identity. The Go, MyGo and Git versions
are printed by the Format and vet job, and the jj version by the Jujutsu job.

### MyGo

`go.mod` replaces `github.com/egoist/mygo` with the fork
`github.com/FleetingEcho/mygo`, pinned to a commit by its pseudo-version. It is
downloaded as a normal module; there is no vendored copy. `Verify` tests MyGo
through lazygitGo's own suite and builds. It does not run the test suite of MyGo
itself.

## Native build and smoke matrix

Each build runs on its native hosted OS. The artifacts deliberately omit
installers, DMGs, notarization, and update uploads, so these builds need no
NSIS installation, Apple credentials, signing identity, or updater private
key. macOS is ad-hoc signed so its bundled executable can be launched.

| Job | Runner and build target | Smoke check | What a passing run establishes | What it does not establish |
| --- | --- | --- | --- | --- |
| Linux | `ubuntu-latest`, `linux/amd64` | Check the packaged executable and Debian package identity | MyGo can compile/package the Linux target on that runner | GUI behavior, package installation, other Linux distributions/architectures, or external network access |
| macOS | `macos-latest`, `darwin/arm64` and `darwin/amd64` | Check the packaged executable and the bundle identifier | Both macOS architectures compile, and the bundle uses the existing app identifier | Execution of the amd64 build, a DMG, notarization, a Developer ID signature, GUI behavior, or every supported macOS version |
| Windows | `windows-latest`, `windows/amd64` | Check the packaged executable and its product name | MyGo can compile/package the Windows target on that runner | The NSIS installer, Windows on ARM, GUI behavior, or every supported Windows version |

Build jobs wait for the Format and vet, Test, Race and Jujutsu jobs. The three
operating systems run independently with fail-fast disabled.

## Version and capability evidence

Go and MyGo are selected from module metadata, rather than from unrelated tools
preinstalled on a runner. Git is supplied by each hosted image and is **not
pinned** by this workflow.

| Tool or capability | Configured source | Supported verification claim |
| --- | --- | --- |
| Go | The `go` directive in `go.mod` (currently `1.27.5`) | Checks using `actions/setup-go` ran with the version recorded in their logs |
| MyGo | The `tool` and `replace` directives in `go.mod` (currently the fork at `v1.0.0-beta.11.0.20261227230046-48d9fb0eaa1e`) | The `go tool mygo` command selected by that checkout ran successfully for the completed job |
| Git in the Ubuntu jobs | The hosted image's installed Git; `git --version` is printed by the Format and vet job only | Tests exercised the Git of their own runner image. That is the logged version when the jobs ran on the same image, not an implied minimum or broad version range |
| OpenSSH in the Ubuntu test and race jobs | Ubuntu packages installed by each job; the installation log names them, and `ssh -V` is not printed | Loopback tests exercised the client/server packages installed on that image |
| jj | jj 0.48.0, downloaded and checked against a pinned SHA-256 | The Jujutsu integration tests ran with that version |
| Hosted operating systems | Moving `ubuntu-latest`, `macos-latest`, and `windows-latest` labels | Results apply to the concrete runner image recorded by GitHub, not to every OS release |
| Git 2.32 | No Git 2.32 job or container is configured | **Not verified. Do not claim Git 2.32 compatibility from this workflow.** |
| Other Git versions, distributions, CPU architectures, installers, remote services, or desktop environments | Not pinned or exercised unless added explicitly and shown in logs | **Unverified until a matching run is recorded.** Real-host compatibility claims need additional evidence |

In particular, compiling the amd64 macOS binary is not the same as running
it, and a successful Linux test does not prove macOS or Windows tests
passed. The normal tests and race tests run on Ubuntu only; the other two
platforms have the build/headless-smoke scope shown above.

## Feature-specific evidence and limits

The operation, recovery, and assisted-review behaviors described in the
[workflow guide](guide.md#operation-recovery-history-and-assisted-review) have
focused checks in the current test tree. The table identifies evidence to run
and inspect; it is not a claim that a particular commit passed on a particular
host without the corresponding log.

| Area | Current source-level and headless checks | Scope that must not be inferred |
| --- | --- | --- |
| Whole-workspace operation Undo | [`operation-recovery.md`](operation-recovery.md) documents the protected commands and limits; `workspace_journal_test.go`, `workspace_metadata_test.go`, `workspace_mutation_test.go`, `workspace_actions_undo_test.go`, `workspace_checkout_undo_test.go`, `workspace_file_undo_test.go`, and `operation_transition_test.go` in `internal/repository` exercise real before/after snapshots, index stages, raw/filter hidden content, local refs/configuration, restart/GC, first commits, merge/stash/checkout transitions, and failed-state CAS. `internal/repository/workspace_undo_interruption_test.go` verifies preserved before/after points after an injected restore failure; `internal/app/operation_undo_workflow_test.go` drives a real commit form, confirmation, Safety Journal, source-level `c` provenance, and actual file/index/mode/link assertions | Universal undo for arbitrary custom commands, Editor filesystem mutations, tag/worktree/submodule administration, or remote server effects. Remote effects require an explicit compensation and fresh remote verification; recovery of a local commit does not undo a remote update. These tests do not replace the full repository/application gates or the platform build matrix |
| Real operation context and Continue/Skip/Abort | `internal/repository/operation_test.go` exercises Git operation metadata, actions, progress, and CAS refusal; `internal/app/operation_test.go` and the operation UI tests check operation-dependent controls | Every Git version, every unusual sequencer state, or every remote SSH transition; unsupported transitions are expected to fail closed |
| Guided conflict mode | [`action_controls_test.go`](../internal/app/action_controls_test.go) checks the third `guided` style value and control layouts; [`guided_conflict_test.go`](../internal/app/guided_conflict_test.go) checks live stage help, localization, and narrow/wide reflow; [`operation_view_test.go`](../internal/app/operation_view_test.go) checks real step/current/next/available positions and that a selected path with no recovery record gets neither Restore nor Retry | Persisted completion attestations (the checklist deliberately derives positions), automatic resolution/Continue, or manual visual approval on every native OS and display size |
| Changes hunks and patch CAS | `internal/app/hunk_actions_test.go`, `hunk_actions_real_test.go`, and the repository patch request/import tests cover canonical hunk patches, explicit targets, stale previews, and real temporary repositories | Binary/mode-only hunk support, combined-conflict hunk staging, or arbitrary third-party patch compatibility |
| Single-file durable recovery and conflict Result publication | [`file_recovery_test.go`](../internal/repository/file_recovery_test.go), [`file_recovery_workflow_test.go`](../internal/repository/file_recovery_workflow_test.go), [`conflict_result_test.go`](../internal/repository/conflict_result_test.go), and [`file_recovery_integration_test.go`](../internal/app/file_recovery_integration_test.go) cover exact text/binary file/index states, before/after CAS, interrupted progress, explicit retries, and Result-only writes | Repository-wide transactions, recovery of symlinks/gitlinks/non-regular paths, or immunity to uncoordinated external Git processes |
| V2 structure, corruption, concurrent sessions, and degraded discovery | [`file_recovery_hardening_test.go`](../internal/repository/file_recovery_hardening_test.go) covers the fixed V2 golden, unknown/malformed fields, binary and trailing-garbage rejection, payload digest/truncation corruption before CAS with newer work preserved, three-session update/restore CAS, and degraded metadata logging without stale actions. [`file_recovery_fuzz_test.go`](../internal/repository/file_recovery_fuzz_test.go) adds structured manifest/status/digest fuzzing, whole-input binary/malformed/truncated fuzzing, and canonical path-containment fuzzing | An open-ended fuzz campaign or proof against every malformed input and damaged-store recovery strategy; normal `go test` runs seed corpora unless fuzzing is explicitly enabled. Unknown future V2 fields are rejected, not guessed |
| Numstat streaming and refresh publication | [`commit_stats_test.go`](../internal/repository/commit_stats_test.go) checks commit boundaries, renames, binary dashes, cache behavior, and canceled cache waiters; [`performance_regression_test.go`](../internal/app/performance_regression_test.go) checks obsolete-read cancellation, A-B-A publication refusal, no stale repaint, and exact same-patch quiet state/byte reuse | A blanket `CoreSnapshot` speedup, removal of the quiet Git read, or an end-to-end UI percentage. The fixed host/workload and both positive and negative results are in [performance evidence](performance.md#large-repository-performance-evidence) |
| Visual Rebase TODO and Custom Patch history | `internal/repository/rebase_plan_test.go`, `rebase_plan_safety_test.go`, `history_patch_test.go`, and related app tests cover full-todo identity, marked-base plans, operation CAS, replay/resume, and invalid-source refusal | New-before a root commit, multi-source history replay, or merge source/destination editing; those are intentional current limitations. Signed replays are tested with an SSH key, not with GPG or a passphrase window |
| Stack Sync plan/apply and publication | `internal/repository/stack_sync_test.go` uses local/bare repositories for expected-old-OID updates, frozen-plan invalidation, real `rebase.updateRefs` TODO ownership, preview-approved publication only, preview-OID lease rejection, and independent push outcomes | Remote stack atomicity, automatic rollback after later failures, or successful publication to external hosting providers |
| Grouped conflict and operation header layouts | `internal/app/responsive_clipping_test.go` and action-control tests exercise wide/compact groups, menus, disabled reasons, and parent geometry in MyGo's headless tester across specified sizes and themes | Manual visual approval on every native OS, font, display scale, or window size |

The recovery fuzz targets are part of the ordinary test inventory, so a normal
`go test` run exercises their checked-in seeds and corpus. That is different
from a sustained fuzzing result. To deliberately fuzz one target on a local
host, run one target at a time and retain its command, duration, tool versions,
and output, for example:

```sh
go test ./internal/repository -run '^$' -fuzz '^FuzzReadFileRecoveryRecord$' -fuzztime 30s
```

The other targets are `FuzzValidateFileRecoveryRecord` and
`FuzzFileRecoveryPath`. A seed-corpus pass, or a 30-second local campaign, must
not be presented as exhaustive validation on every platform or Git version.

Run the complete required suite rather than selecting only these examples when
validating a release candidate. A focused documentation/source check can use:

```sh
CGO_ENABLED=0 go test ./internal/repository ./internal/app
go test -race ./internal/repository ./internal/app
```

These focused checks do not expand the platform/version evidence above. In
particular, **Git 2.32 remains unverified**, the configured CI Git is the logged
hosted-image version, and no broad statement such as "all Git versions are
supported" follows from them. OpenSSH required mode exercises the logged
loopback client/server setup; it is not a test of every SSH server,
authentication method, hosting service, or remote desktop layout. Controlled
helper fixtures do not contact or certify a real model/service provider.
Headless geometry checks do not replace manual native-GUI review where that
distinction matters.

## Requiring local OpenSSH tests

`internal/sshintegration.Start` starts an isolated sshd on an ephemeral
loopback port. Historically, environmental limitations skipped its callers.
Those skips remain convenient for an ordinary developer run, but are not
acceptable when OpenSSH coverage is a CI requirement.

Set the following variable to turn every environment-driven skip in this
helper into an explicit test failure:

```sh
LAZYGITGO_TEST_REQUIRE_OPENSSH=1
```

For example, on a supported POSIX host with OpenSSH installed:

```sh
LAZYGITGO_TEST_REQUIRE_OPENSSH=1 CGO_ENABLED=0 go test ./internal/sshintegration ./internal/sshworkspace ./internal/repository ./internal/app
```

Use an unprivileged account. The helper needs `/usr/sbin/sshd`, `ssh-keygen`, a
usable current username, loopback TCP, a secure test-state location, and the
host's sshd privilege-separation facilities. The variable does not install
software, grant privileges, relax `StrictModes`, or bypass account policy.
Unsupported non-POSIX platforms also fail rather than skip when the variable
is `1`.

Authentication, generated-key, configuration, protocol, command-output, and
other product failures are fatal in either mode. Required mode only prevents
an unavailable **environment capability** from becoming a green skipped test.

## Local checks and their limits

Before submitting a change, run the commands that are feasible for the change
and the local host:

```sh
gofmt -l cmd internal
go tool mygo vet .
CGO_ENABLED=0 go test ./...
go test -race ./internal/repository ./internal/app
go run ./scripts/containerhelper
go tool mygo build -platform linux/amd64 -skip-dmg -skip-installer -skip-notarize
test -s build/linux-amd64/lazygitgo
```

On macOS or Windows, select the corresponding native target and executable
instead. A local shell can check source behavior and parse workflow YAML, but
it does not execute GitHub Actions triggers, reusable-workflow semantics,
branch protection, hosted runner images, apt setup, secrets, or release
permissions. A YAML parse also does not validate every GitHub expression or
prove that third-party actions and downloads are available. The authoritative
result for those behaviors must come from GitHub Actions on the same commit.

Likewise, a headless CLI check cannot validate GUI rendering or terminal
output. External ICMP reachability, public network behavior, terminal/native
visual output, and platform-specific window behavior need their own suitable
hosted or manual checks; do not infer them from this workflow or from a local
Linux run.

OpenSSH's `StrictModes` checks the generated state's parent directories. A
checkout beneath an unsuitable temporary-directory hierarchy can therefore
fail authentication even when sshd starts. Treat a message such as `bad
ownership or modes` as a real local environment failure to diagnose, not as a
passing skip or as proof that a hosted Ubuntu runner has the same layout.

## Extending the real-operation matrix

A future matrix for real Git operations should be added to `verify.yml` (or to
a focused reusable workflow called from it), with explicit, reproducible
version provisioning. For each new required dimension:

1. Pin or otherwise identify the OS and Git/SSH implementation actually used;
   print their versions in the log.
2. Keep unit tests and the required OpenSSH loopback tests separate from tests
   needing credentials, external networks, ICMP, or a display server.
3. Use a narrow real-repository fixture helper where it reduces duplication,
   without coupling unrelated packages or changing production behavior merely
   to serve the matrix.
4. Fail clearly when a required provisioner or capability is missing instead of
   allowing the required job to pass entirely through skips.
5. Record the resulting capability and limits in this document. Do not infer
   support for adjacent Git versions or platforms from one passing row.

Because `release.yml` calls the same `Verify` workflow, new required jobs in
that workflow automatically gate releases as well. The release workflow still
has its own tag/version check, native cache preparation, NSIS setup, updater
signing secret, artifact upload, and draft publication checks; verification
does not replace those release-specific assertions.
