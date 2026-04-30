// 详细检查密码存储情况
db = db.getSiblingDB('cloudphone');

print('=== 检查用户密码详情 ===');

var users = ['admin', 'user', 'trial'];
users.forEach(function(username) {
  var u = db.users.findOne({ username: username });
  if (u) {
    print('\n用户: ' + username);
    print('  _id: ' + u._id);
    print('  email: ' + u.email);
    print('  password: ' + u.password);
    print('  password长度: ' + u.password.length);
    print('  password前缀: ' + u.password.substring(0, 15));
  } else {
    print('未找到: ' + username);
  }
});
