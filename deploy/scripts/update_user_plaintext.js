db.users.updateOne(
  {email: 'admin@cloudphone.local'},
  {$set: {password: 'LrmVU1MAt30HIR6WXL20'}}
);
db.users.updateOne(
  {email: 'trial@cloudphone.local'},
  {$set: {password: 'iOOG8GVAo2mkFAPHow07'}}
);
print('User passwords updated to plaintext');
