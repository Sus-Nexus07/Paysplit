# syntax=docker/dockerfile:1

FROM golang:1.27-alpine AS builder
WORKDIR /src
RUN apk add --no-cache ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/paysplit-api ./cmd/api

FROM alpine:3.21
RUN apk add --no-cache ca-certificates wget \
    && addgroup -S appgroup \
    && adduser -S appuser -G appgroup
WORKDIR /app
COPY --from=builder /out/paysplit-api /app/paysplit-api
COPY --from=builder /src/migrations /app/migrations
USER appuser

ENV PORT=8080
ENV MIGRATIONS_DIR=/app/migrations
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- "http://127.0.0.1:${PORT}/healthz" >/dev/null 2>&1 || exit 1

ENTRYPOINT ["/app/paysplit-api"]
