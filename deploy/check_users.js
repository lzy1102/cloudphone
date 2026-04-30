// 查询用户和设备信息

db = db.getSiblingDB('cloudphone');

print('=== 用户列表 ===');
db.users.find({}, {
  username: 1,
  email: 1,
  role: 1,
  password: 1,
  user_id: 1,
  _id: 1
}).forEach(function(u) {
  var pwdLen = u.password ? u.password.length : 0;
  var isWeak = pwdLen < 60;
  print('用户: ' + u.username + ' | 角色: ' + u.role + ' | 邮箱: ' + (u.email || 'N/A') + ' | 密码长度: ' + pwdLen + ' | 弱密码: ' + isWeak);
});

print('\n=== 设备列表 ===');
var deviceCount = db.devices.count();
print('设备总数: ' + deviceCount);

if (deviceCount > 0) {
  db.devices.find({}, {
    device_id: 1,
    name: 1,
    user_id: 1,
    status: 1,
    _id: 1
  }).forEach(function(d) {
    var owner = db.users.findOne({ _id: d.user_id });
    var ownerName = owner ? owner.username : '未知';
    print('设备: ' + (d.name || d.device_id) + ' | 状态: ' + (d.status || 'N/A') + ' | 归属用户: ' + ownerName + ' | user_id: ' + (d.user_id || 'N/A'));
  });
} else {
  print('暂无设备数据');
}

print('\n=== 用户设备关联统计 ===');
db.users.find({}, { username: 1, _id: 1 }).forEach(function(u) {
  var count = db.devices.count({ user_id: u._id });
  print(u.username + ': ' + count + ' 台设备');
});
