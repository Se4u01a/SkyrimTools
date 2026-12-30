"""Name the functions at RVAs of a DLL from its .pdb (dbghelp). python pdbsym.py <dll> <rva hex>..."""
import ctypes
import ctypes.wintypes as wt
import os
import sys


def main(argv=None):
    args = list(sys.argv[1:] if argv is None else argv)
    if not args or args[0] in ("-h", "--help") or len(args) < 2:
        print(__doc__.strip())
        return 0 if args and args[0] in ("-h", "--help") else 2
    if not hasattr(ctypes, "WinDLL"):
        print("pdbsym: Windows only (requires dbghelp.dll)", file=sys.stderr)
        return 1

    dbg = ctypes.WinDLL("dbghelp")

    class SYMBOL_INFOW(ctypes.Structure):
        _fields_ = [("SizeOfStruct", wt.ULONG), ("TypeIndex", wt.ULONG), ("Reserved", ctypes.c_ulonglong * 2),
                    ("Index", wt.ULONG), ("Size", wt.ULONG), ("ModBase", ctypes.c_ulonglong), ("Flags", wt.ULONG),
                    ("Value", ctypes.c_ulonglong), ("Address", ctypes.c_ulonglong), ("Register", wt.ULONG),
                    ("Scope", wt.ULONG), ("Tag", wt.ULONG), ("NameLen", wt.ULONG), ("MaxNameLen", wt.ULONG),
                    ("Name", wt.WCHAR * 1024)]

    class IMAGEHLP_LINEW64(ctypes.Structure):
        _fields_ = [("SizeOfStruct", wt.DWORD), ("Key", ctypes.c_void_p), ("LineNumber", wt.DWORD),
                    ("FileName", wt.LPWSTR), ("Address", ctypes.c_ulonglong)]

    # dbghelp checks SizeOfStruct against sizeof(SYMBOL_INFOW) with a one-char Name, padded to 8 (= 88 on x64).
    symbol_info_size = (SYMBOL_INFOW.Name.offset + ctypes.sizeof(wt.WCHAR) + 7) & ~7

    dll = os.path.abspath(args[0])
    h = wt.HANDLE(0x1234)
    dbg.SymSetOptions(0x2 | 0x10)  # undname, load lines; no SYMOPT_DEFERRED_LOADS
    if not dbg.SymInitializeW(h, ctypes.c_wchar_p(os.path.dirname(dll)), False):
        print("pdbsym: SymInitializeW failed for %s" % dll, file=sys.stderr)
        return 1
    try:
        base = 0x10000000
        dbg.SymLoadModuleExW.restype = ctypes.c_ulonglong
        got = dbg.SymLoadModuleExW(h, None, ctypes.c_wchar_p(dll), None, ctypes.c_ulonglong(base), 0, None, 0)
        if not got:
            print("pdbsym: failed to load symbols for %s" % dll, file=sys.stderr)
            return 1
        print("loaded at", hex(got))
        for a in args[1:]:
            try:
                addr = base + int(a, 16)
            except ValueError:
                print("pdbsym: invalid hex RVA %r" % a, file=sys.stderr)
                return 2
            s = SYMBOL_INFOW()
            s.SizeOfStruct = symbol_info_size
            s.MaxNameLen = 1024
            disp = ctypes.c_ulonglong()
            if dbg.SymFromAddrW(h, ctypes.c_ulonglong(addr), ctypes.byref(disp), ctypes.byref(s)):
                line = IMAGEHLP_LINEW64()
                line.SizeOfStruct = ctypes.sizeof(line)
                d2 = wt.DWORD()
                where = ""
                if dbg.SymGetLineFromAddrW64(h, ctypes.c_ulonglong(addr), ctypes.byref(d2), ctypes.byref(line)):
                    where = " %s:%d" % (line.FileName, line.LineNumber)
                print("+%s  %s+0x%X%s" % (a, s.Name, disp.value, where))
            else:
                print("+%s  ?" % a)
    finally:
        dbg.SymCleanup(h)
    return 0


if __name__ == "__main__":
    sys.exit(main())
