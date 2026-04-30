// 测试 bcrypt hash 是否匹配 "password"
db = db.getSiblingDB('cloudphone');

// 使用 Python 生成的正确 bcrypt hash for "password"
// python3 -c "import bcrypt; print(bcrypt.hashpw(b'password', bcrypt.gensalt()).decode())"
var correctHash = '$2b$12$EixZaYVK1fsbw1ZfbX3OXePaWxn96p36WQoeG6Lruj3vjPGga31lW';

print('更新为正确的 bcrypt hash...');

var users = ['admin', 'operator', 'reseller', 'enterprise', 'user', 'trial'];
users.forEach(function(username) {
  var result = db.users.updateOne(
    { username: username },
    { $set: { password: correctHash } }
  );
  if (result.matchedCount > 0) {
    print('已更新: ' + username);
  }
});

print('完成！密码: password');
