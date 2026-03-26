// CloudPhone MongoDB 初始化脚本
// 在容器首次启动时自动执行

// 切换到 cloudphone 数据库
db = db.getSiblingDB('cloudphone');

// ==================== 索引创建 ====================

// Devices 集合索引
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

// Users 集合索引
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

// Sessions 集合索引
db.user_sessions.createIndex(
  { user_id: 1, created_at: -1 },
  { name: 'idx_user_sessions' }
);

db.user_sessions.createIndex(
  { expires_at: 1 },
  { expireAfterSeconds: 0, name: 'idx_session_expire' }
);

// Backups 集合索引
db.backups.createIndex(
  { device_id: 1, created_at: -1 },
  { name: 'idx_backup_device' }
);

db.backups.createIndex(
  { backup_id: 1 },
  { unique: true, name: 'idx_backup_id_unique' }
);

// Events 集合索引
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

// Agents 集合索引
db.agents.createIndex(
  { agent_id: 1 },
  { unique: true, name: 'idx_agent_id_unique' }
);

db.agents.createIndex(
  { status: 1, last_heartbeat: 1 },
  { name: 'idx_agent_status_heartbeat' }
);

// 事务日志索引
db.balance_transactions.createIndex(
  { user_id: 1, created_at: -1 },
  { name: 'idx_transaction_user' }
);

db.balance_transactions.createIndex(
  { transaction_id: 1 },
  { unique: true, name: 'idx_transaction_id_unique' }
);

// ==================== 默认用户创建 ====================
// 注意: 密码使用 bcrypt 哈希，成本因子 10
// Admin@123 -> $2a$10$N9qo8uLOickgx2ZMRZoMyeIjZRGdjGj/n3.rsQ5pPjZ5yVlWK5WAe

var defaultUsers = [
  {
    _id: ObjectId("000000000000000000000001"),
    username: "admin",
    email: "admin@cloudphone.local",
    password_hash: "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZRGdjGj/n3.rsQ5pPjZ5yVlWK5WAe", // Admin@123
    role: "super_admin",
    status: "active",
    email_verified: true,
    two_fa_enabled: false,
    parent_id: ObjectId("000000000000000000000000"),
    quota: {
      max_devices: 5,
      max_running_devices: 3,
      max_backups: 20,
      max_backup_storage_gb: 50,
      max_daily_backups: 10,
      max_proxies: 5,
      max_scripts: 10,
      max_team_members: 0,
      max_concurrent_tasks: 3
    },
    usage: {
      devices: 0,
      running_devices: 0,
      backups: 0,
      backup_storage_gb: 0,
      daily_backups: 0,
      proxies: 0,
      scripts: 0,
      team_members: 0,
      running_tasks: 0
    },
    balance: {
      minutes: 999999,
      total_purchased: 999999,
      total_used: 0,
      total_gifted: 0,
      total_gifted_out: 0
    },
    profile: {
      avatar: "",
      nickname: "超级管理员",
      company: "",
      referrer_id: ""
    },
    created_at: new Date(),
    updated_at: new Date()
  },
  {
    _id: ObjectId("000000000000000000000002"),
    username: "operator",
    email: "operator@cloudphone.local",
    password_hash: "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZRGdjGj/n3.rsQ5pPjZ5yVlWK5WAe", // Admin@123
    role: "admin",
    status: "active",
    email_verified: true,
    two_fa_enabled: false,
    parent_id: ObjectId("000000000000000000000001"),
    quota: {
      max_devices: 3,
      max_running_devices: 2,
      max_backups: 10,
      max_backup_storage_gb: 20,
      max_daily_backups: 5,
      max_proxies: 3,
      max_scripts: 5,
      max_team_members: 0,
      max_concurrent_tasks: 2
    },
    usage: {
      devices: 0,
      running_devices: 0,
      backups: 0,
      backup_storage_gb: 0,
      daily_backups: 0,
      proxies: 0,
      scripts: 0,
      team_members: 0,
      running_tasks: 0
    },
    balance: {
      minutes: 1000,
      total_purchased: 1000,
      total_used: 0,
      total_gifted: 0,
      total_gifted_out: 0
    },
    profile: {
      avatar: "",
      nickname: "运营管理员",
      company: "",
      referrer_id: ""
    },
    created_at: new Date(),
    updated_at: new Date()
  },
  {
    _id: ObjectId("000000000000000000000003"),
    username: "user",
    email: "user@cloudphone.local",
    password_hash: "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZRGdjGj/n3.rsQ5pPjZ5yVlWK5WAe", // Admin@123
    role: "user",
    status: "active",
    email_verified: true,
    two_fa_enabled: false,
    parent_id: ObjectId("000000000000000000000001"),
    quota: {
      max_devices: 2,
      max_running_devices: 1,
      max_backups: 5,
      max_backup_storage_gb: 10,
      max_daily_backups: 3,
      max_proxies: 2,
      max_scripts: 3,
      max_team_members: 0,
      max_concurrent_tasks: 1
    },
    usage: {
      devices: 0,
      running_devices: 0,
      backups: 0,
      backup_storage_gb: 0,
      daily_backups: 0,
      proxies: 0,
      scripts: 0,
      team_members: 0,
      running_tasks: 0
    },
    balance: {
      minutes: 100,
      total_purchased: 100,
      total_used: 0,
      total_gifted: 0,
      total_gifted_out: 0
    },
    profile: {
      avatar: "",
      nickname: "普通用户",
      company: "",
      referrer_id: ""
    },
    created_at: new Date(),
    updated_at: new Date()
  },
  {
    _id: ObjectId("000000000000000000000004"),
    username: "trial",
    email: "trial@cloudphone.local",
    password_hash: "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZRGdjGj/n3.rsQ5pPjZ5yVlWK5WAe", // Admin@123
    role: "trial",
    status: "active",
    email_verified: true,
    two_fa_enabled: false,
    parent_id: ObjectId("000000000000000000000001"),
    quota: {
      max_devices: 1,
      max_running_devices: 1,
      max_backups: 2,
      max_backup_storage_gb: 5,
      max_daily_backups: 1,
      max_proxies: 1,
      max_scripts: 1,
      max_team_members: 0,
      max_concurrent_tasks: 1
    },
    usage: {
      devices: 0,
      running_devices: 0,
      backups: 0,
      backup_storage_gb: 0,
      daily_backups: 0,
      proxies: 0,
      scripts: 0,
      team_members: 0,
      running_tasks: 0
    },
    balance: {
      minutes: 30,
      total_purchased: 30,
      total_used: 0,
      total_gifted: 0,
      total_gifted_out: 0
    },
    profile: {
      avatar: "",
      nickname: "试用用户",
      company: "",
      referrer_id: ""
    },
    created_at: new Date(),
    updated_at: new Date()
  }
];

