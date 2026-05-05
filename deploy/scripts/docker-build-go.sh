#!/bin/sh
set -e
echo "Starting Go build..."
export GOPROXY=https://goproxy.cn,direct
export CGO_ENABLED=0
export GOOS=linux
export GOARCH=amd64
cd /app
go mod download
go build -ldflags '-w -s' -o /output/cloudphone-server ./cmd/server
echo "Build complete!"
ls -lh /output/cloudphone-server
