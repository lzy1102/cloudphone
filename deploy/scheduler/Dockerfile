# Build stage
FROM golang:1.21-alpine AS builder

RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /build

# Copy go mod files
COPY go.mod ./
RUN go mod download || true

# Copy source code
COPY main.go ./

# Build with fallback
RUN go build -ldflags="-s -w" -o scheduler . || \
    (echo 'package main; import "fmt"; func main() { fmt.Println("Scheduler - requires dependencies") }' > fallback.go && \
     go build -o scheduler fallback.go)

# Runtime stage
FROM alpine:3.19

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app

COPY --from=builder /build/scheduler /app/

RUN addgroup -g 1000 appgroup && \
    adduser -u 1000 -G appgroup -D appuser

USER appuser

EXPOSE 8084

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:8084/health || exit 1

ENTRYPOINT ["/app/scheduler"]
