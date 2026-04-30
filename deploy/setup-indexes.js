// MongoDB 索引规划与创建脚本
// 根据代码中的查询模式创建合适的索引

db = db.getSiblingDB('cloudphone');

print('========================================');
print('  CloudPhone MongoDB 索引创建');
print('========================================\n');

// ========== users 集合索引 ==========
print('【users 集合】');

// email: 登录查询 (唯一)
try {
  db.users.createIndex({ email: 1 }, { unique: true, name: 'idx_users_email' });
  print('  + idx_users_email (email, unique) - 登录查询');
} catch(e) {
  print('  ~ idx_users_email 已存在或跳过: ' + e.message);
}

// username: 用户名查找 (唯一)
try {
  db.users.createIndex({ username: 1 }, { unique: true, name: 'idx_users_username' });
  print('  + idx_users_username (username, unique) - 用户名查找');
} catch(e) {
  print('  ~ idx_users_username 已存在或跳过: ' + e.message);
}

// role + created_at: 用户列表按角色筛选并排序
try {
  db.users.createIndex({ role: 1, created_at: -1 }, { name: 'idx_users_role_created' });
  print('  + idx_users_role_created (role, created_at) - 用户列表筛选排序');
} catch(e) {
  print('  ~ idx_users_role_created 已存在或跳过: ' + e.message);
}

// status: 用户状态筛选
try {
  db.users.createIndex({ status: 1 }, { name: 'idx_users_status' });
  print('  + idx_users_status (status) - 按状态筛选用户');
} catch(e) {
  print('  ~ idx_users_status 已存在或跳过: ' + e.message);
}

// email_verify_token: 邮箱验证
try {
  db.users.createIndex({ email_verify_token: 1 }, { sparse: true, name: 'idx_users_email_token' });
  print('  + idx_users_email_token (email_verify_token, sparse) - 邮箱验证');
} catch(e) {
  print('  ~ idx_users_email_token 已存在或跳过: ' + e.message);
}

// password_reset_token: 密码重置
try {
  db.users.createIndex({ password_reset_token: 1 }, { sparse: true, name: 'idx_users_reset_token' });
  print('  + idx_users_reset_token (password_reset_token, sparse) - 密码重置');
} catch(e) {
  print('  ~ idx_users_reset_token 已存在或跳过: ' + e.message);
}

// parent_id: 查找子用户
try {
  db.users.createIndex({ parent_id: 1 }, { sparse: true, name: 'idx_users_parent' });
  print('  + idx_users_parent (parent_id, sparse) - 子用户查询');
} catch(e) {
  print('  ~ idx_users_parent 已存在或跳过: ' + e.message);
}


// ========== devices 集合索引 ==========
print('\n【devices 集合】');

// user_id: 查找用户的所有设备
try {
  db.devices.createIndex({ user_id: 1 }, { name: 'idx_devices_user' });
  print('  + idx_devices_user (user_id) - 用户设备列表');
} catch(e) {
  print('  ~ idx_devices_user 已存在或跳过: ' + e.message);
}

// user_id + status: 查找用户运行中的设备
try {
  db.devices.createIndex({ user_id: 1, status: 1 }, { name: 'idx_devices_user_status' });
  print('  + idx_devices_user_status (user_id, status) - 运行中设备查询');
} catch(e) {
  print('  ~ idx_devices_user_status 已存在或跳过: ' + e.message);
}

// device_id: 字符串设备ID查找 (唯一)
try {
  db.devices.createIndex({ device_id: 1 }, { unique: true, name: 'idx_devices_device_id' });
  print('  + idx_devices_device_id (device_id, unique) - 设备ID查找');
} catch(e) {
  print('  ~ idx_devices_device_id 已存在或跳过: ' + e.message);
}

// user_id + device_id: 组合查询
try {
  db.devices.createIndex({ user_id: 1, device_id: 1 }, { name: 'idx_devices_user_device' });
  print('  + idx_devices_user_device (user_id, device_id) - 用户下设备查找');
} catch(e) {
  print('  ~ idx_devices_user_device 已存在或跳过: ' + e.message);
}

