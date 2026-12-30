# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web ./web
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath \
    -ldflags="-s -w" \
    -o /out/autos-scan ./cmd/server

FROM alpine:3.21
ARG VERSION=dev
LABEL org.opencontainers.image.source="https://github.com/Azael-Tech-Training/auto-scan-rev-eng" \
      org.opencontainers.image.description="AutosScan — Opinautos real-time Go + Datastar SSE re-architecture" \
      org.opencontainers.image.version="${VERSION}"
RUN apk add --no-cache ca-certificates wget \
    && addgroup -g 1000 autos \
    && adduser -D -u 1000 -G autos autos
WORKDIR /app
COPY --from=build /out/autos-scan /app/autos-scan
ENV PORT=8080 \
    CACHE_TTL=2m
EXPOSE 8080
USER 1000:1000
STOPSIGNAL SIGTERM
HEALTHCHECK --interval=15s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -qO- "http://127.0.0.1:${PORT}/health" >/dev/null || exit 1
ENTRYPOINT ["/app/autos-scan"]
