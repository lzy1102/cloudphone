# Session Service Dockerfile
FROM golang:1.21-alpine AS builder

WORKDIR /app

# 安装依赖
RUN apk add --no-cache git

# 复制 go.mod 并下载依赖
COPY go.mod ./
RUN go mod download || true

# 复制源码并编译
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o session-service .

# 运行镜像
FROM alpine:3.19

WORKDIR /app

# 安装 ca-certificates
RUN apk --no-cache add ca-certificates tzdata

# 复制二进制文件
COPY --from=builder /app/session-service .

# 设置时区
ENV TZ=Asia/Shanghai

# 暴露端口
EXPOSE 8087

# 运行
CMD ["./session-service"]
