# Configuration

The server reads only environment variables. Their names and defaults match mongodb-mcp-server's `MDB_MCP_*` variables. A variable that is set but empty counts as unset.

## Command line

- **Flags:** `-version` prints `legacy-mongodb-mcp-server {version}` and exits. `-h` prints usage.
- **Exit codes:** 0 after a clean shutdown, `-h` or `-version`. 1 on a configuration, startup or serve error, with the message on stderr.

## Variables

| Variable | Default | Meaning |
|---|---|---|
| `MDB_MCP_CONNECTION_STRING` | required | The MongoDB connection string |
| `MDB_MCP_TRANSPORT` | `stdio` | `stdio` or `http` |
| `MDB_MCP_HTTP_HOST` | `127.0.0.1` | Listen address for `http` |
| `MDB_MCP_HTTP_PORT` | `3000` | Listen port for `http`; `0` picks a free one |
| `MDB_MCP_DANGEROUS_HOST_BINDING` | `false` | Allow a non-loopback `MDB_MCP_HTTP_HOST` |
| `MDB_MCP_HTTP_BODY_LIMIT` | `102400` | Largest request body in bytes |
| `MDB_MCP_IDLE_TIMEOUT_MS` | `600000` | Closes an HTTP session after this long without requests |
| `MDB_MCP_DISABLED_TOOLS` | | Comma-separated tool names, categories (`mongodb`) or operation types (`read`, `metadata`) to leave out |
| `MDB_MCP_INDEX_CHECK` | `false` | Refuse `find` and `count` when the plan doesn't use an index |
| `MDB_MCP_DISABLE_SERVER_SIDE_JS` | `true` | Reject `$where`, `$function` and `$accumulator` |
| `MDB_MCP_MAX_DOCUMENTS_PER_QUERY` | `100` | Most documents `find` returns; `0` or less for no limit |
| `MDB_MCP_MAX_BYTES_PER_QUERY` | `16777216` | Most bytes of documents a response holds; caps `responseBytesLimit` |
| `MDB_MCP_TIMEOUT_MS` | `30000` | `maxTimeMS` of every command |
| `MDB_MCP_QUERY_COUNT_TIMEOUT_MS` | `10000` | `maxTimeMS` of the count that runs beside `find` |

The server reports every invalid variable at once and exits with 1.

## Connection string

- Options in the connection string override the server's defaults: `readPreference=secondaryPreferred`, `readConcernLevel=local`, `maxPoolSize=5` and `appName=legacy-mongodb-mcp-server`.
- A single host without `replicaSet` is discovered as whatever it is: a replica set member, a mongos or a standalone. Add `directConnection=true` to read from that host only.
- Use a database user with only the `read` role (or `readAnyDatabase` for `list-databases`).

## Logging

- JSON to stderr, one line per tool call: `tool`, `database`, `collection` and `duration_ms`, plus `error_code` or `mongodb_error_code` on failure.
- Arguments, documents, error messages and the connection string are never logged.
