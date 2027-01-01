import base64
import os
import socket
import sys

PING = 9
PONG = 10
TEXT = 1
CLOSE = 8

host, port, cookie = sys.argv[1], int(sys.argv[2]), sys.stdin.readline().strip()
connection = socket.create_connection((host, port), timeout=60)
connection.sendall(
    (
        "GET /api/live HTTP/1.1\r\n"
        f"Host: {host}:{port}\r\n"
        f"Origin: http://{host}:{port}\r\n"
        f"Cookie: {cookie}\r\n"
        "Connection: Upgrade\r\n"
        "Upgrade: websocket\r\n"
        "Sec-WebSocket-Version: 13\r\n"
        f"Sec-WebSocket-Key: {base64.b64encode(os.urandom(16)).decode()}\r\n\r\n"
    ).encode()
)
stream = connection.makefile("rb")


def exactly(size):
    data = stream.read(size)
    if len(data) != size:
        sys.exit("the live channel ended")
    return data


print(stream.readline().decode().strip(), flush=True)
while stream.readline().strip():
    pass

while True:
    first, size = exactly(2)
    if size >= 126:
        size = int.from_bytes(exactly(2 if size == 126 else 8), "big")
    payload = exactly(size)
    kind = first & 15
    if kind == TEXT:
        print(payload.decode().strip(), flush=True)
    elif kind == PING:
        connection.sendall(bytes([128 | PONG, 128 | size, 0, 0, 0, 0]) + payload)
    elif kind == CLOSE:
        sys.exit(f"the live channel closed: {payload[2:].decode()}")
    else:
        sys.exit(f"the live channel sent a kind of message this check cannot read: {kind}")
