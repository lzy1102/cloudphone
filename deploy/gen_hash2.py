import bcrypt
pw = "Shenlan@123".encode()
h = bcrypt.hashpw(pw, bcrypt.gensalt())
print(h.decode())