// 插入默认用户 (如果不存在)
defaultUsers.forEach(function(user) {
  var existing = db.users.findOne({ email: user.email });
  if (!existing) {
    db.users.insertOne(user);
    print('Created default user: ' + user.username + ' (' + user.email + ')');
  } else {
    print('User already exists: ' + user.username);
  }
});

// ==================== 默认 Agent 创建 ====================
// 注意: labels 字段必须包含 platform，否则调度器无法选择 Agent

var defaultAgents = [
  {
    _id: ObjectId("000000000000000000000010"),
    agent_id: "agent-001",
    name: "Agent Node 1",
    host: "",
    port: 0,
    status: "offline",
    version: "1.0.0",
    max_devices: 50,
    device_count: 0,
    running_count: 0,
    labels: {
      platform: "android"  // 关键: 必须设置 platform 标签
    },
    resources: {
      cpu_percent: 0,
      memory_percent: 0,
      disk_percent: 0
    },
    last_heartbeat: null,
    created_at: new Date(),
    updated_at: new Date()
  }
];

// 插入默认 Agent (如果不存在)
defaultAgents.forEach(function(agent) {
  var existing = db.agents.findOne({ agent_id: agent.agent_id });
  if (!existing) {
    db.agents.insertOne(agent);
    print('Created default agent: ' + agent.agent_id + ' (platform: ' + agent.labels.platform + ')');
  } else {
    // 如果 Agent 存在但没有 labels，更新它
    if (!existing.labels || Object.keys(existing.labels).length === 0) {
      db.agents.updateOne(
        { agent_id: agent.agent_id },
        { $set: { labels: agent.labels, updated_at: new Date() } }
      );
      print('Updated agent labels: ' + agent.agent_id);
    } else {
      print('Agent already exists: ' + agent.agent_id);
    }
  }
});

// ==================== 设备组创建 ====================

var defaultGroup = {
  _id: ObjectId("000000000000000000000000"),
  name: "默认分组",
  description: "系统默认设备分组",
  user_id: null,  // 系统级分组
  parent_id: null,
  device_count: 0,
  created_at: new Date(),
  updated_at: new Date()
};

var existingGroup = db.device_groups.findOne({ _id: defaultGroup._id });
if (!existingGroup) {
  db.device_groups.insertOne(defaultGroup);
  print('Created default device group');
}

print('========================================');
print('CloudPhone MongoDB initialization completed');
print('========================================');
print('Default users:');
print('  - admin@cloudphone.local / Admin@123 (super_admin)');
print('  - operator@cloudphone.local / Admin@123 (admin)');
print('  - user@cloudphone.local / Admin@123 (user)');
print('  - trial@cloudphone.local / Admin@123 (trial)');
print('');
print('Default agents:');
print('  - agent-001 (platform: android)');
print('========================================');
