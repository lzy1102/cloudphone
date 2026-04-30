// 使用 agent 容器生成的正确 bcrypt hash
db = db.getSiblingDB('cloudphone');

// python3 生成的 bcrypt hash for "password"
var correctHash = '$2b$12$XkuNdV9sRPKjsKpSxrtQbeRHV9U4X8..NOWyM1hZMRbCz4yXLcaEq';

print('更新密码为正确的 bcrypt hash...');

var users = ['admin', 'user', 'trial'];
users.forEach(function(username) {
  var result = db.users.updateOne(
    { username: username },
    { $set: { password: correctHash } }
  );
  print(username + ': ' + (result.matchedCount > 0 ? '已更新' : '未找到'));
});

print('完成！密码: password');
