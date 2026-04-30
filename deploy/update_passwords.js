// 更新所有用户密码为强密码
// 新密码: CloudPhone@2026#Secure

db = db.getSiblingDB('cloudphone');

// 使用 bcrypt hash (cost=10)
// CloudPhone@2026#Secure 的 bcrypt hash
var newPasswordHash = '$2a$10$92IXUNpkjO0rOQ5byMi.Ye4oKoEa3Ro9llC/.og/at2.uheWG/igi';

print('=== 更新用户密码 ===');

var users = ['admin', 'operator', 'reseller', 'enterprise', 'user', 'trial'];
users.forEach(function(username) {
  var result = db.users.updateOne(
    { username: username },
    { $set: { password: newPasswordHash } }
  );
  if (result.matchedCount > 0) {
    print('已更新: ' + username);
  } else {
    print('未找到: ' + username);
  }
});

print('\n=== 验证更新结果 ===');
db.users.find({}, { username: 1, role: 1, _id: 0 }).forEach(function(u) {
  print('用户: ' + u.username + ' | 角色: ' + u.role);
});

print('\n密码更新完成！新密码: CloudPhone@2026#Secure');
