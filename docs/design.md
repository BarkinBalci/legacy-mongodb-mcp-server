# Design decisions

Design decisions behind legacy-mongodb-mcp-server, and why. For the tools, see [tools.md](tools.md). For how the code is organised, see [architecture.md](architecture.md).

## Scope

- The server serves MongoDB 3.2 to 4.4, the versions mongodb-mcp-server can't reach. Later versions may work, but mongodb-mcp-server is the better choice for them.
- It is read-only. It has no write tools, not even behind a flag, and no tool runs a pipeline or JavaScript that a caller supplies.
- It mirrors mongodb-mcp-server, so a client or prompt written for upstream works unchanged, and so the code has one outside reference to follow.

## Upstream version

The tools follow mongodb-mcp-server **v3.4.0**. [CONTRIBUTING.md](../CONTRIBUTING.md#updating-from-upstream) describes how to pick up a later release.

## Driver

- The server uses `go.mongodb.org/mongo-driver` v1.10.6, the last release that supports MongoDB 3.2 and 3.4. v1.11 requires MongoDB 3.6.
- On 3.2 and 3.4 the driver wraps commands in `OP_QUERY` and sends no sessions. Nothing here depends on sessions.

## Load on the database

- Every command carries `maxTimeMS`, set by `MDB_MCP_TIMEOUT_MS` (30 s by default). The count beside `find` uses `MDB_MCP_QUERY_COUNT_TIMEOUT_MS` (10 s), as upstream. The integration tests check this with the profiler on every version.
- `maxTimeMS` bounds time, not memory: the server checks it between documents. So `$expr` and aggregation expressions in a projection are rejected, since one evaluation can allocate enough to get mongod killed.
- MongoDB 3.2 runs an explained query without `maxTimeMS`, so `explain` allows only `queryPlanner` there, which plans without running.
- Reads go to a secondary when there is one (`secondaryPreferred`) with read concern `local`. The connection pool holds at most 5 connections. The connection string overrides any of these.
- `find` returns at most 100 documents and stops reading at 1 MiB by default, as upstream. The server never holds more than one response's documents.
- The index check is off by default, as upstream. Without it, a query on an unindexed field scans until `maxTimeMS` stops it, and `find` runs an unindexed count beside it. For a production database, set `MDB_MCP_INDEX_CHECK=true`.
- The index check fails open: if the explain itself fails, the query runs. This matches upstream.

## Safety

- Write safety comes from the code, not from the database user: no write methods (enforced by lint), and a command allowlist for everything else. Use a read-only database user as well.
- `$where`, `$function` and `$accumulator` are rejected at any depth of a filter, projection or query, unless `MDB_MCP_DISABLE_SERVER_SIDE_JS=false`. `$expr` is always rejected.
- Data from the database is returned inside upstream's untrusted-data wrapper, so a client can tell it apart from instructions.
- The HTTP transport refuses a non-loopback address unless `MDB_MCP_DANGEROUS_HOST_BINDING=true`, and limits request bodies to 100 KiB. It rejects cross-origin browser requests, and browser requests whose `Host` isn't loopback, which is what a DNS rebinding page sends. MCP clients aren't browsers and aren't affected.

## Deviations from upstream

Each tool otherwise follows its upstream file ([mapping](architecture.md#mapping-to-upstream)).

| Area | Upstream | Here | Why |
|---|---|---|---|
| Tools | Also `aggregate`, `aggregate-db`, `export`, `mongodb-logs`, `connect`, `list-connections` and the write tools | Left out | Read-only, one fixed connection, and no caller-supplied pipelines |
| `estimated-count` | No such tool | Added | A whole-collection count that reads no documents. `count` without a query scans the collection |
| `connectionId` | Required on every tool | Optional and ignored | There is one connection, set at startup |
| `collection-storage-size` | `$collStats` | `collStats` command, after checking that the collection exists | `$collStats` needs 3.4, and versions report a missing collection differently |
| `collection-schema` | Can read a `$jsonSchema` validator (`schemaSource`) | Samples only | `$jsonSchema` validators need 3.6 |
| `explain` | Also explains `aggregate`; also `queryPlannerExtended` | `find` and `count`; `queryPlanner`, `executionStats` and `allPlansExecution`, and only `queryPlanner` on 3.2 | `aggregate` isn't exposed, 3.2 to 4.4 reject `queryPlannerExtended`, and 3.2 runs explained queries without `maxTimeMS` |
| `$expr`, projection expressions | Allowed | Rejected | Their memory use isn't bounded by `maxTimeMS` |
| `limit`, `responseBytesLimit` of 0 or less | No limit, and the configured maximum | The defaults, 10 and 1 MiB | A caller can't ask for everything by passing 0 |
| `collection-indexes` | Also lists Atlas Search indexes | Classic indexes only | Search indexes don't exist on these versions |
| `list-collections` | Suggests `create-collection` when there are none | No suggestion | The tool doesn't exist here |
| Output | Text plus `structuredContent` | Text only | The text carries the same data |
| Document format | Compass's idiomatic EJSON | Relaxed Extended JSON | What the Go driver writes. `$oid` and `$date` look the same |
| Timeouts | Driver `timeoutMS` | `maxTimeMS` on each command | `timeoutMS` needs a newer driver |
| Configuration | Flags, environment and a config file | Environment only | One way to configure a sidecar |
| Transport | Also legacy SSE sessions | stdio and streamable HTTP | Supported by the Go MCP SDK |
| Connection pool | Driver default (100) | 5, unless the connection string sets `maxPoolSize` | Keep the load on legacy clusters small |
