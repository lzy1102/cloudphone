# Event Processor - 事件处理服务
# 使用预编译的二进制文件
FROM alpine:latest

RUN apk add --no-cache ca-certificates tzdata wget

WORKDIR /app

# 复制预编译的二进制文件
COPY event-processor /app/

# 创建非 root 用户
RUN addgroup -g 1000 appgroup && \
    adduser -u 1000 -G appgroup -D appuser

USER appuser

EXPOSE 8083

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:8083/health || exit 1

ENTRYPOINT ["/app/event-processor"]
