# Versions come from tools.versions: GO_VERSION as a build arg (compose and
# the deploy workflow pass it), the codegen tools by sourcing the file.
ARG GO_VERSION
FROM golang:${GO_VERSION:?build-through-just-or-pass-GO_VERSION-from-tools.versions} AS builder
ARG TARGETARCH
WORKDIR /app
COPY tools.versions ./
RUN --mount=type=cache,id=go-mod,target=/go/pkg/mod,sharing=locked \
    . ./tools.versions && \
    curl -sSfL "https://downloads.sqlc.dev/sqlc_${SQLC_VERSION}_linux_${TARGETARCH}.tar.gz" | tar -xz -C /go/bin sqlc && \
    go install "github.com/TrieOH/ts/cmd/ts@v${TS_VERSION}"
# --- Dependency layer ---
COPY go.work go.work.sum ./
COPY lib/go/go.mod lib/go/go.sum ./lib/go/
COPY sdk/go/IdentityX/go.mod sdk/go/IdentityX/go.sum ./sdk/go/IdentityX/
COPY sdk/go/Informd/go.mod sdk/go/Informd/go.sum ./sdk/go/Informd/
COPY sdk/go/Payssage/go.mod sdk/go/Payssage/go.sum ./sdk/go/Payssage/
COPY tools/go/go.mod tools/go/go.sum ./tools/go/
COPY api/identityx/go.mod api/identityx/go.sum ./api/identityx/
COPY api/informd/go.mod api/informd/go.sum ./api/informd/
COPY api/payssage/go.mod api/payssage/go.sum ./api/payssage/
COPY api/univents/go.mod api/univents/go.sum ./api/univents/
COPY api/wspr/go.mod api/wspr/go.sum ./api/wspr/
COPY cli/go/wspr/go.mod cli/go/wspr/go.sum ./cli/go/wspr/
RUN --mount=type=cache,id=go-mod,target=/go/pkg/mod,sharing=locked \
    go mod download
# --- Source layer ---
COPY lib/go/ ./lib/go/
COPY sdk/go/IdentityX/ ./sdk/go/IdentityX/
COPY sdk/go/Informd/ ./sdk/go/Informd/
COPY sdk/go/Payssage/ ./sdk/go/Payssage/
COPY tools/go/ ./tools/go/
COPY cli/go/wspr/ ./cli/go/wspr/
COPY api/wspr/ ./api/wspr/
COPY api/problems.yml ./api/problems.yml
WORKDIR /app/api/wspr
# The release tag's version, stamped into the bundled spec's info.version
# (ts gen); compose leaves it empty, keeping the placeholder.
ARG SPEC_VERSION
RUN --mount=type=cache,id=go-mod,target=/go/pkg/mod,sharing=locked \
    --mount=type=cache,id=go-build,target=/root/.cache/go-build,sharing=locked \
    ts gen .
RUN --mount=type=cache,id=go-mod,target=/go/pkg/mod,sharing=locked \
    --mount=type=cache,id=go-build,target=/root/.cache/go-build,sharing=locked \
    CGO_ENABLED=0 GOOS=linux go build -o wspr-server ./cmd/wspr-server

# Static health probe for the distroless runtime (no shell/wget/curl there).
RUN CGO_ENABLED=0 GOOS=linux go build -o /healthcheck tools/healthcheck

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
WORKDIR /app
COPY --from=builder /app/api/wspr/wspr-server .
COPY --from=builder /healthcheck /usr/local/bin/healthcheck
USER nonroot:nonroot
EXPOSE 8080
ENV PORT=8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 CMD ["/usr/local/bin/healthcheck"]
CMD ["./wspr-server"]
