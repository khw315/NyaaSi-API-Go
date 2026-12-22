# ──────────────────────────────────────────────────────────────
# NyaaSi-API Go — Docker image
# ──────────────────────────────────────────────────────────────
FROM golang:1.27.4-alpine AS builder

WORKDIR /app

# Copy module files and download dependencies
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build static Go binary
ARG VERSION=2.2.0
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s -X main.version=${VERSION}" -o nyaa-api .

# ──────────────────────────────────────────────────────────────
# Final stage: minimal runtime environment
# ──────────────────────────────────────────────────────────────
FROM alpine:3.20

WORKDIR /app

LABEL org.opencontainers.image.source=https://github.com/khw315/NyaaSi-API-Go
LABEL org.opencontainers.image.licenses=GPL-3.0
LABEL org.opencontainers.image.description="API for nyaa.si and sukebei.nyaa.si built with Go"

# Install ca-certificates and create a non-root user
RUN apk add --no-cache ca-certificates && \
    addgroup -S appgroup && adduser -S appuser -G appgroup

# Copy binary from builder and prepare writable data directory for embedded SQLite
COPY --from=builder /app/nyaa-api /app/nyaa-api
RUN mkdir -p /app/data && chown -R appuser:appgroup /app/data

USER appuser

EXPOSE 88

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
    CMD wget --spider -q http://127.0.0.1:88/health || exit 1

CMD ["/app/nyaa-api"]
