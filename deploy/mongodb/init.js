// CloudPhone MongoDB 初始化脚本
// 创建默认用户、套餐、脚本模板等种子数据

// 切换到 cloudphone 数据库
db = db.getSiblingDB('cloudphone');

// ==================== 创建索引 ====================
db.users.createIndex({ "username": 1 }, { unique: true });
db.users.createIndex({ "email": 1 }, { unique: true });
db.users.createIndex({ "phone": 1 }, { sparse: true });
db.users.createIndex({ "role": 1 });
db.users.createIndex({ "parent_id": 1 });
db.users.createIndex({ "status": 1 });
db.users.createIndex({ "created_at": 1 });

db.devices.createIndex({ "device_id": 1 }, { unique: true });
db.devices.createIndex({ "user_id": 1 });
db.devices.createIndex({ "agent_id": 1 });
db.devices.createIndex({ "status": 1 });
db.devices.createIndex({ "user_id": 1, "status": 1 });

db.agents.createIndex({ "agent_id": 1 }, { unique: true });
db.agents.createIndex({ "status": 1 });
db.agents.createIndex({ "platform": 1 });

db.sessions.createIndex({ "device_id": 1 });
db.sessions.createIndex({ "user_id": 1 });
db.sessions.createIndex({ "expires_at": 1 }, { expireAfterSeconds: 0 });
// 注意：旧版这里有 session_key 唯一索引，已删除——sessions 现在存流会话
// （无 session_key 字段），该唯一索引会导致 upsert 报 E11000，消费端 Nak
// 无限重投打满 Mongo，见 event-processor handleStreamEvent。
// 流会话（event-processor 落库，供周期计费与计费页查询）
db.sessions.createIndex({ "session_id": 1 }, { unique: true });
db.sessions.createIndex({ "status": 1 });
db.sessions.createIndex({ "user_id": 1, "started_at": -1 });

// 账本（api-gateway balance_transactions，用户账单/用量统计）
db.balance_transactions.createIndex({ "user_id": 1, "created_at": -1 });
// 落账审计（event-processor billing_transactions，event_id 幂等唯一）
db.billing_transactions.createIndex({ "event_id": 1 }, { unique: true });
db.billing_transactions.createIndex({ "user_id": 1, "created_at": -1 });

// 文件库 / 代理 / 通知 / API Key / 录制（均按 user_id 查询）
db.file_library.createIndex({ "user_id": 1, "created_at": -1 });
db.proxies.createIndex({ "user_id": 1 });
db.notifications.createIndex({ "user_id": 1, "created_at": -1 });
db.api_keys.createIndex({ "user_id": 1 });
db.recordings.createIndex({ "device_id": 1, "created_at": -1 });
db.audit_logs.createIndex({ "user_id": 1, "created_at": -1 });

db.backups.createIndex({ "backup_id": 1 }, { unique: true });
db.backups.createIndex({ "user_id": 1 });
db.backups.createIndex({ "device_id": 1 });
db.backups.createIndex({ "user_id": 1, "status": 1 });

db.scripts.createIndex({ "script_id": 1 }, { unique: true });
db.scripts.createIndex({ "user_id": 1 });
db.scripts.createIndex({ "category": 1 });
db.scripts.createIndex({ "is_public": 1 });

db.plans.createIndex({ "plan_id": 1 }, { unique: true });
db.plans.createIndex({ "name": 1 });

// ==================== 密码哈希函数 ====================
// 使用 bcrypt cost=10 的预计算哈希
// Admin@123 -> $2a$10$zyXz9p8d3ivfNLm7tNzKN.xKCdqnNDDWM.gDadqZYxi.wTLHpKv/S
// Operator@123 -> $2a$10$rQX5vF8Yk2Z7qH3wN9mP.eYfG4hJ6kL8nB0pR2tV4xW6yZ8aBcDeF
// Reseller@123 -> $2a$10$aBcDeFgHiJkLmNoPqRsTu.VwXyZ0123456789AbCdEfGhIjKlMnOp
// Enterprise@123 -> $2a$10$eFgHiJkLmNoPqRsTuVwXy.Z0123456789AbCdEfGhIjKlMnOpQr
// User@123 -> $2a$10$qRsTuVwXyZ0123456789A.cDeFgHiJkLmNoPqRsTuVwXyZ012345678
// Trial@123 -> $2a$10$uVwXyZ0123456789AbCdE.fGhIjKlMnOpQrRsTuVwXyZ0123456789

