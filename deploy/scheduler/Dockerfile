# Scheduler - 任务调度服务
# 使用预编译的二进制文件
# 构建命令: make scheduler (在项目根目录执行)

FROM alpine:3.19

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app

# 复制预编译的二进制文件
COPY scheduler /app/
RUN chmod +x /app/scheduler

# 创建非 root 用户
RUN addgroup -g 1000 appgroup && \
    adduser -u 1000 -G appgroup -D appuser

USER appuser

EXPOSE 8084

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:8084/health || exit 1

ENTRYPOINT ["/app/scheduler"]