// status: 按状态筛选设备
try {
  db.devices.createIndex({ status: 1 }, { name: 'idx_devices_status' });
  print('  + idx_devices_status (status) - 设备状态筛选');
} catch(e) {
  print('  ~ idx_devices_status 已存在或跳过: ' + e.message);
}

// group_id: 分组查询
try {
  db.devices.createIndex({ group_id: 1 }, { sparse: true, name: 'idx_devices_group' });
  print('  + idx_devices_group (group_id, sparse) - 分组设备查询');
} catch(e) {
  print('  ~ idx_devices_group 已存在或跳过: ' + e.message);
}

// agent_url: Agent 查询
try {
  db.devices.createIndex({ agent_url: 1 }, { sparse: true, name: 'idx_devices_agent' });
  print('  + idx_devices_agent (agent_url, sparse) - Agent关联查询');
} catch(e) {
  print('  ~ idx_devices_agent 已存在或跳过: ' + e.message);
}

// created_at: 时间排序
try {
  db.devices.createIndex({ created_at: -1 }, { name: 'idx_devices_created' });
  print('  + idx_devices_created (created_at) - 设备时间排序');
} catch(e) {
  print('  ~ idx_devices_created 已存在或跳过: ' + e.message);
}


// ========== device_groups 集合索引 ==========
print('\n【device_groups 集合】');

// user_id: 用户分组查询
try {
  db.device_groups.createIndex({ user_id: 1 }, { name: 'idx_groups_user' });
  print('  + idx_groups_user (user_id) - 用户分组查询');
} catch(e) {
  print('  ~ idx_groups_user 已存在或跳过: ' + e.message);
}


// ========== file_library 集合索引 ==========
print('\n【file_library 集合】');

// user_id: 用户文件查询
try {
  db.file_library.createIndex({ user_id: 1 }, { name: 'idx_files_user' });
  print('  + idx_files_user (user_id) - 用户文件列表');
} catch(e) {
  print('  ~ idx_files_user 已存在或跳过: ' + e.message);
}

// user_id + created_at: 文件列表排序
try {
  db.file_library.createIndex({ user_id: 1, created_at: -1 }, { name: 'idx_files_user_created' });
  print('  + idx_files_user_created (user_id, created_at) - 文件列表排序');
} catch(e) {
  print('  ~ idx_files_user_created 已存在或跳过: ' + e.message);
}

// file_name: 文件名搜索
try {
  db.file_library.createIndex({ file_name: 'text' }, { name: 'idx_files_name_text' });
  print('  + idx_files_name_text (file_name, text) - 文件名搜索');
} catch(e) {
  print('  ~ idx_files_name_text 已存在或跳过: ' + e.message);
}


// ========== agents 集合索引 ==========
print('\n【agents 集合】');

// agent_id: Agent标识查找 (唯一)
try {
  db.agents.createIndex({ agent_id: 1 }, { unique: true, name: 'idx_agents_agent_id' });
  print('  + idx_agents_agent_id (agent_id, unique) - Agent标识查找');
} catch(e) {
  print('  ~ idx_agents_agent_id 已存在或跳过: ' + e.message);
}

// status: Agent状态筛选
try {
  db.agents.createIndex({ status: 1 }, { name: 'idx_agents_status' });
  print('  + idx_agents_status (status) - Agent状态筛选');
} catch(e) {
  print('  ~ idx_agents_status 已存在或跳过: ' + e.message);
}


// ========== scripts 集合索引 ==========
print('\n【scripts 集合】');

// user_id: 用户脚本查询
try {
  db.scripts.createIndex({ user_id: 1 }, { name: 'idx_scripts_user' });
  print('  + idx_scripts_user (user_id) - 用户脚本列表');
} catch(e) {
  print('  ~ idx_scripts_user 已存在或跳过: ' + e.message);
}

// is_system: 系统脚本查询
try {
  db.scripts.createIndex({ is_system: 1 }, { name: 'idx_scripts_system' });
  print('  + idx_scripts_system (is_system) - 系统脚本查询');
} catch(e) {
  print('  ~ idx_scripts_system 已存在或跳过: ' + e.message);
}


// ========== tasks 集合索引 ==========
print('\n【tasks 集合】');

// user_id: 用户任务查询
try {
  db.tasks.createIndex({ user_id: 1 }, { name: 'idx_tasks_user' });
  print('  + idx_tasks_user (user_id) - 用户任务列表');
} catch(e) {
  print('  ~ idx_tasks_user 已存在或跳过: ' + e.message);
}

