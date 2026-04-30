import bcrypt
pw = "password".encode()
h = bcrypt.hashpw(pw, bcrypt.gensalt())
print(h.decode())
