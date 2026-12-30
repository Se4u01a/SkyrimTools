"""Scan a Skyrim SE plugin for records whose data contains a byte pattern / reference a FormID.

python espscan.py plugin.esp text <substring>     records containing the ASCII/cp1251 string
python espscan.py plugin.esp ref <hexformid>      records containing the 4-byte formid
python espscan.py plugin.esp dump <hexformid>     subrecords of one record
"""
import struct
import sys
import zlib

MAX_DECOMPRESSED = 64 * 1024 * 1024


def _decompress(data):
    d = zlib.decompressobj()
    out = d.decompress(data, MAX_DECOMPRESSED + 1)
    if len(out) > MAX_DECOMPRESSED or not d.eof:
        raise ValueError("compressed record exceeds %d byte safety limit or is truncated" % MAX_DECOMPRESSED)
    return out


def records(buf):
    p = 0
    while p + 24 <= len(buf):
        typ = buf[p:p + 4]
        size = struct.unpack_from("<I", buf, p + 4)[0]
        if typ == b"GRUP":
            p += 24
            continue
        if p + 24 + size > len(buf):
            break
        flags, fid = struct.unpack_from("<II", buf, p + 8)
        data = buf[p + 24:p + 24 + size]
        if flags & 0x40000:
            data = _decompress(data[4:])
        yield typ.decode("latin1"), fid, data
        p += 24 + size


def subrecords(data):
    p, big = 0, None
    while p + 6 <= len(data):
        t = data[p:p + 4].decode("latin1")
        n = struct.unpack_from("<H", data, p + 4)[0]
        if t == "XXXX":
            if p + 10 > len(data):
                break
            big = struct.unpack_from("<I", data, p + 6)[0]
            p += 10
            continue
        if big is not None:
            n, big = big, None
        if p + 6 + n > len(data):
            break
        yield t, data[p + 6:p + 6 + n]
        p += 6 + n


def edid(data):
    for t, d in subrecords(data):
        if t == "EDID":
            return d.rstrip(b"\0").decode("cp1251", "replace")
    return ""


def main():
    help_flag = "-h" in sys.argv[1:] or "--help" in sys.argv[1:]
    if help_flag or len(sys.argv) < 4:
        print(__doc__.strip())
        sys.exit(0 if help_flag else 2)
    path, mode, arg = sys.argv[1:4]
    if mode not in ("text", "ref", "dump"):
        print("espscan: unknown mode %r (expected text|ref|dump)" % mode, file=sys.stderr)
        sys.exit(2)
    try:
        with open(path, "rb") as f:
            buf = f.read()
        if mode == "text":
            try:
                pat = arg.encode("cp1251")
            except UnicodeEncodeError as exc:
                print("espscan: query cannot be encoded as cp1251: %s" % exc, file=sys.stderr)
                sys.exit(2)
            for typ, fid, data in records(buf):
                if pat.lower() in data.lower():
                    print("%s %08X %s" % (typ, fid, edid(data)))
        elif mode == "ref":
            val = int(arg, 16)
            if not (0 <= val <= 0xFFFFFFFF):
                raise ValueError("FormID out of 32-bit range")
            pat = struct.pack("<I", val)
            for typ, fid, data in records(buf):
                if pat in data and fid != val:
                    print("%s %08X %s" % (typ, fid, edid(data)))
        elif mode == "dump":
            want = int(arg, 16)
            for typ, fid, data in records(buf):
                if fid == want:
                    print("%s %08X" % (typ, fid))
                    for t, d in subrecords(data):
                        txt = d.rstrip(b"\0")
                        s = txt.decode("cp1251", "replace") if txt and all(32 <= c < 256 for c in txt) else d.hex(" ")
                        print("  %s [%d] %s" % (t, len(d), s[:400]))
    except (OSError, ValueError, struct.error, zlib.error) as exc:
        print("espscan: %s" % exc, file=sys.stderr)
        sys.exit(2)


if __name__ == "__main__":
    main()
