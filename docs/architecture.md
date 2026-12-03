# Architecture

How the code is organised and the conventions it follows. For the design decisions, see [design.md](design.md).

**References:**
- [mongodb-mcp-server](https://github.com/mongodb-js/mongodb-mcp-server): the structure and behaviour this server mirrors.
- Go's [Organizing a Go module](https://go.dev/doc/modules/layout), the "server project" layout.
- The [Go MCP SDK](https://github.com/modelcontextprotocol/go-sdk).

## Layout

```
cmd/legacy-mongodb-mcp-server/   main, run(): flags, wiring and transports
internal/
  config/                        MDB_MCP_* environment variables (caarlos0/env struct tags)
  server/                        the MCP server, the tool list, the HTTP handler
  tools/                         the tool base, the MongoDB access layer, guards and result formatting
    read/                        tools with operation type "read": one file per tool
    metadata/                    tools with operation type "metadata": one file per tool
test/                            integration tests (build tag integration)
  support/                       containers, the in-memory MCP client
  fixtures/                      seed data
tools/go.mod                     dev tools, run with go tool -modfile=tools/go.mod
```

### Dependency direction

```
cmd → server → tools/read, tools/metadata → tools → config
```

- `tools` imports no other internal package except `config`.
- A tool file imports only `tools` and libraries.

## Mapping to upstream

Paths on the right are under `packages/` in mongodb-mcp-server.

| Here | Upstream |
|---|---|
| `tools.Def`, `tools.New`, `Tool.Register` | `core/src/toolBase.ts` (`ToolBase`) |
| `tools.MongoDB` | `tools-mongodb/src/mongodbTool.ts` (`MongoDBToolBase`) |
| `tools.ConnArgs`, `DBArgs`, `CollArgs`, `EJSON` | `tools-mongodb/src/args.ts`, `mongodbSchemas.ts` |
| `tools.Untrusted`, `errorResult` | `formatUntrustedData` and `handleError` in `core/src/toolBase.ts` |
| `MongoDB.CheckIndex` | `tools-mongodb/src/helpers/indexCheck.ts` |
| `MongoDB.CheckQuery` | `tools-mongodb/src/helpers/mqlGuards.ts` |
| `tools.CollectUntilMaxBytes` | `tools-mongodb/src/helpers/collectCursorUntilMaxBytes.ts` |
| `tools.ErrorCode` | `tools-mongodb/src/common/errors.ts` |
| `internal/tools/read/<name>.go` | `tools-mongodb/src/tools/read/<name>.ts` |
| `internal/tools/metadata/<name>.go` | `tools-mongodb/src/tools/metadata/<name>.ts` |
| `server.AllTools` | `mongodb-mcp-server/src/allTools.ts` |
| `server.New` disabling tools | `verifyAllowed` in `core/src/toolBase.ts` |
| `config.Load` | `cli/src/config/userConfig.ts` |

## Tools

A tool is a `tools.Def[In]` passed to `tools.New`:

- `Name` and `OperationType` (`read` or `metadata`). Annotations follow from the operation type: `readOnlyHint` true, `destructiveHint` false, `openWorldHint` true, as upstream.
- `In`, the argument struct. Its input schema is inferred from the struct and its `jsonschema` tags. Embed `tools.CollArgs` or `tools.DBArgs` for the namespace, and use `tools.EJSON` for any object in Extended JSON. `EJSON` keeps the raw text, so a sort's key order survives.
- `Schema`, an optional function that adjusts the inferred schema, such as adding an enum.
- `Execute`, which returns a result or an error. `tools.Text` returns plain text and `tools.Untrusted` wraps database data. An error becomes `Error running <tool>: <message>`, except an index check refusal, which is returned as is.

`Tool.Register` adds the call timeout and one log line per call.

To add a tool, write its file in `read/` or `metadata/`, add it to `server.AllTools`, add a case to `test/tools_test.go`, and document it in [tools.md](tools.md).

## Rules

1. **Only `tools.MongoDB` runs commands.** `Command` and `Cursor` accept only the commands in `readCommands` and add `maxTimeMS` and the read preference. Tools call `Collection` for `Find`, `CountDocuments` and `EstimatedDocumentCount`, each with `SetMaxTime`. `collection-schema` is the one caller of `Aggregate`, with a fixed `$sample` pipeline.
2. **Lint enforces it.** `forbidigo` in `.golangci.yml` forbids the driver's write, session, `RunCommand` and `Aggregate` methods outside the files above.
3. **Arguments are parsed in the tool.** A tool converts `EJSON` with `Document` or `Sort` and runs `CheckQuery` before any command. `tools.New` decodes the raw arguments itself, because the SDK's own decoding loses key order.
4. **Nothing secret in logs.** Logs carry the tool, the namespace, the duration and an error code, never arguments, documents or error messages. The connection string is never logged or returned.
5. **No globals** beyond `main.version` and read-only lookup tables.
6. **Errors** are wrapped with `%w`. Tool errors that upstream numbers use `tools.Error` with its `ErrorCode`.
7. **stdout is the stdio transport.** Logs go to stderr as JSON.

## Wiring and lifecycle

- `main` calls `run(ctx, args, lookupEnv, stdout, stderr)`, which loads the configuration, creates the client, builds the server and serves stdio or HTTP until SIGINT or SIGTERM.
- The driver connects lazily, so a database that is down doesn't fail startup. A tool call reports it instead.
- A tool call's context times out at `MDB_MCP_TIMEOUT_MS` plus 5 seconds, so the server's own `maxTimeMS` error normally arrives first.
- HTTP shutdown is `http.Server.Shutdown` under a 10 s timeout, then `Close`.

## Testing

- **Unit tests** cover code that needs no database.
- **Integration tests** in `test/` run every case against every version in `support.Versions`, one container each, in parallel. They check each tool's text and data, the limits, the guards, the index check, that no insert, update or delete happens (`opcounters`), and that every command carries `maxTimeMS` (the profiler).
- Tests use testify's `require` and `assert`, and are table-driven where cases share a shape. Each version's subtests use only that version's container.

## Tooling

- Dev tools and their versions are listed in `tools/go.mod` as `tool` directives. Run them with `go tool -modfile=tools/go.mod <tool>`. The main `go.mod` lists only runtime and test dependencies.
- CI runs `task check`, so a new check goes into `Taskfile.yml` only.
