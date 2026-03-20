# 使用预编译的二进制文件
# 构建命令: make api (在项目根目录执行)

FROM alpine:3.19

WORKDIR /app

# 安装运行时依赖
RUN apk add --no-cache ca-certificates tzdata

# 复制预编译的二进制文件
COPY cloudphone-server /app/api-gateway
RUN chmod +x /app/api-gateway

# 设置时区
ENV TZ=Asia/Shanghai

# 暴露端口
EXPOSE 8080

# 健康检查
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:8080/health || exit 1

# 启动
ENTRYPOINT ["/app/api-gateway"]
