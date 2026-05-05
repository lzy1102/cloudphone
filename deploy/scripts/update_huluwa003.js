db.users.updateOne(
  {email: 'huluwa003@cloudphone.local'},
  {$set: {password: 'Shenlan@123'}}
);
print('huluwa003 password updated');