// ==================== 创建默认用户 ====================
var now = new Date();
var users = [
    // super_admin - 超级管理员
    {
        _id: ObjectId(),
        username: "admin",
        email: "admin@cloudphone.local",
        phone: "13800000001",
        password: "$2b$10$NrVjZNTwflCoNzwf1s5DVezZWVHd4WGs2doLR0BgD1sxxz6OzLoZK", // Admin@123
        role: "super_admin",
        status: "active",
        email_verified: true,
        two_fa_enabled: false,
        parent_id: "000000000000000000000000",
        quota: {
            max_devices: 999,
            max_running_devices: 999,
            max_backups: 999,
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
            company: "CloudPhone"
        },
        created_at: now,
        updated_at: now
    },
    // admin - 运营管理员
    {
        _id: ObjectId(),
        username: "operator",
        email: "operator@cloudphone.local",
        phone: "13800000002",
        password: "$2b$10$Vy3ymIhbdcV2gVRQebk8aO9dlZA2wrBeIOa8OHqyOfvQAg3wauQX.", // Operator@123
        role: "admin",
        status: "active",
        email_verified: true,
        two_fa_enabled: false,
        parent_id: "000000000000000000000000",
        quota: {
            max_devices: 100,
            max_running_devices: 50,
            max_backups: 200,
            max_backup_storage_gb: 500,
            max_daily_backups: 50,
            max_proxies: 50,
            max_scripts: 100,
            max_team_members: 50,
            max_concurrent_tasks: 50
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
            company: "CloudPhone"
        },
        created_at: now,
        updated_at: now
    },
    // reseller - 代理商
    {
        _id: ObjectId(),
        username: "reseller",
        email: "reseller@cloudphone.local",
        phone: "13800000003",
        password: "$2b$10$VFcRKOjym.TP1Di25e8TuOnnV9Epf5qw2u0/0iL6bj59/.VLt4emW", // Reseller@123
        role: "reseller",
        status: "active",
        email_verified: true,
        two_fa_enabled: false,
        parent_id: "000000000000000000000000",
        quota: {
            max_devices: 500,
            max_running_devices: 200,
            max_backups: 1000,
            max_backup_storage_gb: 2000,
            max_daily_backups: 200,
            max_proxies: 100,
            max_scripts: 200,
            max_team_members: 100,
            max_concurrent_tasks: 100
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
            minutes: 50000,
            total_purchased: 50000,
            total_used: 0,
            total_gifted: 0,
            total_gifted_out: 0
        },
        profile: {
            avatar: "",
            nickname: "代理商",
            company: "Reseller Inc"
        },
        created_at: now,
        updated_at: now
    },
    // enterprise - 企业用户
    {
        _id: ObjectId(),
        username: "enterprise",
        email: "enterprise@cloudphone.local",
        phone: "13800000004",
        password: "$2b$10$uR8QdxPX.bdfrEv.kNYnze4PdKWJAjfIp.SFnpQIs47YB.06tjpFu", // Enterprise@123
        role: "enterprise",
        status: "active",
        email_verified: true,
        two_fa_enabled: false,
        parent_id: "000000000000000000000000",
        quota: {
            max_devices: 50,
            max_running_devices: 20,
            max_backups: 100,
            max_backup_storage_gb: 500,
            max_daily_backups: 50,
            max_proxies: 20,
            max_scripts: 50,
            max_team_members: 20,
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
            minutes: 20000,
            total_purchased: 20000,
            total_used: 0,
            total_gifted: 0,
            total_gifted_out: 0
        },
        profile: {
            avatar: "",
            nickname: "企业用户",
            company: "Enterprise Corp"
        },
        created_at: now,
        updated_at: now
    },
    // user - 普通用户
    {
        _id: ObjectId(),
        username: "user",
        email: "user@cloudphone.local",
        phone: "13800000005",
        password: "$2b$10$03M9Pu/oSoe0s4Ai.OvtHuD6jYVvSM389Wxg36MLWLDdfGKGl3o22", // User@123
        role: "user",
        status: "active",
        email_verified: true,
        two_fa_enabled: false,
        parent_id: "000000000000000000000000",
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
            minutes: 1000,
            total_purchased: 1000,
            total_used: 0,
            total_gifted: 0,
            total_gifted_out: 0
        },
        profile: {
            avatar: "",
            nickname: "普通用户",
            company: ""
        },
        created_at: now,
        updated_at: now
    },
    // trial - 试用用户
    {
        _id: ObjectId(),
        username: "trial",
        email: "trial@cloudphone.local",
        phone: "13800000006",
        password: "$2b$10$A4sIoqs1YZ40WY30NQjrheTDHBYZ6yXKzvtIw8cP37hQJs8hbIBKu", // Trial@123
        role: "trial",
        status: "active",
        email_verified: true,
        two_fa_enabled: false,
        parent_id: "000000000000000000000000",
        quota: {
            max_devices: 1,
            max_running_devices: 1,
            max_backups: 3,
            max_backup_storage_gb: 5,
            max_daily_backups: 3,
            max_proxies: 1,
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
            minutes: 60,
            total_purchased: 60,
            total_used: 0,
            total_gifted: 60,
            total_gifted_out: 0
        },
        profile: {
            avatar: "",
            nickname: "试用用户",
            company: ""
        },
        created_at: now,
        updated_at: now
    }
];

