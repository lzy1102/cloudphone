// 验证密码是否正确 - 使用 bcrypt compare
db = db.getSiblingDB('cloudphone');

var user = db.users.findOne({ username: 'user' });
if (user) {
  print('用户: ' + user.username);
  print('密码hash: ' + user.password);
  print('密码hash长度: ' + user.password.length);
} else {
  print('未找到用户');
}
