"""Rewrites an .ico so that every size below 256 is a plain bitmap, as Windows' own tools do.
python3 tools/icofix.py mercury.ico   (then tools/winres.py)"""
import io, struct, sys
from PIL import Image

path = sys.argv[1]
b = open(path, "rb").read()
out = []
for i in range(struct.unpack_from("<H", b, 4)[0]):
    size, at = struct.unpack_from("<II", b, 6 + 16 * i + 8)
    d = b[at:at + size]
    if d[:4] != b"\x89PNG":
        w = b[6 + 16 * i] or 256
        out.append((w, d))
        continue
    m = Image.open(io.BytesIO(d)).convert("RGBA")
    w, h = m.size
    if w < 256:
        px = m.transpose(Image.FLIP_TOP_BOTTOM)
        row = (w + 31) // 32 * 4
        mask = b"".join(bytes(sum((px.getpixel((x + k, y))[3] == 0) << (7 - k) for k in range(8) if x + k < w)
                              for x in range(0, w, 8)).ljust(row, b"\0") for y in range(h))
        d = struct.pack("<IiiHHIIiiII", 40, w, 2 * h, 1, 32, 0, w * h * 4 + len(mask), 0, 0, 0, 0) + px.tobytes("raw", "BGRA") + mask
    out.append((w, d))
at, head, body = 6 + 16 * len(out), b"", b""
for w, d in out:
    head += struct.pack("<BBBBHHII", w % 256, w % 256, 0, 0, 1, 32, len(d), at + len(body))
    body += d
open(path, "wb").write(struct.pack("<HHH", 0, 1, len(out)) + head + body)
