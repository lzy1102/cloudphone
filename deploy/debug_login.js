// 调试登录问题
db = db.getSiblingDB('cloudphone');

var email = 'admin@cloudphone.local';
var user = db.users.findOne({ email: email });

print('查找邮箱: ' + email);
if (user) {
  print('找到用户: ' + user.username);
  print('密码hash: ' + user.password);
  print('密码hash前缀: ' + user.password.substring(0, 7));
} else {
  print('未找到用户');
}

// 也尝试用用户名查找
var user2 = db.users.findOne({ username: 'admin' });
if (user2) {
  print('\n用用户名查找:');
  print('邮箱: ' + user2.email);
  print('密码hash前缀: ' + user2.password.substring(0, 7));
}
