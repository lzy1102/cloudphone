db.users.updateOne(
  {email: 'admin@cloudphone.local'},
  {$set: {password: '$2b$10$Ddv84mP8nZmqmYyOQGW7iejxh5k6hTAWPD9..RgotFav4HM5LGWFq'}}
);
db.users.updateOne(
  {email: 'trial@cloudphone.local'},
  {$set: {password: '$2b$10$Zep.2sWNh32ewsbtleuSU.krlz/8sFIE9Q/xQ6Hjv2Mrpx0VW6Hj.'}}
);
print('Updated admin and trial user passwords');
