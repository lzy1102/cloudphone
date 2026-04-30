// 生成正确的 bcrypt hash 并更新密码
// 使用 MongoDB 的 JavaScript 无法直接计算 bcrypt
// 所以我们先用一个已知的 bcrypt hash: password 的 hash

db = db.getSiblingDB('cloudphone');

// password 的 bcrypt hash (cost=10)
var passwordHash = '$2a$10$N9qo8uLOickgx2ZMRZoMy.MqrqhmM6JGKpS4G3R1G2JH8YpfB0Bqy';

print('=== 更新所有用户密码为 "password" ===');

var users = ['admin', 'operator', 'reseller', 'enterprise', 'user', 'trial'];
users.forEach(function(username) {
  var result = db.users.updateOne(
    { username: username },
    { $set: { password: passwordHash } }
  );
  if (result.matchedCount > 0) {
    print('已更新: ' + username);
  } else {
    print('未找到: ' + username);
  }
});

print('\n密码更新完成！');
print('新密码: password');
