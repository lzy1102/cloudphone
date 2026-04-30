// 清理用户：只保留 admin, user, trial，删除其他用户
// 并将被删除用户的设备转移给 admin

db = db.getSiblingDB('cloudphone');

print('=== 清理前用户列表 ===');
db.users.find({}, { username: 1, role: 1, _id: 1 }).forEach(function(u) {
  print(u.username + ' | ' + u.role + ' | ' + u._id);
});

// 获取要保留的用户ID
var adminUser = db.users.findOne({ username: 'admin' });
var userUser = db.users.findOne({ username: 'user' });
var trialUser = db.users.findOne({ username: 'trial' });

if (!adminUser || !userUser || !trialUser) {
  print('错误：缺少必要的用户');
  quit(1);
}

print('\n保留用户:');
print('admin: ' + adminUser._id);
print('user: ' + userUser._id);
print('trial: ' + trialUser._id);

// 将被删除用户的设备转移给 admin
var keepIds = [adminUser._id, userUser._id, trialUser._id];

print('\n=== 设备归属清理 ===');
var movedCount = db.devices.updateMany(
  { user_id: { $nin: keepIds } },
  { $set: { user_id: adminUser._id } }
);
print('转移给 admin 的设备数: ' + movedCount.modifiedCount);

// 删除多余用户
print('\n=== 删除多余用户 ===');
var deleteResult = db.users.deleteMany(
  { _id: { $nin: keepIds } }
);
print('删除用户数: ' + deleteResult.deletedCount);

print('\n=== 清理后用户列表 ===');
db.users.find({}, { username: 1, role: 1, _id: 1 }).forEach(function(u) {
  print(u.username + ' | ' + u.role);
});

print('\n=== 清理后设备列表 ===');
db.devices.find({}, { name: 1, device_id: 1, user_id: 1 }).forEach(function(d) {
  var owner = db.users.findOne({ _id: d.user_id });
  print((d.name || d.device_id) + ' -> ' + (owner ? owner.username : '未知'));
});

print('\n清理完成！');
