# Session Service - 使用预编译二进制文件 (一次构建，多处运行)
# 二进制文件已静态链接，兼容 Alpine

FROM alpine:3.19

# 安装运行时依赖
RUN apk --no-cache add ca-certificates tzdata wget

# 创建非 root 用户
RUN addgroup -g 1000 appgroup && \
    adduser -u 1000 -G appgroup -D appuser

WORKDIR /app

# 复制预编译二进制文件
COPY session-service .

# 设置权限
RUN chown -R appuser:appgroup /app && \
    chmod +x session-service

# 设置时区
ENV TZ=Asia/Shanghai

# 切换到非 root 用户
USER appuser

# 暴露端口
EXPOSE 8087

# 健康检查
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -q --timeout=2 -O /dev/null http://localhost:8087/health || exit 1

# 运行
ENTRYPOINT ["./session-service"]
