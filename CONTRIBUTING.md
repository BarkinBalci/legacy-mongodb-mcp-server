# Contributing

Development tasks are in `Taskfile.yml`, and `task` lists them. Install [Task](https://taskfile.dev/installation/) or run it as `go tool -modfile=tools/go.mod task`. Before you push, run `task check`. It runs the same checks as CI.

## Reporting issues

Report bugs and request features in [issues](https://github.com/BarkinBalci/legacy-mongodb-mcp-server/issues). Report security issues as [SECURITY.md](SECURITY.md) describes, not in an issue.

## Documentation

| Document | Covers |
|---|---|
| [tools.md](docs/tools.md) | Every tool's arguments and output |
| [configuration.md](docs/configuration.md) | Environment variables and defaults |
| [deployment.md](docs/deployment.md) | Docker, Kubernetes and MCP clients |
| [design.md](docs/design.md) | Design decisions and deviations from upstream |
| [architecture.md](docs/architecture.md) | How the code is organised and the conventions it follows |
| [releasing.md](docs/releasing.md) | Cutting a release |

When you change behaviour, update the document that describes it. If another document needs the same information, link to it rather than copying it.

## Local development

You need:

- Go, at the version in `go.mod`
- Docker, for the integration tests

`task run` serves streamable HTTP on `127.0.0.1:3000/mcp` against `MDB_MCP_CONNECTION_STRING`. Point it at a local or throwaway MongoDB.

## Tests

- **Unit tests** (`go test ./...`) cover what needs no database, such as configuration loading.
- **Integration tests** (`test/`, build tag `integration`) start one MongoDB container per version in `support.Versions`, seed it from `test/fixtures` and call every tool through an in-memory MCP client. The versions run in parallel.

```sh
task test-integration
go test -tags integration -run 'TestTools/4.2' ./test/             # one version
go test -tags integration -run 'TestTools/.*/IndexCheck' ./test/   # one case on every version
```

The `mongo:3.2` image is amd64 only. On Apple Silicon it runs under emulation.

To add a MongoDB version, add it to `support.Versions` and run the suite. A case that behaves differently on the new version needs a fix or an entry in [design.md](docs/design.md), not a skip.

## Updating from upstream

Each tool follows a file in mongodb-mcp-server ([mapping](docs/architecture.md#mapping-to-upstream)). To pick up an upstream change, diff that file between the release in [design.md](docs/design.md#upstream-version) and the new one, port what applies to MongoDB 3.2 to 4.4, then update the release there.

## Commit messages

Start each commit subject with a [Conventional Commits](https://www.conventionalcommits.org/) prefix. GoReleaser groups the release changelog by it:

| Prefix | Changelog group |
|---|---|
| `feat:` | Features |
| `fix:` | Bug fixes |
| `perf:` | Performance |
| `docs:` | Documentation |
| `test:`, `ci:`, `chore:`, `build:` | left out |
| anything else, such as `refactor:` | Other |

A scope and `!` for breaking changes are fine: `feat(find)!: drop the string sort directions`. Keep the subject short, in the imperative, without a trailing period.

## Version stamping

`task build` stamps `main.version` with the output of `git describe`. Set `VERSION=x` to override it. Release builds stamp the tag without its `v`. `-version` prints it.
