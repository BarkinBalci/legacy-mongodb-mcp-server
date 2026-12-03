# AGENTS.md

legacy-mongodb-mcp-server is a read-only MCP server for MongoDB 3.2 to 4.4, written in Go. Its tools behave like the read tools of [mongodb-mcp-server](https://github.com/mongodb-js/mongodb-mcp-server), which can't reach these versions.

## Commands

Tasks are in `Taskfile.yml`. Run them with `task`, or with `go tool -modfile=tools/go.mod task` if Task isn't installed.

- `task check` is what CI runs: `check-tidy`, `lint`, `test`, `test-integration` and `build`. Run it before you push.
- `task test-integration` runs the integration tests against MongoDB 3.2, 3.4, 3.6, 4.0, 4.2 and 4.4 in Docker.
- `go test -tags integration -run 'TestTools/^3.2$/^Find$' ./test/` runs one case on one version.

## Where to look

- [docs/design.md](docs/design.md): the design decisions, and every deviation from upstream. Update it when a decision changes.
- [docs/architecture.md](docs/architecture.md): how the code is organised, how it maps to upstream, and the conventions it follows.
- [docs/tools.md](docs/tools.md): every tool's arguments and output.
- [CONTRIBUTING.md](CONTRIBUTING.md): local development, tests and commit messages.

## Rules

- **Zero writes.** Never call a driver method that writes, opens a session or runs server-side code. Commands run only through `tools.MongoDB.Command` and `Cursor`, which apply the command allowlist and `maxTimeMS`. The `forbidigo` lint rule in `.golangci.yml` enforces this; never add an exclusion to get around it.
- **Upstream is the spec.** A tool's name, arguments, defaults and text output follow mongodb-mcp-server's file for that tool ([mapping](docs/architecture.md#mapping-to-upstream)). A deviation needs a reason that is specific to MongoDB 3.2 to 4.4 or to read-only use, and goes in [design.md](docs/design.md#deviations-from-upstream).
- **One file per tool,** in `internal/tools/read` or `internal/tools/metadata` by its operation type, listed in `server.AllTools`.
- **Every tool is covered** by `test/tools_test.go`, which runs on every MongoDB version. A behaviour that differs between versions gets a case that shows it.
- Never log or return the connection string, and never log filter values or documents.
- Driver: `go.mongodb.org/mongo-driver` v1.10.x only. v1.11 dropped MongoDB 3.2 and 3.4; never upgrade past it or add the v2 driver.
- Comments and docs say what something is and how to use it. No asides that justify a choice (those go in the commit message or design.md), and no lists that go stale.
- Commit subjects use [Conventional Commits](CONTRIBUTING.md#commit-messages).
- Tests are table-driven where cases share a shape, and use testify's `require` and `assert`.