// 插入用户（如果不存在）
users.forEach(function(user) {
    var existing = db.users.findOne({ $or: [{ username: user.username }, { email: user.email }] });
    if (!existing) {
        db.users.insertOne(user);
    }
});

// ==================== 创建套餐 ====================
var plans = [
    {
        plan_id: "trial",
        name: "试用套餐",
        description: "免费体验7天",
        price: 0,
        currency: "CNY",
        duration_days: 7,
        features: {
            max_devices: 1,
            max_running_devices: 1,
            max_backups: 3,
            max_backup_storage_gb: 5,
            max_proxies: 1,
            max_scripts: 3
        },
        included_minutes: 60,
        is_active: true,
        is_public: true,
        created_at: now,
        updated_at: now
    },
    {
        plan_id: "personal",
        name: "个人版",
        description: "适合个人用户",
        price: 99,
        currency: "CNY",
        duration_days: 30,
        features: {
            max_devices: 3,
            max_running_devices: 2,
            max_backups: 10,
            max_backup_storage_gb: 20,
            max_proxies: 3,
            max_scripts: 10
        },
        included_minutes: 500,
        is_active: true,
        is_public: true,
        created_at: now,
        updated_at: now
    },
    {
        plan_id: "professional",
        name: "专业版",
        description: "适合专业用户",
        price: 299,
        currency: "CNY",
        duration_days: 30,
        features: {
            max_devices: 10,
            max_running_devices: 5,
            max_backups: 50,
            max_backup_storage_gb: 100,
            max_proxies: 10,
            max_scripts: 50
        },
        included_minutes: 2000,
        is_active: true,
        is_public: true,
        created_at: now,
        updated_at: now
    },
    {
        plan_id: "enterprise",
        name: "企业版",
        description: "适合企业用户",
        price: 999,
        currency: "CNY",
        duration_days: 30,
        features: {
            max_devices: 50,
            max_running_devices: 20,
            max_backups: 200,
            max_backup_storage_gb: 500,
            max_proxies: 20,
            max_scripts: 100
        },
        included_minutes: 10000,
        is_active: true,
        is_public: true,
        created_at: now,
        updated_at: now
    },
    {
        plan_id: "reseller",
        name: "代理版",
        description: "适合代理商",
        price: 2999,
        currency: "CNY",
        duration_days: 30,
        features: {
            max_devices: 500,
            max_running_devices: 200,
            max_backups: 1000,
            max_backup_storage_gb: 2000,
            max_proxies: 100,
            max_scripts: 200
        },
        included_minutes: 50000,
        is_active: true,
        is_public: true,
        created_at: now,
        updated_at: now
    }
];

plans.forEach(function(plan) {
    var existing = db.plans.findOne({ plan_id: plan.plan_id });
    if (!existing) {
        db.plans.insertOne(plan);
    }
});

