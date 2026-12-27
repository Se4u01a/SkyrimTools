"""Shared Mod Organizer 2 (MO2) layout and profile helpers for scripts under scripts/.

Standard library only. Reads SKYRIM_MO2_DIR / ModOrganizer.ini, resolves QSettings @ByteArray(...) values,
%BASE_DIR% tokens, and relative paths (portable MO2 instances), and returns enabled mods in priority order
(modlist.txt top line = highest priority). Never edits ModOrganizer.ini, modlist.txt, or plugins.txt.
"""
from __future__ import annotations

import os
import re
from pathlib import Path


def ini_value(text, key):
    """Read one key from INI text, unescaping MO2's QSettings @ByteArray(...) and doubled backslashes."""
    m = re.search(r"^\s*%s\s*=\s*(.*)$" % re.escape(key), text, re.M | re.I)
    if not m:
        return ""
    value = m.group(1).strip()
    value = re.sub(r"^@ByteArray\((.*)\)$", r"\1", value)
    return value.replace("\\\\", "\\").strip('"')


def mo2_dir(override=""):
    """Return the MO2 instance directory containing ModOrganizer.ini, or '' if not configured/missing."""
    d = override or os.environ.get("SKYRIM_MO2_DIR", "")
    if d and os.path.isfile(os.path.join(d, "ModOrganizer.ini")):
        return os.path.normpath(d)
    return ""


def mo2_settings(mo2):
    """Parse ModOrganizer.ini paths and selected_profile; handles relative paths and %BASE_DIR%."""
    ini_path = os.path.join(mo2, "ModOrganizer.ini")
    text = Path(ini_path).read_text(encoding="utf-8", errors="replace")
    base_raw = ini_value(text, "base_directory")
    base = os.path.normpath(os.path.join(mo2, base_raw)) if base_raw else os.path.normpath(mo2)

    def path_of(key, default):
        v = ini_value(text, key)
        if v:
            v = v.replace("%BASE_DIR%", base)
        else:
            v = os.path.join(base, default)
        return os.path.normpath(os.path.join(mo2, v))

    return {
        "text": text,
        "base": base,
        "mods": path_of("mod_directory", "mods"),
        "overwrite": path_of("overwrite_directory", "overwrite"),
        "profiles": path_of("profiles_directory", "profiles"),
        "profile": ini_value(text, "selected_profile"),
        "gamePath": ini_value(text, "gamePath"),
    }


def game_dir(mo2=""):
    """Resolve the Skyrim game folder: SKYRIM_GAME_DIR first, then gamePath from ModOrganizer.ini."""
    g = os.environ.get("SKYRIM_GAME_DIR", "")
    if g and os.path.isdir(g):
        return os.path.normpath(g)
    m = mo2_dir(mo2)
    if m:
        gp = mo2_settings(m)["gamePath"]
        if gp:
            resolved = os.path.normpath(os.path.join(m, gp))
            if os.path.isdir(resolved):
                return resolved
    return ""


def profile_dir(mo2, profile=None):
    """Return (<profiles>/<profile>, profile_name) for an MO2 instance."""
    s = mo2_settings(mo2)
    prof = profile or s["profile"]
    if not prof:
        return "", ""
    return os.path.join(s["profiles"], prof), prof


def enabled_mods(mo2, profile=None):
    """Return (settings, profile_name, [mod_dirs highest priority first]).

    Raises FileNotFoundError when the profile's modlist.txt does not exist.
    """
    s = mo2_settings(mo2)
    prof = profile or s["profile"]
    modlist = os.path.join(s["profiles"], prof, "modlist.txt")
    if not os.path.isfile(modlist):
        raise FileNotFoundError("no modlist.txt for profile %r: %s" % (prof, modlist))
    mods = []
    for raw in Path(modlist).read_text(encoding="utf-8-sig", errors="replace").splitlines():
        line = raw.rstrip("\r\n")
        if line.startswith("+") and not line.endswith("_separator"):
            mod_name = line[1:].strip()
            if mod_name:
                mods.append(os.path.join(s["mods"], mod_name))
    return s, prof, mods


def mo2_search_roots(mo2, profile=None):
    """Return [overwrite_dir, *enabled_mods] highest priority first (existing directories only)."""
    s, _prof, mods = enabled_mods(mo2, profile)
    roots = []
    overwrite = s["overwrite"]
    if overwrite and os.path.isdir(overwrite):
        roots.append(overwrite)
    roots.extend(m for m in mods if os.path.isdir(m))
    return roots
