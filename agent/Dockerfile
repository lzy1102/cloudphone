# Build stage
FROM python:3.11-slim AS builder

WORKDIR /app

# 安装系统依赖
RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential \
    libopus-dev \
    libvpx-dev \
    pkg-config \
    && rm -rf /var/lib/apt/lists/*

# 安装 Python 依赖
COPY pyproject.toml ./
RUN pip install --no-cache-dir --upgrade pip -i https://pypi.tuna.tsinghua.edu.cn/simple && \
    pip install --no-cache-dir . -i https://pypi.tuna.tsinghua.edu.cn/simple

# Runtime stage
FROM python:3.11-slim

WORKDIR /app

# 安装运行时依赖
RUN apt-get update && apt-get install -y --no-install-recommends \
    ffmpeg \
    libsm6 \
    libxext6 \
    docker-cli \
    adb \
    curl \
    wget \
    libopus0 \
    libvpx9 \
    procps \
    && rm -rf /var/lib/apt/lists/*

# 安装 scrcpy server
RUN mkdir -p /usr/local/share/scrcpy && \
    wget -q https://github.com/Genymobile/scrcpy/releases/download/v2.4/scrcpy-server-v2.4 -O /usr/local/share/scrcpy/scrcpy-server.jar

# 复制依赖
COPY --from=builder /usr/local/lib/python3.11/site-packages /usr/local/lib/python3.11/site-packages
COPY --from=builder /usr/local/bin /usr/local/bin

# 复制应用代码
COPY . .

# 设置时区
ENV TZ=Asia/Shanghai
ENV PYTHONUNBUFFERED=1

# 健康检查 - 检查进程是否存活
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD pgrep -f "python.*main.py" > /dev/null || exit 1

# 启动 - 纯后台服务，无 HTTP
CMD ["python", "main.py"]
