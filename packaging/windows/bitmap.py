"""Turns a PNG into the 24-bit BMP that NSIS can show: bitmap.py in.png out.bmp"""
import struct
import subprocess
import sys
import tempfile

source, target = sys.argv[1:]
with tempfile.NamedTemporaryFile(suffix=".bmp") as middle:
    subprocess.run(["sips", "-s", "format", "bmp", source, "--out", middle.name], check=True, stdout=subprocess.DEVNULL)
    data = open(middle.name, "rb").read()

start, = struct.unpack_from("<I", data, 10)
width, height, _, depth = struct.unpack_from("<iiHH", data, 18)
step, stride = depth // 8, (width * depth // 8 + 3) & ~3
rows = [data[start + y * stride:start + (y + 1) * stride] for y in range(abs(height))]
if height < 0:
    rows.reverse()  # stored top first; plain bitmaps go bottom first
body = b""
for row in rows:
    line = b"".join(row[x * step:x * step + 3] for x in range(width))
    body += line + b"\0" * (-len(line) % 4)
with open(target, "wb") as out:
    out.write(struct.pack("<2sIHHI", b"BM", 54 + len(body), 0, 0, 54))
    out.write(struct.pack("<IiiHHIIiiII", 40, width, abs(height), 1, 24, 0, len(body), 5669, 5669, 0, 0))
    out.write(body)
