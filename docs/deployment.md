# Deployment

How to run the server. For the variables, see [configuration.md](configuration.md).

## Install

### Binary archives

Each release on [GitHub Releases](https://github.com/BarkinBalci/legacy-mongodb-mcp-server/releases) has static binaries for linux, darwin and windows on amd64 and arm64. They come as archives (`tar.gz`, or `zip` on Windows) with LICENSE and README.md, plus a `checksums.txt` of SHA-256 sums. Check an archive before unpacking it:

```sh
sha256sum --ignore-missing -c checksums.txt
```

Tags with a prerelease part (`0.2.0-rc.1`) are published as GitHub prereleases. To build from source, run `task build`.

### Container image

`ghcr.io/barkinbalci/legacy-mongodb-mcp-server` is multi-arch (linux/amd64, linux/arm64) and built on `gcr.io/distroless/static-debian12:nonroot`. It is tagged with the exact version (`0.1.0`), `0.1` and `latest`. Prereleases get only their exact version. Use the exact version in production.

- Runs as UID/GID 65532, sets `MDB_MCP_TRANSPORT=http` and listens on 3000.
- There is no shell, so there is no Docker `HEALTHCHECK`.
- `task docker` builds the same image from source as `legacy-mongodb-mcp-server:dev` (`Dockerfile.dev`).

## MCP clients

- **stdio:** the client starts the binary with `MDB_MCP_CONNECTION_STRING` in its environment. See the [README](../README.md#binary).
- **Streamable HTTP:** the endpoint is `http://<host>:<port>/mcp`. Sessions close after `MDB_MCP_IDLE_TIMEOUT_MS` without requests.

## Kubernetes sidecar

Containers in a pod share `127.0.0.1`, so the sidecar keeps the loopback default and the agent connects to `http://127.0.0.1:3000/mcp`:

```yaml
containers:
  - name: legacy-mongodb-mcp
    image: ghcr.io/barkinbalci/legacy-mongodb-mcp-server:<version>
    env:
      - name: MDB_MCP_CONNECTION_STRING
        valueFrom:
          secretKeyRef: {name: mongo-reader, key: uri}
      - name: MDB_MCP_INDEX_CHECK
        value: "true"
    resources:
      requests: {cpu: 10m, memory: 32Mi}
      limits: {memory: 128Mi}
    securityContext:
      runAsNonRoot: true
      readOnlyRootFilesystem: true
      allowPrivilegeEscalation: false
```

Run one sidecar per database. Set `MDB_MCP_HTTP_PORT` to tell several apart in one pod.

## Docker

Inside a container, `127.0.0.1` is the container itself, so a published port needs a non-loopback bind. Publish it on the host's loopback only:

```sh
docker run --rm -p 127.0.0.1:3000:3000 \
  -e MDB_MCP_CONNECTION_STRING \
  -e MDB_MCP_HTTP_HOST=0.0.0.0 -e MDB_MCP_DANGEROUS_HOST_BINDING=true \
  ghcr.io/barkinbalci/legacy-mongodb-mcp-server:latest
```

## Probes

There is no health endpoint. The process exits on a startup error, and a database that is down shows up in tool results rather than failing the process.

## Shutdown

On SIGTERM, the HTTP server stops accepting connections and waits up to 10 s for open requests, then closes.
