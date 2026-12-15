# Threat model

This plugin collects Turbot Pipes audit logs into Tailpipe. This file names what it protects, where the trust boundaries are, which control holds each one, and who can reach it from outside. A change that moves an asset to a new place, or widens a boundary, updates this file in the same PR. `threat_model_test.go` fails when a workflow, a secret or a connection field is not recorded here, or when a workflow no longer matches what is written below.

## Assets

| Asset | Where it lives | Why it matters |
|---|---|---|
| Pipes API token (`token`) | The user's tailpipe connection config (HCL, on the user's machine). Held in memory in `config.PipesConnection` while a collection runs. | Acts as the user against the Pipes API: reads the org's audit log. |
| Org handle (`org_handle`) | The same connection config. | Selects whose audit log is read. Low secrecy. |
| Collected audit log rows | Tailpipe's local store on the user's machine. | Hold actor handles, display names, avatar URLs and actor IP addresses (personal data), and the free-form `data` of each action. |
| Collection state | Tailpipe's local state files. | A wrong state skips or repeats rows; it holds ids and times only. |
| Release secrets (`RELEASE_APP_PRIVATE_KEY`, `SHIPYARD_SLACK_BOT_TOKEN`, `SHIPYARD_ORG_TOKEN`, `WEB_BUILDS_APP_PRIVATE_KEY`, `ANTHROPIC_API_KEY`) | GitHub Actions secrets of this repo or its org. | The release App key can write to the repo and cut tags; a tag publishes the plugin to the registry that users install from. |
| The published plugin binary | The OCI registry (GHCR), built from a release tag. | Runs on a user's machine with the user's rights and sees the token. |

## Boundaries and their controls

### 1. tailpipe CLI to plugin (local plugin RPC)

The CLI starts the plugin as a local process and sends it the connection, including the token, over the plugin RPC. The plugin listens on the local machine only, through the Tailpipe plugin SDK.

- Control: the plugin takes the connection as typed fields. `PipesConnection` has `token` and `org_handle` and nothing else, and `Validate` rejects an empty one of either. There is no host, URL or proxy field, so a connection cannot point the plugin at another server.
- Reach from outside: a local user or process that can run the CLI or read its config file and plugin socket. No network listener.

### 2. Plugin to the Pipes API (HTTPS)

`sources/audit_log_api` builds a `pipes-sdk-go` client and lists the org's audit logs.

- Control: the host is the SDK's fixed default (`https://pipes.turbot.com/api/v0`); the plugin never sets one. The token goes only in the `Authorization: Bearer` header, as a default header of the client. It is not put in a URL, a row, an error or a log line: the source's log line prints the page cursor (`next_token`), which is not the API token; the errors it returns format the SDK's error, which carries the HTTP status and response body and not the request headers; `TpSourceLocation` is the host and the org handle. The plugin never turns on the SDK's `Debug` setting, which would dump requests, header included. The org handle is path-escaped by the SDK when it builds the path (`url.PathEscape`).
- Reach from outside: the network path to `pipes.turbot.com`, protected by TLS and Go's certificate checks. Nothing in the plugin turns verification off.
- Keep: a new log line, error or column must not carry the token or the `Authorization` header.

### 3. Pipes API responses to typed columns

An API response is data from a service the user trusts but does not control (an actor's display name and an action's `data` can hold text a user of the org typed).

- Control: `tables/audit_log` maps each `pipes.AuditRecord` into typed fields, and a value of the wrong type is a row error, not a crash. Values are stored as column values, never run or used as a path, a query or a command. A query over them is the user's own SQL on the local store.
- Reach from outside: anyone who can cause an audit event in the org (a member, an API caller) chooses some of the text.
- Keep: a value from a response is never put into a shell command, a file path or SQL text.

### 4. Pull requests and the base branch (`shipyard-pr.yml`)

The workflow runs on `pull_request_target`, so it has a token with write rights to PRs and issues, and it runs for PRs from forks.

- Control: it has no `secrets:` and no checkout step of its own; it calls the shared `turbot/shipyard-workflows` workflow, which reads the PR as data and checks out the base commit only, never the PR's head. Top-level `permissions: {}`, with only the job's listed rights.
- Reach from outside: anyone who can open a PR or comment. A comment starts it only when it begins with `/` and is on a PR.
- Keep: no step of this repo's own is added to it that checks out or runs code from the PR head.

### 5. The release (`shipyard-release.yml`)

- Control: the four release secrets go only to the shared `turbot/shipyard-workflows` router workflow (pinned to a major tag, `@v0`), as named `secrets:` and never `inherit`. A `pull_request` run gets none from a fork. On push and dispatch the workflow starts only when the actor is a person or one of three named bots: two are Fleet's release Apps and the third is `github-actions[bot]` (id 41898282). Top-level `permissions: {}`.
- Reach from outside: a person with write access to the repo (push, tag, dispatch). A fork cannot reach the secrets. Because `github-actions[bot]` is allowed, any workflow run in this repo whose `GITHUB_TOKEN` has `actions: write` can dispatch it; today that is `shipyard-pr.yml` (through the shared PR workflow, which runs for fork PRs as data), so the shared workflow's code is part of this boundary. Keep: no other workflow of this repo gets `actions: write`.

