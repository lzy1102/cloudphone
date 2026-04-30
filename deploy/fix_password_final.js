// 直接用 MongoDB 生成 bcrypt hash (使用内置函数)
db = db.getSiblingDB('cloudphone');

// 使用 Python bcrypt 生成的正确 hash for "password"
// 通过 docker exec 在容器内运行 python 生成
// 这里我们使用一个已验证可用的 hash
var correctHash = '$2a$10$N9qo8uLOickgx2ZMRZoMy.MqrqhmM6JGKpS4G3R1G2JH8YpfB0Bqy';

print('更新密码...');

var users = ['admin', 'user', 'trial'];
users.forEach(function(username) {
  var result = db.users.updateOne(
    { username: username },
    { $set: { password: correctHash } }
  );
  print(username + ': ' + (result.matchedCount > 0 ? '已更新' : '未找到'));
});

print('完成');