// device_id: 设备任务查询
try {
  db.tasks.createIndex({ device_id: 1 }, { name: 'idx_tasks_device' });
  print('  + idx_tasks_device (device_id) - 设备任务查询');
} catch(e) {
  print('  ~ idx_tasks_device 已存在或跳过: ' + e.message);
}

// status: 任务状态查询
try {
  db.tasks.createIndex({ status: 1 }, { name: 'idx_tasks_status' });
  print('  + idx_tasks_status (status) - 任务状态筛选');
} catch(e) {
  print('  ~ idx_tasks_status 已存在或跳过: ' + e.message);
}


// ========== schedules 集合索引 ==========
print('\n【schedules 集合】');

// user_id: 用户定时任务
try {
  db.schedules.createIndex({ user_id: 1 }, { name: 'idx_schedules_user' });
  print('  + idx_schedules_user (user_id) - 用户定时任务');
} catch(e) {
  print('  ~ idx_schedules_user 已存在或跳过: ' + e.message);
}

// enabled: 启用的定时任务
try {
  db.schedules.createIndex({ enabled: 1 }, { name: 'idx_schedules_enabled' });
  print('  + idx_schedules_enabled (enabled) - 启用的定时任务');
} catch(e) {
  print('  ~ idx_schedules_enabled 已存在或跳过: ' + e.message);
}

// device_id: 设备定时任务
try {
  db.schedules.createIndex({ device_id: 1 }, { name: 'idx_schedules_device' });
  print('  + idx_schedules_device (device_id) - 设备定时任务');
} catch(e) {
  print('  ~ idx_schedules_device 已存在或跳过: ' + e.message);
}


// ========== backups 集合索引 ==========
print('\n【backups 集合】');

// user_id: 用户备份查询
try {
  db.backups.createIndex({ user_id: 1 }, { name: 'idx_backups_user' });
  print('  + idx_backups_user (user_id) - 用户备份列表');
} catch(e) {
  print('  ~ idx_backups_user 已存在或跳过: ' + e.message);
}

// device_id: 设备备份查询
try {
  db.backups.createIndex({ device_id: 1 }, { name: 'idx_backups_device' });
  print('  + idx_backups_device (device_id) - 设备备份查询');
} catch(e) {
  print('  ~ idx_backups_device 已存在或跳过: ' + e.message);
}


// ========== proxies 集合索引 ==========
print('\n【proxies 集合】');

// user_id: 用户代理查询
try {
  db.proxies.createIndex({ user_id: 1 }, { name: 'idx_proxies_user' });
  print('  + idx_proxies_user (user_id) - 用户代理列表');
} catch(e) {
  print('  ~ idx_proxies_user 已存在或跳过: ' + e.message);
}


// ========== sessions 集合索引 ==========
print('\n【sessions 集合】');

// user_id: 用户会话查询
try {
  db.sessions.createIndex({ user_id: 1 }, { name: 'idx_sessions_user' });
  print('  + idx_sessions_user (user_id) - 用户会话查询');
} catch(e) {
  print('  ~ idx_sessions_user 已存在或跳过: ' + e.message);
}

// token: 会话Token查找
try {
  db.sessions.createIndex({ token: 1 }, { unique: true, name: 'idx_sessions_token' });
  print('  + idx_sessions_token (token, unique) - 会话验证');
} catch(e) {
  print('  ~ idx_sessions_token 已存在或跳过: ' + e.message);
}

// expires_at: 过期清理
try {
  db.sessions.createIndex({ expires_at: 1 }, { expireAfterSeconds: 0, name: 'idx_sessions_expire' });
  print('  + idx_sessions_expire (expires_at, TTL) - 自动过期清理');
} catch(e) {
  print('  ~ idx_sessions_expire 已存在或跳过: ' + e.message);
}


// ========== 索引统计 ==========
print('\n========================================');
print('  索引创建完成！');
print('========================================\n');

print('各集合索引数量:');
db.getCollectionNames().forEach(function(col) {
  var stats = db[col].stats();
  print('  ' + col + ': ' + stats.nindexes + ' 个索引');
});
