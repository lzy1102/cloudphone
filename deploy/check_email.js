// 检查用户邮箱
db = db.getSiblingDB('cloudphone');

print('=== 用户邮箱列表 ===');
db.users.find({}, { username: 1, email: 1, _id: 0 }).forEach(function(u) {
  print(u.username + ' -> ' + u.email);
});
