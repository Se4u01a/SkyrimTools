"""Does a TTF/OTF font map the given code points? Minimal cmap reader (formats 4 and 12).

python font_has.py <font> [hex codepoints...]   (default: Cyrillic U+0410, U+044F, U+0401)
"""
import struct
import sys

MAX_CODEPOINTS_IN_RANGE = 0x110000


def _ranges(path):
    with open(path, "rb") as f:
        data = f.read()
    if len(data) < 12:
        raise ValueError("font file too small")
    num_tables = struct.unpack_from(">H", data, 4)[0]
    if 12 + 16 * num_tables > len(data):
        raise ValueError("truncated font table directory")
    cmap = None
    for i in range(num_tables):
        tag, _, offset, _ = struct.unpack_from(">4sIII", data, 12 + 16 * i)
        if tag == b"cmap":
            cmap = offset
            break
    if cmap is None or cmap + 4 > len(data):
        return []
    ranges = []
    n = struct.unpack_from(">H", data, cmap + 2)[0]
    if cmap + 4 + 8 * n > len(data):
        raise ValueError("truncated cmap encoding records")
    for i in range(n):
        _, _, sub = struct.unpack_from(">HHI", data, cmap + 4 + 8 * i)
        t = cmap + sub
        if t + 2 > len(data):
            continue
        fmt = struct.unpack_from(">H", data, t)[0]
        if fmt == 4 and t + 16 <= len(data):
            segx2 = struct.unpack_from(">H", data, t + 6)[0]
            if segx2 % 2 or t + 16 + 2 * segx2 > len(data):
                continue
            ends = struct.unpack_from(f">{segx2 // 2}H", data, t + 14)
            starts = struct.unpack_from(f">{segx2 // 2}H", data, t + 16 + segx2)
            for s, e in zip(starts, ends):
                if s != 0xFFFF and s <= e:
                    ranges.append((s, e))
        elif fmt == 12 and t + 16 <= len(data):
            groups = struct.unpack_from(">I", data, t + 12)[0]
            if t + 16 + 12 * groups > len(data):
                continue
            for g in range(groups):
                s, e, _ = struct.unpack_from(">III", data, t + 16 + 12 * g)
                if s <= e <= MAX_CODEPOINTS_IN_RANGE:
                    ranges.append((s, e))
    return ranges


def codepoints(path):
    """Return sorted disjoint ranges checkable via containment (for legacy callers, expands small fonts)."""
    ranges = _ranges(path)
    out = set()
    for s, e in ranges:
        if len(out) + (e - s + 1) > MAX_CODEPOINTS_IN_RANGE:
            break
        out.update(range(s, e + 1))
    return out


def has_codepoints(path, wanted):
    ranges = _ranges(path)
    return {hex(c): any(s <= c <= e for s, e in ranges) for c in wanted}


if __name__ == "__main__":
    help_flag = "-h" in sys.argv[1:] or "--help" in sys.argv[1:]
    if help_flag or len(sys.argv) < 2:
        print(__doc__.strip())
        sys.exit(0 if help_flag else 2)
    try:
        want = [int(x, 16) for x in sys.argv[2:]] or [0x410, 0x44F, 0x401]
        print(sys.argv[1], has_codepoints(sys.argv[1], want))
    except (OSError, ValueError, struct.error) as exc:
        print("font_has: %s" % exc, file=sys.stderr)
        sys.exit(2)
