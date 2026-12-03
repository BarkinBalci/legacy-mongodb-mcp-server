<div align="center">

# legacy-mongodb-mcp-server

<p>A read-only <a href="https://modelcontextprotocol.io">MCP</a> server for MongoDB 3.2 to 4.4, with the read tools of <a href="https://github.com/mongodb-js/mongodb-mcp-server">mongodb-mcp-server</a>.</p>

[![CI](https://github.com/BarkinBalci/legacy-mongodb-mcp-server/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/BarkinBalci/legacy-mongodb-mcp-server/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/BarkinBalci/legacy-mongodb-mcp-server)](https://github.com/BarkinBalci/legacy-mongodb-mcp-server/releases) [![Go version](https://img.shields.io/github/go-mod/go-version/BarkinBalci/legacy-mongodb-mcp-server)](go.mod) [![License](https://img.shields.io/github/license/BarkinBalci/legacy-mongodb-mcp-server)](LICENSE)

</div>

mongodb-mcp-server needs a driver that no longer speaks to MongoDB 3.x, and it can't list the indexes of some 4.x deployments. This server fills that gap: the same tool names, arguments and output, on the Go driver line that still supports MongoDB 3.2.

## Features

- Tested against MongoDB 3.2, 3.4, 3.6, 4.0, 4.2 and 4.4
- Read-only by construction: no write calls, a command allowlist, and `maxTimeMS` on every command
- Reads from secondaries when there are any
- Server-side JavaScript (`$where`, `$function`, `$accumulator`) and `$expr` rejected
- Optional index check that refuses collection scans
- stdio or streamable HTTP, as a single static binary or a container image

## Tools

| Tool | Does |
|---|---|
| `list-databases` | Lists databases with their size on disk |
| `list-collections` | Lists a database's collections |
| `collection-indexes` | Lists a collection's indexes |
| `collection-schema` | Infers a collection's schema from a sample |
| `collection-storage-size` | Returns a collection's data size |
| `db-stats` | Returns a database's `dbStats` |
| `find` | Finds documents |
| `count` | Counts the documents matching a query |
| `estimated-count` | Returns a collection's document count from its metadata |
| `explain` | Explains a `find` or `count` |

Arguments and output are in [docs/tools.md](docs/tools.md).

## Quickstart

### Binary

Download an archive for your platform from
[Releases](https://github.com/BarkinBalci/legacy-mongodb-mcp-server/releases), check it against
`checksums.txt`, then:

```sh
MDB_MCP_CONNECTION_STRING='mongodb://reader:secret@db1,db2/?replicaSet=rs0' legacy-mongodb-mcp-server
```

That serves MCP over stdio. For an MCP client that starts the server itself:

```json
{
  "mcpServers": {
    "legacy-mongodb": {
      "command": "legacy-mongodb-mcp-server",
      "env": { "MDB_MCP_CONNECTION_STRING": "mongodb://reader:secret@db1,db2/?replicaSet=rs0" }
    }
  }
}
```

### Docker

The image serves streamable HTTP at `/mcp` on port 3000:

```sh
docker run --rm -p 127.0.0.1:3000:3000 \
  -e MDB_MCP_CONNECTION_STRING \
  -e MDB_MCP_HTTP_HOST=0.0.0.0 -e MDB_MCP_DANGEROUS_HOST_BINDING=true \
  ghcr.io/barkinbalci/legacy-mongodb-mcp-server:latest
```

As a Kubernetes sidecar, it can keep the default `127.0.0.1` binding. See [deployment.md](docs/deployment.md).

## Limitations

- No `aggregate`, `export`, `mongodb-logs` or connection management tools.
- One connection, set at startup. `connectionId` is accepted and ignored.
- Text output only, without `structuredContent`.
- MongoDB 5.0 and later may work but aren't tested. Use mongodb-mcp-server for them.

## Configuration

Every environment variable is in [docs/configuration.md](docs/configuration.md). The names and defaults match mongodb-mcp-server's `MDB_MCP_*` variables.

## Documentation

**Using**

- [Tools](docs/tools.md): every tool's arguments and output
- [Configuration](docs/configuration.md): environment variables and defaults
- [Deployment](docs/deployment.md): Docker, Kubernetes and MCP clients

**Contributing**

- [Contributing](CONTRIBUTING.md): local development and tests
- [Design](docs/design.md): design decisions and deviations from upstream
- [Architecture](docs/architecture.md): how the code is organised
- [Releasing](docs/releasing.md): cutting a release

## License

[MIT](LICENSE)
