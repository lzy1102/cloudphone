// MongoDB 常用查询脚本
// 用法: docker exec mongodb mongo -u admin -p cloudphone123 --authenticationDatabase admin cloudphone /tmp/db-query.js
// 或进入 shell 后 load("/tmp/db-query.js")

db = db.getSiblingDB('cloudphone');

print('\n========================================');
print('  CloudPhone 数据库快速查询');
print('========================================\n');

// 1. 用户统计
print('【用户统计】');
var userCount = db.users.count();
print('用户总数: ' + userCount);

db.users.find({}, { username: 1, role: 1, email: 1, _id: 0 }).forEach(function(u) {
  print('  - ' + u.username + ' (' + u.role + ') ' + u.email);
});

// 2. 设备统计
print('\n【设备统计】');
var deviceCount = db.devices.count();
print('设备总数: ' + deviceCount);

db.devices.find({}, { device_id: 1, name: 1, status: 1, user_id: 1 }).forEach(function(d) {
  var owner = db.users.findOne({ _id: d.user_id });
  var ownerName = owner ? owner.username : '未知';
  print('  - ' + (d.name || d.device_id) + ' [' + (d.status || 'N/A') + '] 归属: ' + ownerName);
});

// 3. 文件库统计
print('\n【文件库统计】');
try {
  var fileCount = db.file_library.count();
  print('文件总数: ' + fileCount);
} catch(e) {
  print('文件库集合不存在或为空');
}

// 4. 会话统计
print('\n【会话统计】');
try {
  var sessionCount = db.sessions.count();
  print('会话总数: ' + sessionCount);
} catch(e) {
  print('会话集合不存在或为空');
}

// 5. 按角色统计用户
print('\n【按角色统计用户】');
db.users.aggregate([
  { $group: { _id: '$role', count: { $sum: 1 } } }
]).forEach(function(r) {
  print('  ' + r._id + ': ' + r.count + ' 人');
});

// 6. 按状态统计设备
print('\n【按状态统计设备】');
try {
  db.devices.aggregate([
    { $group: { _id: '$status', count: { $sum: 1 } } }
  ]).forEach(function(r) {
    print('  ' + r._id + ': ' + r.count + ' 台');
  });
} catch(e) {
  print('  无设备状态数据');
}

print('\n========================================');
print('查询完成！');
print('========================================\n');