// ==================== 创建脚本模板 ====================
var scripts = [
    {
        script_id: "template_click",
        name: "点击模板",
        description: "基础点击操作脚本",
        category: "basic",
        code: "// 点击坐标\nawait device.tap(500, 500);\n// 等待1秒\nawait device.wait(1000);",
        is_public: true,
        is_template: true,
        user_id: "system",
        created_at: now,
        updated_at: now
    },
    {
        script_id: "template_swipe",
        name: "滑动模板",
        description: "基础滑动操作脚本",
        category: "basic",
        code: "// 向上滑动\nawait device.swipe(500, 1500, 500, 500, 300);\n// 等待1秒\nawait device.wait(1000);",
        is_public: true,
        is_template: true,
        user_id: "system",
        created_at: now,
        updated_at: now
    },
    {
        script_id: "template_input",
        name: "输入模板",
        description: "文本输入脚本",
        category: "basic",
        code: "// 点击输入框\nawait device.tap(500, 800);\n// 输入文本\nawait device.input('Hello CloudPhone!');",
        is_public: true,
        is_template: true,
        user_id: "system",
        created_at: now,
        updated_at: now
    },
    {
        script_id: "template_loop",
        name: "循环模板",
        description: "循环执行脚本",
        category: "advanced",
        code: "// 循环10次\nfor (let i = 0; i < 10; i++) {\n    await device.tap(500, 500);\n    await device.wait(2000);\n    await device.swipe(500, 1500, 500, 500, 300);\n    await device.wait(1000);\n}",
        is_public: true,
        is_template: true,
        user_id: "system",
        created_at: now,
        updated_at: now
    }
];

scripts.forEach(function(script) {
    var existing = db.scripts.findOne({ script_id: script.script_id });
    if (!existing) {
        db.scripts.insertOne(script);
    }
});

// ==================== 创建应用分类 ====================
var categories = [
    { id: "social", name: "社交", icon: "social", sort_order: 1 },
    { id: "game", name: "游戏", icon: "game", sort_order: 2 },
    { id: "tools", name: "工具", icon: "tools", sort_order: 3 },
    { id: "media", name: "媒体", icon: "media", sort_order: 4 },
    { id: "finance", name: "金融", icon: "finance", sort_order: 5 },
    { id: "shopping", name: "购物", icon: "shopping", sort_order: 6 },
    { id: "education", name: "教育", icon: "education", sort_order: 7 },
    { id: "other", name: "其他", icon: "other", sort_order: 99 }
];

db.app_categories.drop();
db.app_categories.insertMany(categories);

// ==================== 创建系统设置 ====================
var settings = [
    { key: "system.name", value: "CloudPhone", description: "系统名称" },
    { key: "system.version", value: "1.0.0", description: "系统版本" },
    { key: "system.timezone", value: "Asia/Shanghai", description: "系统时区" },
    { key: "session.default_duration", value: "3600", description: "默认会话时长(秒)" },
    { key: "session.max_duration", value: "86400", description: "最大会话时长(秒)" },
    { key: "device.default_cpu", value: "2", description: "默认CPU核心数" },
    { key: "device.default_memory", value: "2048", description: "默认内存(MB)" },
    { key: "device.default_storage", value: "8192", description: "默认存储(MB)" },
    { key: "stream.default_fps", value: "30", description: "默认帧率" },
    { key: "stream.default_quality", value: "80", description: "默认画质" }
];

settings.forEach(function(setting) {
    var existing = db.settings.findOne({ key: setting.key });
    if (!existing) {
        db.settings.insertOne({
            key: setting.key,
            value: setting.value,
            description: setting.description,
            created_at: now,
            updated_at: now
        });
    }
});

// ==================== 打印完成信息 ====================
print('');
print('========================================');
print('CloudPhone MongoDB initialization completed');
print('========================================');
print('');
print('Default users (username | password | role | balance):');
print('  admin      | Admin@123      | super_admin | 999999 min');
print('  operator   | Operator@123   | admin       | 10000 min');
print('  reseller   | Reseller@123   | reseller    | 50000 min');
print('  enterprise | Enterprise@123 | enterprise  | 20000 min');
print('  user       | User@123       | user        | 1000 min');
print('  trial      | Trial@123      | trial       | 60 min (1h)');
print('');
print('Plans: trial, personal, professional, enterprise, reseller');
print('Scripts: 4 templates');
print('Categories: 8 categories');
print('');
print('========================================');
print('IMPORTANT: Change default passwords in production!');
print('========================================');
print('');
