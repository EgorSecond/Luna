# ── Stage 1: builder ──────────────────────────────────────────────────────────
FROM golang:1.22-alpine AS builder

# Install git so `go mod download` can fetch VCS-pinned modules if needed.
RUN apk add --no-cache git

WORKDIR /build

# Download dependencies first — this layer is cached until go.mod/go.sum change.
COPY go.mod go.sum ./
RUN go mod download

# Copy source and build a statically-linked binary at /app.
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build \
        -trimpath \
        -ldflags="-s -w" \
        -o /app \
        ./cmd/api

# ── Stage 2: runtime ──────────────────────────────────────────────────────────
FROM alpine:3.19

# ca-certificates: required for outbound TLS (e.g. SMTP mock).
# tzdata:          honour TZ env variable at runtime.
RUN apk add --no-cache ca-certificates tzdata

# WORKDIR becomes the process working directory.
# config.Load("config.yaml") resolves to /run/config.yaml.
WORKDIR /run

COPY --from=builder /app /app
COPY config.yaml .

EXPOSE 8080

CMD ["/app"]
