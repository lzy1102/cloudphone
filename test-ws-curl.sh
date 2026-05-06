#!/bin/bash
# WebSocket 测试脚本 - 使用 curl

echo "=========================================="
echo "WebSocket 测试开始"
echo "=========================================="

# 获取 session_key
echo "正在获取 session_key..."
RESPONSE=$(curl -s -X GET \
  -H "Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VyX2lkIjoiNjljYTJlODdhZDk2ZWRjMDVkYTVhMWM4IiwidXNlcm5hbWUiOiJ1c2VyIiwiZW1haWwiOiJ1c2VyQGNsb3VkcGhvbmUubG9jYWwiLCJyb2xlIjoidXNlciIsImlzcyI6ImNsb3VkcGhvbmUiLCJzdWIiOiI2OWNhMmU4N2FkOTZlZGMwNWRhNWExYzgiLCJleHAiOjE3NzU3ODY0MjksIm5iZiI6MTc3NTcwMDAyOSwiaWF0IjoxNzc1NzAwMDI5fQ.KMFCEjL4ThGAlBbWd6OgnmiIBT9h0kdfK569bltkOb0" \
  http://111.231.192.204:8080/api/v1/devices/69ccbc73a105e0834092b673/stream-session)

echo "API 响应: $RESPONSE"

# 提取 user_token
USER_TOKEN=$(echo $RESPONSE | grep -o '"user_token":"[^"]*"' | cut -d'"' -f4)

if [ -z "$USER_TOKEN" ]; then
    echo "错误: 无法获取 user_token"
    exit 1
fi

echo "获取 user_token 成功"
echo "Token 前 50 字符: ${USER_TOKEN:0:50}..."

# 使用 websocat 测试 WebSocket (如果已安装)
if command -v websocat &> /dev/null; then
    echo ""
    echo "使用 websocat 测试 WebSocket 连接..."
    echo "连接地址: ws://111.231.192.204:8081/ws/user?session_key=${USER_TOKEN:0:30}..."
    
    # 发送 connect 消息，然后等待接收数据
    (echo '{"type":"connect","device_id":"D69CCBC73"}'; sleep 10) | websocat \
        -H "Origin: http://111.231.192.204" \
        "ws://111.231.192.204:8081/ws/user?session_key=$USER_TOKEN" \
        2>&1 | head -100 &
    
    WS_PID=$!
    
    # 等待 10 秒
    sleep 10
    
    # 停止 websocat
    kill $WS_PID 2>/dev/null
    
    echo ""
    echo "WebSocket 测试完成"
else
    echo ""
    echo "websocat 未安装，尝试使用 wscat (npm)..."
    
    if command -v wscat &> /dev/null; then
        echo "使用 wscat 测试 WebSocket 连接..."
        timeout 10 wscat -c "ws://111.231.192.204:8081/ws/user?session_key=$USER_TOKEN" \
            -H "Origin: http://111.231.192.204" 2>&1 | head -50 || true
    else
        echo "错误: 未找到 websocat 或 wscat"
        echo "请安装 websocat: curl -L https://github.com/vi/websocat/releases/download/v1.11.0/websocat.x86_64-unknown-linux-musl -o /usr/local/bin/websocat && chmod +x /usr/local/bin/websocat"
        exit 1
    fi
fi

echo ""
echo "=========================================="
echo "测试完成"
echo "=========================================="
