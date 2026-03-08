FROM mongo:4.4

# 复制初始化脚本
COPY init-replica.sh /init-replica.sh
RUN chmod +x /init-replica.sh

# 设置入口点
ENTRYPOINT ["/init-replica.sh"]
