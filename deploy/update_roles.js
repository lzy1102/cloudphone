// 更新用户角色脚本 - 将废弃角色迁移到3个标准角色

db = db.getSiblingDB('cloudphone');

print('=== 更新前角色分布 ===');
db.users.aggregate([
  { $group: { _id: '$role', count: { $sum: 1 } } }
]).forEach(function(r) {
  print(r._id + ': ' + r.count);
});

// 1. super_admin -> admin
var r1 = db.users.updateMany(
  { role: 'super_admin' },
  { $set: { role: 'admin' } }
);
print('super_admin -> admin: ' + r1.modifiedCount);

// 2. operator -> admin (operator也是管理类角色)
var r2 = db.users.updateMany(
  { role: 'operator' },
  { $set: { role: 'admin' } }
);
print('operator -> admin: ' + r2.modifiedCount);

// 3. reseller -> user
var r3 = db.users.updateMany(
  { role: 'reseller' },
  { $set: { role: 'user' } }
);
print('reseller -> user: ' + r3.modifiedCount);

// 4. enterprise -> user
var r4 = db.users.updateMany(
  { role: 'enterprise' },
  { $set: { role: 'user' } }
);
print('enterprise -> user: ' + r4.modifiedCount);

// 5. finance/support/sales/auditor/vip -> user
var obsoleteRoles = ['finance', 'support', 'sales', 'auditor', 'vip'];
var r5 = db.users.updateMany(
  { role: { $in: obsoleteRoles } },
  { $set: { role: 'user' } }
);
print('其他废弃角色 -> user: ' + r5.modifiedCount);

print('=== 更新后角色分布 ===');
db.users.aggregate([
  { $group: { _id: '$role', count: { $sum: 1 } } }
]).forEach(function(r) {
  print(r._id + ': ' + r.count);
});

print('角色更新完成！');
