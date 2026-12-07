# syntax=docker/dockerfile:1
FROM golang:1.23-alpine AS builder

WORKDIR /build

# Provision certs and timezone data for the scratch layer
RUN apk --no-cache add ca-certificates tzdata

# Leverage Docker cache layer for go modules
COPY go.mod go.sum ./
RUN go mod download

# Mount source and compile statically
COPY . .
ARG MAIN_PATH=./main.go
ARG BUILD_TAGS=""
RUN CGO_ENABLED=0 GOOS=linux go build -tags "${BUILD_TAGS}" -ldflags="-w -s" -o agentbridge "${MAIN_PATH}"

# --- Runtime Stage ---
FROM scratch

LABEL org.opencontainers.image.title="agentbridge-gateway" \
      org.opencontainers.image.description="AgentBridge CLI & Dynamic AEO/MCP Reverse Proxy" \
      org.opencontainers.image.vendor="Planta IA Advisory"

COPY --from=builder /etc/passwd /etc/passwd
COPY --from=builder /etc/group /etc/group
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

COPY --from=builder /build/agentbridge /agentbridge
COPY --from=builder /build/public /public
COPY --from=builder /build/mcp-config /mcp-config

USER nobody:nobody

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
    CMD ["/agentbridge", "health"]

ENTRYPOINT ["/agentbridge"]
CMD ["serve"]
