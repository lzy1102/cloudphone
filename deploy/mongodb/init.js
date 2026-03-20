// CloudPhone MongoDB 初始化脚本
// 在容器首次启动时自动执行

// 切换到 cloudphone 数据库
db = db.getSiblingDB('cloudphone');

// ==================== Devices 集合索引 ====================
db.devices.createIndex(
  { device_id: 1 },
  { unique: true, name: 'idx_device_id_unique' }
);

db.devices.createIndex(
  { user_id: 1, status: 1 },
  { name: 'idx_user_status' }
);

db.devices.createIndex(
  { agent_id: 1, status: 1 },
  { name: 'idx_agent_status' }
);

// ==================== Users 集合索引 ====================
db.users.createIndex(
  { username: 1 },
  { unique: true, name: 'idx_username_unique' }
);

db.users.createIndex(
  { email: 1 },
  { unique: true, sparse: true, name: 'idx_email_unique' }
);

db.users.createIndex(
  { role: 1 },
  { name: 'idx_role' }
);

// ==================== Sessions 集合索引 ====================
db.user_sessions.createIndex(
  { user_id: 1, created_at: -1 },
  { name: 'idx_user_sessions' }
);

db.user_sessions.createIndex(
  { expires_at: 1 },
  { expireAfterSeconds: 0, name: 'idx_session_expire' }
);

// ==================== Backups 集合索引 ====================
db.backups.createIndex(
  { device_id: 1, created_at: -1 },
  { name: 'idx_backup_device' }
);

db.backups.createIndex(
  { backup_id: 1 },
  { unique: true, name: 'idx_backup_id_unique' }
);

// ==================== Events 集合索引 ====================
db.event_log.createIndex(
  { event_type: 1, timestamp: -1 },
  { name: 'idx_event_type_time' }
);

db.event_log.createIndex(
  { correlation_id: 1 },
  { name: 'idx_correlation_id' }
);

db.event_log.createIndex(
  { aggregate_id: 1, aggregate_type: 1 },
  { name: 'idx_aggregate' }
);

// ==================== Agents 集合索引 ====================
db.agents.createIndex(
  { agent_id: 1 },
  { unique: true, name: 'idx_agent_id_unique' }
);

db.agents.createIndex(
  { status: 1, last_heartbeat: 1 },
  { name: 'idx_agent_status_heartbeat' }
);

// ==================== 事务日志索引 ====================
db.balance_transactions.createIndex(
  { user_id: 1, created_at: -1 },
  { name: 'idx_transaction_user' }
);

db.balance_transactions.createIndex(
  { transaction_id: 1 },
  { unique: true, name: 'idx_transaction_id_unique' }
);

print('CloudPhone MongoDB indexes created successfully');
