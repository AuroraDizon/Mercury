# Packs the drawn sizes into mercury.ico
import struct
S = [16, 20, 24, 32, 40, 48, 64, 128, 256]; D = [open(f"/tmp/ico/{s}.png", "rb").read() for s in S]
out, off = struct.pack("<HHH", 0, 1, len(S)), 6 + 16 * len(S)
for s, d in zip(S, D): out += struct.pack("<BBBBHHII", s % 256, s % 256, 0, 0, 1, 32, len(d), off); off += len(d)
open("mercury.ico", "wb").write(out + b"".join(D))
