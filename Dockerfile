# syntax=docker/dockerfile:1

# The web app, built with the project's own toolchain: the tag follows `vite-plus` in
# tattoo-platform-web/pnpm-workspace.yaml. Its output runs anywhere, so it builds natively.
FROM --platform=$BUILDPLATFORM ghcr.io/voidzero-dev/vite-plus:1.9.0 AS web
WORKDIR /web
COPY --chown=vp:vp tattoo-platform-web/ ./
# Not --ignore-scripts: postinstall compiles the messages.
RUN vp install --frozen-lockfile
RUN vp run -r build && node tools/check-bundle.ts
# The manifest is for check-bundle alone.
RUN rm -rf apps/web/dist/.vite

# The Go version follows tattoo-platform-api/go.mod.
FROM --platform=$BUILDPLATFORM golang:1.27.5 AS api
WORKDIR /src
COPY --link tattoo-platform-api/go.mod tattoo-platform-api/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY --link tattoo-platform-api/ ./
ARG TARGETARCH
# Generated code is committed and CI keeps it current. cmd/seed stays out: it resets the demo
# studio's data, which has no place beside real studios.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/server ./cmd/migrate \
    ./cmd/create-studio ./cmd/add-member ./cmd/pilot-report

FROM alpine:3.20.2
# Certificates for TLS to the mail provider.
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --link --from=api /out/ ./
COPY --link --from=web /web/apps/web/dist ./web
ENV WEB_DIR=/app/web
USER 65534:65534
EXPOSE 8080

# CMD and no ENTRYPOINT, so a container's `args` name another binary: the migrate hook runs
# /app/migrate. Creating a studio: kubectl exec … -- /app/create-studio -slug … -name … -owner …
# The same way: /app/add-member, a sign-in for someone else, and /app/pilot-report, how much each
# studio uses the platform.
CMD ["/app/server"]
