// 更新用户信息并转移设备归属
db = db.getSiblingDB('cloudphone');

var newPasswordHash = '$2b$12$r.sYZ4jhgz1dONKEe1dIOelWJG7.RAhkJZCuDrD/Qmx/Er9TYyLGi';

print('=== 更新前状态 ===');
var oldUser = db.users.findOne({ username: 'user' });
if (oldUser) {
  print('用户: ' + oldUser.username + ' | 邮箱: ' + oldUser.email);
} else {
  print('未找到用户: user');
  quit(1);
}

// 1. 更新用户信息
var updateResult = db.users.updateOne(
  { username: 'user' },
  {
    $set: {
      username: 'huluwa003',
      email: 'huluwa003@cloudphone.local',
      password: newPasswordHash,
      updated_at: new Date()
    }
  }
);
print('\n用户更新: ' + (updateResult.modifiedCount > 0 ? '成功' : '失败'));

// 2. 获取更新后的用户ID
var newUser = db.users.findOne({ username: 'huluwa003' });
if (!newUser) {
  print('更新后用户未找到');
  quit(1);
}
print('新用户信息: ' + newUser.username + ' | ' + newUser.email);

// 3. 将所有设备归属给 huluwa003
var deviceResult = db.devices.updateMany(
  {},
  { $set: { user_id: newUser._id } }
);
print('设备归属更新: ' + deviceResult.modifiedCount + ' 台设备');

print('\n=== 更新后状态 ===');
print('用户列表:');
db.users.find({}, { username: 1, email: 1, role: 1, _id: 0 }).forEach(function(u) {
  print('  ' + u.username + ' | ' + u.email + ' | ' + u.role);
});

print('\n设备归属:');
db.devices.find({}, { name: 1, device_id: 1, user_id: 1 }).forEach(function(d) {
  var owner = db.users.findOne({ _id: d.user_id });
  print('  ' + (d.name || d.device_id) + ' -> ' + (owner ? owner.username : '未知'));
});

print('\n更新完成！');
print('新账号: huluwa003@cloudphone.local');
print('新密码: Shenlan@123');
