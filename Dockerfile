# Release image, built by GoReleaser from its prebuilt binaries
# (<os>/<arch>/legacy-mongodb-mcp-server in the build context). To build from
# source, use Dockerfile.dev.

# Multi-arch index digest.
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab

ARG TARGETPLATFORM
COPY --chmod=0555 ${TARGETPLATFORM}/legacy-mongodb-mcp-server /usr/bin/legacy-mongodb-mcp-server

# The image's nonroot user, numeric so runAsNonRoot can verify it.
USER 65532:65532
ENV MDB_MCP_TRANSPORT=http
EXPOSE 3000
ENTRYPOINT ["/usr/bin/legacy-mongodb-mcp-server"]
