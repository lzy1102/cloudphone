// 清理 users 表中的过期会话记录
db = db.getSiblingDB('cloudphone');

print('=== 会话清理 ===\n');

// 查看当前会话数量
var totalSessions = 0;
db.users.find({}, { username: 1, sessions: 1 }).forEach(function(u) {
  var count = u.sessions ? u.sessions.length : 0;
  totalSessions += count;
  print(u.username + ': ' + count + ' 条会话');
});
print('\n总会话数: ' + totalSessions);

// 清理过期会话（保留最近10条有效会话）
var now = new Date();
var removedCount = 0;

db.users.find({}).forEach(function(u) {
  if (!u.sessions || u.sessions.length === 0) return;

  // 过滤出未过期的会话
  var validSessions = [];
  u.sessions.forEach(function(s) {
    if (s.expires_at && s.expires_at > now) {
      validSessions.push(s);
    } else {
      removedCount++;
    }
  });

  // 只保留最近10条
  if (validSessions.length > 10) {
    removedCount += (validSessions.length - 10);
    validSessions.sort(function(a, b) {
      return b.created_at - a.created_at;
    });
    validSessions = validSessions.slice(0, 10);
  }

  // 更新用户文档
  db.users.updateOne(
    { _id: u._id },
    { $set: { sessions: validSessions } }
  );
});

print('\n清理完成！');
print('移除会话数: ' + removedCount);

// 查看清理后
var afterTotal = 0;
db.users.find({}, { username: 1, sessions: 1 }).forEach(function(u) {
  var count = u.sessions ? u.sessions.length : 0;
  afterTotal += count;
  print(u.username + ': ' + count + ' 条会话');
});
print('\n清理后总会话数: ' + afterTotal);