### 6. Publishing the plugin (`registry-publish.yml`)

- Control: it starts on a pushed tag `v*`, which the hub's release App makes; that needs write access to the repo. It passes no secret: the shared workflow uses the job's own `GITHUB_TOKEN` with `packages: write` to push to GHCR. The shared `turbot/steampipe-workflows` workflow is pinned to a commit, not a branch, so the publish runs reviewed code. The plugin builds with cgo off (static, pure Go), with the Go version `go.mod` pins (`release_build_test.go`).
- Reach from outside: whoever can push a `v*` tag. Branch protection and the release flow decide who that is.
- Keep: the pin stays a commit; no secret is added to this workflow.

### 7. Test and candidate workflows (`test-pr.yml`, `test-candidate.yml`)

- Control: both have `contents: read`, no secrets, and use actions pinned by commit. `test-pr` runs on `pull_request`, so a fork's PR runs without secrets and with a read-only token; checkout uses `persist-credentials: false`. `test-candidate` is started by the release router on the default branch's copy, with the branch and commit as inputs, and publishes nothing.
- Reach from outside: anyone who opens a PR can run the tests with their own code; that code has no secret to take.

### 8. Housekeeping workflows (`add-issue-to-project.yml`, `sync-labels.yml`, `stale.yml`)

- Control: each calls a shared workflow in `turbot/steampipe-workflows` at `@main` and runs on a schedule, an issue opening or dispatch, never on a PR's code. `add-issue-to-project.yml` passes `secrets: inherit` so the shared workflow can reach the org's project; the shared workflow's code is the control, and it is in the org's own repo.
- Reach from outside: anyone who can open an issue starts `add-issue-to-project.yml`; the issue's text is not used as code by this repo.
- Known gap: these call `@main`, not a commit, unlike the publish. A change on that branch runs here at once.

### 9. The SQL query review (`query-review.yml`)

- Control: it starts only when the label `review` is put on a PR, which needs triage rights on the repo. It runs on `pull_request`, so on a fork's PR it has no secrets. It holds `ANTHROPIC_API_KEY` and a `pull-requests: write` token. It runs a script (`scripts/claude_sql.py`) that this repo does not contain, so the step that would use the key stops first; a same-repo PR that adds that script would run it with the key, which is why the label needs triage rights.
- Reach from outside: a person with triage or write rights. Names of changed `docs/tables/*/queries.md` files reach the job's shell commands, so the person who can label and push a branch here is trusted with the key.
- Known gap: the job's file names and step outputs are used inside `run:` scripts, and one is put into JavaScript in the `github-script` step, through `${{ }}`. Before the script is added, pass them through `env:` instead of the shell or script text.

### 10. Agent settings and gates (`.claude/`)

- Control: `.claude/settings.json` has hooks that run before an agent's shell command and file edit (Fleet's guard scripts) and refuse a removal of a human hold label and a write or command outside the agent's checkout. They act only under Fleet: each does nothing when its script is missing from `CLAUDE_CONFIG_DIR`, and the checkout guards do nothing when `FLEET_CHECKOUT` is unset, so they are a guard on Fleet's runs, not on a person's own session. `.claude/fleet/gates.yml` lists `never_run` commands that a run refuses: publishing and tagging (`gh workflow run`, `gh release`, `git tag`, tag pushes, `goreleaser`), commands that install into the machine's own Tailpipe (`make`, `tailpipe plugin ...`), `tailpipe collect*` (it calls the live Pipes API with the machine's own token), and `go clean*` (shared caches). `.claude/**` and `.github/**` are person paths: a person merges changes to them.
- Reach from outside: anyone who can merge to this repo. A change to the hooks or the list is reviewed by a person before it takes effect.

## Who can reach what

| From outside | Can reach | Held back by |
|---|---|---|
| Anyone on the internet | The public repo, issues and PRs | GitHub permissions; no secret on a fork's PR run |
| A fork's PR author | `test-pr`, `shipyard-pr` (as data) | Read-only token, no secrets, base commit checkout only |
| A user of the Pipes org | Text in audit rows | Typed mapping; values never run |
| A person with triage or write rights | Labels, branches, tags, workflow dispatch | Branch rules, person-merge paths, the release flow |
| A local user of the machine | The connection config and the plugin process | The machine's own file permissions |
| The network between the machine and Pipes | The API traffic | TLS to the SDK's fixed host |

## Out of scope

The Pipes service itself, the Tailpipe CLI and plugin SDK (their own threat models apply), GitHub and the shared `turbot/*-workflows` repos beyond how this repo calls them, and the security of the user's own machine.
