# Cassetta: a Node stage builds the web app, a Go stage builds a static binary with the bundle embedded, and the
# runtime is distroless/static, non-root (ADR-0003, ADR-0020). Check it with: make docker-test
# Base images are pinned by digest, and there is no "# syntax" line, which would download one more (ADR-0032). Print a tag's
# digest with: docker buildx imagetools inspect <image>:<tag>

# The build stages run on the building machine: the web bundle is the same everywhere, and Go cross-compiles.
FROM --platform=$BUILDPLATFORM node:24.23.0-trixie-slim@sha256:83079001d4ca6bf276035aa1c7b819b9542fc87a858a4fdc52ccc014bbf92143 AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27.5-trixie@sha256:9e90ede802d84ae4c908cea5ebd9751386bd5c925d94e51c45b38844341e4e50 AS go
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/embed.go web/
COPY --from=web /src/web/dist web/dist
ARG TARGETOS TARGETARCH
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags "-s -w -X github.com/tilnp/cassetta/internal/version.version=${VERSION}" \
      -o /out/cassetta ./cmd/cassetta \
 && mkdir /out/data

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=go /out/cassetta /cassetta
# ADR-0031. The base image's own notices are in /usr/share/doc.
COPY LICENSE THIRD_PARTY_NOTICES /licenses/
# Owned by the nonroot user, so a fresh named or anonymous volume mounted here starts writable.
COPY --from=go --chown=65532:65532 /out/data /data
USER 65532:65532
# SQLITE_TMPDIR: a large sort spills to an unlinked temp file that can need as much space as the database (ADR-0018).
ENV CASSETTA_DATA_DIR=/data \
    CASSETTA_LISTEN_ADDR=:8080 \
    SQLITE_TMPDIR=/data
EXPOSE 8080
VOLUME /data
HEALTHCHECK --interval=30s --timeout=5s --start-period=30s --start-interval=2s --retries=3 \
  CMD ["/cassetta", "healthcheck"]
ENTRYPOINT ["/cassetta"]
CMD ["serve"]
