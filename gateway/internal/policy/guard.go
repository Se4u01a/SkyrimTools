package policy

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var pathKeys = map[string]bool{
	"path":        true,
	"out_path":    true,
	"output_path": true,
	"outputpath":  true,
	"into":        true,
	"file":        true,
	"dir":         true,
	"directory":   true,
	"dest":        true,
	"target":      true,
	"source":      true,
	"input_path":  true,
}

var protectedFileNames = map[string]bool{
	"modorganizer.ini": true,
	"plugins.txt":      true,
	"modlist.txt":      true,
	"loadorder.txt":    true,
}

// GuardResult summarizes path safety checks and operational warnings for a call.
type GuardResult struct {
	DeniedReason string
	Targets      []string
	Warnings     []string
}

// CheckPaths validates tool arguments against traversal, protected control files,
// game Data, and existing MO2 mod folders (unless AllowInPlace is true).
func (c Config) CheckPaths(backendName, rawName string, meta Metadata, rawArgs json.RawMessage) GuardResult {
	var res GuardResult
	if len(rawArgs) == 0 || string(rawArgs) == "null" {
		return res
	}
	var obj any
	if json.Unmarshal(rawArgs, &obj) != nil {
		return res
	}

	// Operational warnings (non-blocking).
	if m, ok := obj.(map[string]any); ok {
		if strings.EqualFold(backendName, "ida") && strings.EqualFold(rawName, "idb_open") {
			inPath, _ := m["input_path"].(string)
			auto, hasAuto := m["run_auto_analysis"].(bool)
			if strings.HasSuffix(strings.ToLower(inPath), ".i64") && hasAuto && auto {
				res.Warnings = append(res.Warnings, "ida_idb_open called with run_auto_analysis=true on an existing .i64 database; set run_auto_analysis=false to preserve reversed data")
			}
		}
		if strings.EqualFold(backendName, "devbench") && strings.EqualFold(rawName, "console") {
			if capVal, ok := m["capture"].(bool); !ok || !capVal {
				res.Warnings = append(res.Warnings, "devbench console capture defaults to false on Skyrim; pass capture=true to receive command output")
			}
		}
	}

	isMutating := meta.Level == LevelSafeWrite || meta.Level == LevelDangerous || meta.Level == LevelConfirm
	if !isMutating {
		return res
	}

	var paths []string
	collectPaths(obj, "", &paths)
	seen := map[string]bool{}
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if !seen[p] {
			seen[p] = true
			res.Targets = append(res.Targets, p)
		}
		if reason := c.checkOnePath(p); reason != "" {
			res.DeniedReason = reason
			return res
		}
	}
	return res
}

func collectPaths(v any, key string, out *[]string) {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			collectPaths(val, strings.ToLower(k), out)
		}
	case []any:
		for _, item := range x {
			collectPaths(item, key, out)
		}
	case string:
		if pathKeys[key] {
			*out = append(*out, x)
		}
	}
}

func hasDotDot(p string) bool {
	normalized := strings.ReplaceAll(p, "\\", "/")
	for _, seg := range strings.Split(normalized, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

func isWithin(child, parent string) bool {
	cClean := strings.ToLower(filepath.Clean(strings.ReplaceAll(child, "\\", string(filepath.Separator))))
	pClean := strings.ToLower(filepath.Clean(strings.ReplaceAll(parent, "\\", string(filepath.Separator))))
	if cClean == pClean {
		return true
	}
	prefix := pClean
	if !strings.HasSuffix(prefix, string(filepath.Separator)) {
		prefix += string(filepath.Separator)
	}
	return strings.HasPrefix(cClean, prefix)
}

func baseName(p string) string {
	norm := strings.ReplaceAll(p, "\\", "/")
	norm = strings.TrimRight(norm, "/")
	if idx := strings.LastIndex(norm, "/"); idx >= 0 {
		return strings.ToLower(norm[idx+1:])
	}
	return strings.ToLower(norm)
}

func (c Config) checkOnePath(p string) string {
	if strings.ContainsRune(p, 0) {
		return fmt.Sprintf("invalid path containing NUL byte: %q", p)
	}
	if hasDotDot(p) {
		return fmt.Sprintf("path traversal ('..') is blocked on mutating operations: %q", p)
	}
	if protectedFileNames[baseName(p)] {
		return fmt.Sprintf("writing to protected MO2 control file %q is blocked by policy", baseName(p))
	}
	for _, prot := range c.ProtectedPaths {
		if prot != "" && isWithin(p, prot) {
			return fmt.Sprintf("path %q is inside protected directory %q", p, prot)
		}
	}
	if !c.AllowInPlace {
		if c.GameDir != "" {
			dataDir := filepath.Join(c.GameDir, "Data")
			if isWithin(p, dataDir) {
				return fmt.Sprintf("direct write into game Data folder %q is blocked (use a new MO2 mod folder)", dataDir)
			}
		}
		if c.Mo2Dir != "" {
			modsDir := filepath.Join(c.Mo2Dir, "mods")
			if isWithin(p, modsDir) && !strings.EqualFold(filepath.Clean(p), filepath.Clean(modsDir)) {
				rel, err := filepath.Rel(modsDir, p)
				if err == nil && rel != "." {
					first := strings.Split(filepath.ToSlash(rel), "/")[0]
					if first != "" && first != ".." {
						modFolder := filepath.Join(modsDir, first)
						if st, err := os.Stat(filepath.Join(modFolder, "meta.ini")); err == nil && !st.IsDir() {
							return fmt.Sprintf("writing into existing MO2 mod %q (has meta.ini) is blocked; create a new mod folder instead", first)
						}
					}
				}
			}
		}
	}
	return ""
}
