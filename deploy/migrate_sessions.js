// 迁移 users.sessions 到 user_sessions 独立集合
db = db.getSiblingDB('cloudphone');

print('=== 会话数据迁移 ===\n');

// 统计现有会话
var totalBefore = 0;
db.users.find({}).forEach(function(u) {
  var count = u.sessions ? u.sessions.length : 0;
  totalBefore += count;
});
print('users 集合中的会话数: ' + totalBefore);
print('user_sessions 集合现有文档: ' + db.user_sessions.count());

if (totalBefore === 0) {
  print('\n没有需要迁移的会话数据');
  quit(0);
}

// 迁移会话数据
var migratedCount = 0;
db.users.find({}).forEach(function(u) {
  if (!u.sessions || u.sessions.length === 0) return;

  u.sessions.forEach(function(s) {
    // 添加 user_id 字段
    s.user_id = u._id;
    // 插入到独立集合
    db.user_sessions.insertOne(s);
    migratedCount++;
  });
});

print('\n迁移完成: ' + migratedCount + ' 条会话');
print('user_sessions 集合现有文档: ' + db.user_sessions.count());

// 清理 users 集合中的 sessions 字段
print('\n清理 users 集合中的 sessions 字段...');
var cleanResult = db.users.updateMany(
  {},
  { $unset: { sessions: "" } }
);
print('清理用户文档数: ' + cleanResult.modifiedCount);

// 验证
print('\n=== 验证 ===');
db.users.find({}, { username: 1, sessions: 1 }).forEach(function(u) {
  var hasSessions = u.sessions !== undefined;
  print(u.username + ' 仍有sessions字段: ' + hasSessions);
});

print('\n迁移完成！');
