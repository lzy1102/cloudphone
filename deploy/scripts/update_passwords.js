db.users.updateOne(
  {email: 'admin@cloudphone.local'},
  {$set: {password: '$2b$10$T0l5wA2D0iWYZcSD/v9CpOBk6J3t2yfj8xu7wuYgOHCowR1.b8Miu'}}
);
db.users.updateOne(
  {email: 'trial@cloudphone.local'},
  {$set: {password: '$2b$10$KJSk0GWuWkaS3/r5SQ6l2O.Kxn8Jc/9YLsh/CYSIcVIBok3onir/W'}}
);
print('Updated admin and trial passwords');
