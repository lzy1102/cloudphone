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

db.devices.createIndex(
  { platform: 1, status: 1 },
  { name: 'idx_platform_status' }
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

db.users.createIndex(
  { parent_id: 1 },
  { name: 'idx_parent_id' }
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

db.backups.createIndex(
  { user_id: 1, status: 1 },
  { name: 'idx_backup_user_status' }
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

db.agents.createIndex(
  { 'labels.platform': 1, status: 1 },
  { name: 'idx_agent_platform_status' }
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

// Scripts 索引
db.scripts.createIndex(
  { user_id: 1, created_at: -1 },
  { name: 'idx_script_user' }
);

db.scripts.createIndex(
  { language: 1 },
  { name: 'idx_script_language' }
);

// Proxies 索引
db.proxies.createIndex(
  { user_id: 1, status: 1 },
  { name: 'idx_proxy_user_status' }
);

// Schedules 索引
db.schedules.createIndex(
  { user_id: 1, enabled: 1, next_run_at: 1 },
  { name: 'idx_schedule_user_next' }
);

// Device Groups 索引
db.device_groups.createIndex(
  { user_id: 1, parent_id: 1 },
  { name: 'idx_group_user_parent' }
);

// Plans 索引
db.plans.createIndex(
  { plan_id: 1 },
  { unique: true, name: 'idx_plan_id_unique' }
);

db.plans.createIndex(
  { type: 1, active: 1 },
  { name: 'idx_plan_type_active' }
);

// App Categories 索引
db.app_categories.createIndex(
  { sort: 1 },
  { name: 'idx_category_sort' }
);

// Recordings 索引
db.recordings.createIndex(
  { device_id: 1, created_at: -1 },
  { name: 'idx_recording_device' }
);

db.recordings.createIndex(
  { user_id: 1, status: 1 },
  { name: 'idx_recording_user_status' }
);

// API Keys 索引
db.api_keys.createIndex(
  { user_id: 1, status: 1 },
  { name: 'idx_apikey_user_status' }
);

db.api_keys.createIndex(
  { key_id: 1 },
  { unique: true, name: 'idx_apikey_id_unique' }
);

print('Indexes created successfully');

// ==================== 套餐初始化 ====================

var plans = [
  {
    _id: ObjectId("000000000000000000000100"),
    plan_id: "trial",
    name: "试用套餐",
    name_en: "Trial",
    type: "trial",
    price: 0,
    currency: "CNY",
    duration_days: 7,
    quota: {
      max_devices: 1,
      max_running_devices: 1,
      max_backups: 2,
      max_backup_storage_gb: 2,
      max_daily_backups: 2,
      max_proxies: 0,
      max_scripts: 1,
      max_team_members: 0,
      max_concurrent_tasks: 1
    },
    features: ["basic_streaming", "basic_automation"],
    is_trial: true,
    active: true,
    sort: 1,
    created_at: new Date(),
    updated_at: new Date()
  },
  {
    _id: ObjectId("000000000000000000000101"),
    plan_id: "personal",
    name: "个人版",
    name_en: "Personal",
    type: "subscription",
    price: 99,
    currency: "CNY",
    duration_days: 30,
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
    features: ["hd_streaming", "automation", "backup", "proxy"],
    is_trial: false,
    active: true,
    sort: 2,
    created_at: new Date(),
    updated_at: new Date()
  },
  {
    _id: ObjectId("000000000000000000000102"),
    plan_id: "professional",
    name: "专业版",
    name_en: "Professional",
    type: "subscription",
    price: 299,
    currency: "CNY",
    duration_days: 30,
    quota: {
      max_devices: 20,
      max_running_devices: 10,
      max_backups: 100,
      max_backup_storage_gb: 200,
      max_daily_backups: 30,
      max_proxies: 20,
      max_scripts: 50,
      max_team_members: 5,
      max_concurrent_tasks: 10
    },
    features: ["hd_streaming", "automation", "backup", "proxy", "batch_control", "api_access"],
    is_trial: false,
    active: true,
    sort: 3,
    created_at: new Date(),
    updated_at: new Date()
  },
  {
    _id: ObjectId("000000000000000000000103"),
    plan_id: "enterprise",
    name: "企业版",
    name_en: "Enterprise",
    type: "subscription",
    price: 999,
    currency: "CNY",
    duration_days: 30,
    quota: {
      max_devices: 100,
      max_running_devices: 30,
      max_backups: 500,
      max_backup_storage_gb: 1000,
      max_daily_backups: 100,
      max_proxies: 100,
      max_scripts: 200,
      max_team_members: 50,
      max_concurrent_tasks: 30
    },
    features: ["hd_streaming", "automation", "backup", "proxy", "batch_control", "api_access",
               "priority_support", "custom_scripts", "dedicated_agent"],
    is_trial: false,
    active: true,
    sort: 4,
    created_at: new Date(),
    updated_at: new Date()
  },
  {
    _id: ObjectId("000000000000000000000104"),
    plan_id: "reseller",
    name: "代理版",
    name_en: "Reseller",
    type: "subscription",
    price: 2999,
    currency: "CNY",
    duration_days: 30,
    quota: {
      max_devices: 500,
      max_running_devices: 100,
      max_backups: 2000,
      max_backup_storage_gb: 5000,
      max_daily_backups: 500,
      max_proxies: 500,
      max_scripts: 500,
      max_team_members: 0,
      max_concurrent_tasks: 100
    },
    features: ["hd_streaming", "automation", "backup", "proxy", "batch_control", "api_access",
               "priority_support", "custom_scripts", "dedicated_agent", "reseller_panel", "white_label"],
    is_trial: false,
    active: true,
    sort: 5,
    created_at: new Date(),
    updated_at: new Date()
  }
];

plans.forEach(function(plan) {
  var existing = db.plans.findOne({ plan_id: plan.plan_id });
  if (!existing) {
    db.plans.insertOne(plan);
    print('Created plan: ' + plan.plan_id + ' (' + plan.name + ')');
  } else {
    print('Plan already exists: ' + plan.plan_id);
  }
});

// ==================== 默认用户创建 ====================
// 注意: 密码使用 bcrypt 哈希，成本因子 10
// Admin@123 -> $2a$10$N9qo8uLOickgx2ZMRZoMyeIjZRGdjGj/n3.rsQ5pPjZ5yVlWK5WAe

var defaultUsers = [
  {
    _id: ObjectId("000000000000000000000001"),
    user_id: "U00000001",
    username: "admin",
    email: "admin@cloudphone.local",
    phone: "13800000001",
    password: "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZRGdjGj/n3.rsQ5pPjZ5yVlWK5WAe", // Admin@123
    role: "super_admin",
    status: "active",
    email_verified: true,
    two_fa_enabled: false,
    parent_id: ObjectId("000000000000000000000000"),
    quota: {
      max_devices: 999,
      max_running_devices: 999,
      max_backups: 9999,
      max_backup_storage_gb: 9999,
      max_daily_backups: 999,
      max_proxies: 999,
      max_scripts: 999,
      max_team_members: 999,
      max_concurrent_tasks: 999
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
      company: "CloudPhone",
      referrer_id: ""
    },
    notification_settings: {
      email_enabled: true,
      push_enabled: true,
      device_notify: true,
      billing_notify: true,
      security_notify: true
    },
    created_at: new Date(),
    updated_at: new Date()
  },
  {
    _id: ObjectId("000000000000000000000002"),
    user_id: "U00000002",
    username: "operator",
    email: "operator@cloudphone.local",
    phone: "13800000002",
    password: "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZRGdjGj/n3.rsQ5pPjZ5yVlWK5WAe", // Admin@123
    role: "admin",
    status: "active",
    email_verified: true,
    two_fa_enabled: false,
    parent_id: ObjectId("000000000000000000000001"),
    quota: {
      max_devices: 50,
      max_running_devices: 20,
      max_backups: 200,
      max_backup_storage_gb: 500,
      max_daily_backups: 50,
      max_proxies: 20,
      max_scripts: 50,
      max_team_members: 10,
      max_concurrent_tasks: 20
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
      minutes: 10000,
      total_purchased: 10000,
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
    notification_settings: {
      email_enabled: true,
      push_enabled: true,
      device_notify: true,
      billing_notify: true,
      security_notify: true
    },
    created_at: new Date(),
    updated_at: new Date()
  },
  {
    _id: ObjectId("000000000000000000000003"),
    user_id: "U00000003",
    username: "user",
    email: "user@cloudphone.local",
    phone: "13800000003",
    password: "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZRGdjGj/n3.rsQ5pPjZ5yVlWK5WAe", // Admin@123
    role: "user",
    status: "active",
    email_verified: true,
    two_fa_enabled: false,
    parent_id: ObjectId("000000000000000000000001"),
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
      minutes: 500,
      total_purchased: 500,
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
    notification_settings: {
      email_enabled: true,
      push_enabled: true,
      device_notify: true,
      billing_notify: true,
      security_notify: true
    },
    created_at: new Date(),
    updated_at: new Date()
  },
  {
    _id: ObjectId("000000000000000000000004"),
    user_id: "U00000004",
    username: "trial",
    email: "trial@cloudphone.local",
    phone: "13800000004",
    password: "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZRGdjGj/n3.rsQ5pPjZ5yVlWK5WAe", // Admin@123
    role: "trial",
    status: "active",
    email_verified: true,
    two_fa_enabled: false,
    parent_id: ObjectId("000000000000000000000001"),
    quota: {
      max_devices: 1,
      max_running_devices: 1,
      max_backups: 2,
      max_backup_storage_gb: 2,
      max_daily_backups: 2,
      max_proxies: 0,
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
    notification_settings: {
      email_enabled: true,
      push_enabled: true,
      device_notify: true,
      billing_notify: true,
      security_notify: true
    },
    created_at: new Date(),
    updated_at: new Date()
  }
];

defaultUsers.forEach(function(user) {
  var existing = db.users.findOne({ email: user.email });
  if (!existing) {
    db.users.insertOne(user);
    print('Created user: ' + user.username + ' (' + user.email + ')');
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
      platform: "android",
      region: "default",
      priority: "normal"
    },
    resources: {
      cpu_percent: 0,
      memory_percent: 0,
      disk_percent: 0
    },
    capabilities: ["stream", "input", "screenshot", "backup", "automation"],
    last_heartbeat: null,
    created_at: new Date(),
    updated_at: new Date()
  }
];

defaultAgents.forEach(function(agent) {
  var existing = db.agents.findOne({ agent_id: agent.agent_id });
  if (!existing) {
    db.agents.insertOne(agent);
    print('Created agent: ' + agent.agent_id + ' (platform: ' + agent.labels.platform + ')');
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

// ==================== 默认设备组创建 ====================

var defaultGroups = [
  {
    _id: ObjectId("000000000000000000000020"),
    name: "默认分组",
    description: "系统默认设备分组",
    user_id: null,
    parent_id: null,
    is_default: true,
    device_count: 0,
    created_at: new Date(),
    updated_at: new Date()
  }
];

defaultGroups.forEach(function(group) {
  var existing = db.device_groups.findOne({ _id: group._id });
  if (!existing) {
    db.device_groups.insertOne(group);
    print('Created device group: ' + group.name);
  } else {
    print('Device group already exists: ' + group.name);
  }
});

// ==================== 示例脚本创建 ====================

var exampleScripts = [
  {
    _id: ObjectId("000000000000000000000030"),
    user_id: ObjectId("000000000000000000000001"), // admin
    name: "示例：点击脚本",
    description: "演示如何在屏幕上进行点击操作",
    language: "airtest",
    content: `# Airtest 点击示例
from airtest.core.api import *

# 点击屏幕中心
touch((540, 960))

# 点击某个元素（通过图像识别）
# touch(Template(r"template.png"))

# 带有时长点击
touch((540, 960), duration=2)

# 连续点击
for i in range(5):
    touch((100 + i * 100, 200))
    sleep(1)
`,
    is_template: true,
    created_at: new Date(),
    updated_at: new Date()
  },
  {
    _id: ObjectId("000000000000000000000031"),
    user_id: ObjectId("000000000000000000000001"), // admin
    name: "示例：滑动脚本",
    description: "演示如何在屏幕上进行滑动操作",
    language: "airtest",
    content: `# Airtest 滑动示例
from airtest.core.api import *

# 向上滑动（垂直滚动）
swipe((540, 1500), (540, 500))

# 向下滑动
swipe((540, 500), (540, 1500))

# 向左滑动（水平翻页）
swipe((900, 960), (200, 960))

# 带有持续时间的滑动
swipe((540, 1500), (540, 500), duration=1.0)

# 曲线滑动
swipe((100, 500), (500, 1000), (900, 500))
`,
    is_template: true,
    created_at: new Date(),
    updated_at: new Date()
  },
  {
    _id: ObjectId("000000000000000000000032"),
    user_id: ObjectId("000000000000000000000001"), // admin
    name: "示例：文本输入",
    description: "演示如何输入文本",
    language: "airtest",
    content: `# Airtest 文本输入示例
from airtest.core.api import *

# 点击输入框（假设位置）
touch((540, 800))

# 等待输入框获得焦点
sleep(0.5)

# 输入文本
text("Hello CloudPhone!")

# 输入带空格的文本
text("This is a test message")

# 输入中文（需要输入法支持）
text("云手机测试")
`,
    is_template: true,
    created_at: new Date(),
    updated_at: new Date()
  },
  {
    _id: ObjectId("000000000000000000000033"),
    user_id: ObjectId("000000000000000000000001"), // admin
    name: "示例：等待与断言",
    description: "演示如何等待元素出现和进行断言",
    language: "airtest",
    content: `# Airtest 等待与断言示例
from airtest.core.api import *

# 等待某个图片出现
# wait(Template(r"target.png"), timeout=20)

# 等待固定时间
sleep(3)

# 断言图片存在
# assert_exists(Template(r"expected.png"), "找到预期图片")

# 断言图片不存在
# assert_not_exists(Template(r"unexpected.png"), "不应出现的图片")

# 断言两个值相等
assert_equal(1 + 1, 2, "1+1应该等于2")
`,
    is_template: true,
    created_at: new Date(),
    updated_at: new Date()
  }
];

exampleScripts.forEach(function(script) {
  var existing = db.scripts.findOne({ _id: script._id });
  if (!existing) {
    db.scripts.insertOne(script);
    print('Created script: ' + script.name);
  } else {
    print('Script already exists: ' + script.name);
  }
});

// ==================== 应用分类创建 ====================

var appCategories = [
  { _id: ObjectId("000000000000000000000040"), name: "社交", name_en: "Social", icon: "👥", sort: 1 },
  { _id: ObjectId("000000000000000000000041"), name: "工具", name_en: "Tools", icon: "🔧", sort: 2 },
  { _id: ObjectId("000000000000000000000042"), name: "游戏", name_en: "Games", icon: "🎮", sort: 3 },
  { _id: ObjectId("000000000000000000000043"), name: "购物", name_en: "Shopping", icon: "🛒", sort: 4 },
  { _id: ObjectId("000000000000000000000044"), name: "娱乐", name_en: "Entertainment", icon: "🎬", sort: 5 },
  { _id: ObjectId("000000000000000000000045"), name: "金融", name_en: "Finance", icon: "💰", sort: 6 },
  { _id: ObjectId("000000000000000000000046"), name: "教育", name_en: "Education", icon: "📚", sort: 7 },
  { _id: ObjectId("000000000000000000000047"), name: "其他", name_en: "Other", icon: "📦", sort: 99 }
];

appCategories.forEach(function(category) {
  var existing = db.app_categories.findOne({ _id: category._id });
  if (!existing) {
    db.app_categories.insertOne(category);
    print('Created app category: ' + category.name);
  } else {
    print('App category already exists: ' + category.name);
  }
});

// ==================== 系统设置初始化 ====================

var systemSettings = {
  _id: ObjectId("000000000000000000000050"),
  setting_id: "system",
  // 基础配置
  site_name: "CloudPhone",
  site_url: "",
  admin_email: "admin@cloudphone.local",

  // 注册配置
  registration_enabled: true,
  registration_requires_verification: true,
  default_role: "trial",

  // 试用配置
  trial_duration_days: 7,
  trial_balance_minutes: 30,

  // 计费配置
  billing_enabled: true,
  currency: "CNY",
  price_per_minute: 0.1,  // 每分钟 0.1 元

  // 存储配置
  max_upload_size_mb: 100,
  allowed_file_types: ["apk", "ipa", "zip", "jpg", "png"],

  // 安全配置
  session_timeout_minutes: 1440,  // 24 小时
  max_login_attempts: 5,
  login_lockout_minutes: 15,
  two_fa_enabled: false,

  // 流媒体配置
  stream_fps: 30,
  stream_quality: 80,
  stream_bitrate: 4000000,  // 4 Mbps

  // 设备配置
  device_startup_timeout_seconds: 60,
  device_shutdown_timeout_seconds: 30,
  device_heartbeat_interval_seconds: 10,

  created_at: new Date(),
  updated_at: new Date()
};

var existingSettings = db.system_settings.findOne({ setting_id: "system" });
if (!existingSettings) {
  db.system_settings.insertOne(systemSettings);
  print('Created system settings');
} else {
  print('System settings already exist');
}

// ==================== 完成 ====================

print('');
print('========================================');
print('CloudPhone MongoDB initialization completed');
print('========================================');
print('');
print('Default users (password: Admin@123):');
print('  - admin@cloudphone.local (super_admin)');
print('  - operator@cloudphone.local (admin)');
print('  - user@cloudphone.local (user)');
print('  - trial@cloudphone.local (trial)');
print('');
print('Plans created:');
print('  - trial: 试用套餐 (免费)');
print('  - personal: 个人版 (¥99/月)');
print('  - professional: 专业版 (¥299/月)');
print('  - enterprise: 企业版 (¥999/月)');
print('  - reseller: 代理版 (¥2999/月)');
print('');
print('Default agents:');
print('  - agent-001 (platform: android)');
print('');
print('Example scripts: 4 templates');
print('App categories: 8 categories');
print('');
print('IMPORTANT: Please change default passwords in production!');
print('========================================');
