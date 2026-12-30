// Package knowledge provides fast, read-only, in-memory search across SkyrimTools'
// 15 skills, 4 index.jsonl corpora, Markdown reference headings, and data/se_id_names.tsv.
package knowledge

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// Hit is a compact search result pointing at an exact repo-relative file and line range.
type Hit struct {
	Skill          string   `json:"skill"`
	Domain         string   `json:"domain"`
	Kind           string   `json:"kind"`
	Name           string   `json:"name"`
	Qualified      string   `json:"qualified,omitempty"`
	File           string   `json:"file"`
	LineStart      int      `json:"line_start,omitempty"`
	LineEnd        int      `json:"line_end,omitempty"`
	Excerpt        string   `json:"excerpt,omitempty"`
	Score          int      `json:"score"`
	EvidenceTier   string   `json:"evidence_tier,omitempty"`
	RequiresPlugin string   `json:"requires_plugin,omitempty"`
	Aliases        []string `json:"aliases,omitempty"`
}

type entry struct {
	skill          string
	domain         string
	kind           string
	name           string
	nameLower      string
	qualified      string
	qualLower      string
	searchText     string
	file           string
	lineStart      int
	lineEnd        int
	excerpt        string
	evidenceTier   string
	requiresPlugin string
	aliases        []string
	exactTokens    []string
}

var skillDomain = map[string]string{
	"papyrus-reference":          "papyrus",
	"papyrus-compiler":           "papyrus",
	"mutagen-reference":          "mutagen",
	"skse-plugin-authoring":      "skse",
	"skyrim-reverse-engineering": "re",
	"skyrim-engine-knowledge":    "engine",
	"skyrim-troubleshooting":     "troubleshooting",
	"spid-authoring":             "spid",
	"kid-authoring":              "kid",
	"skypatcher-authoring":       "skypatcher",
	"open-animation-replacer":    "oar",
	"skyrim-live-game":           "live",
	"nexus-api-search":           "nexus",
	"skyrim-local-toolbox":       "toolbox",
	"skyrim-modding-practices":   "practices",
}

var evidenceRe = regexp.MustCompile(`\b(MEASURED|READ|INFERRED|UNSOURCED|ASSUMED)\b`)
var tokenSplitRe = regexp.MustCompile(`[^a-z0-9_:#.]+`)

// Index lazily scans <repoRoot>/skills and <repoRoot>/data/se_id_names.tsv once.
type Index struct {
	repoRoot string
	once     sync.Once
	entries  []entry
	err      error
}

// New returns a lazy Index rooted at repoRoot.
func New(repoRoot string) *Index {
	return &Index{repoRoot: repoRoot}
}

func (idx *Index) ensureLoaded() error {
	idx.once.Do(func() {
		idx.err = idx.load()
	})
	return idx.err
}

// Count returns the number of indexed entries (loads the index on first call).
func (idx *Index) Count() (int, error) {
	if err := idx.ensureLoaded(); err != nil {
		return 0, err
	}
	return len(idx.entries), nil
}

// Search ranks matching knowledge entries by exact match, prefix match, and token hits.
func (idx *Index) Search(query, domain, skill string, limit int) ([]Hit, int, error) {
	if err := idx.ensureLoaded(); err != nil {
		return nil, 0, err
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}
	qTrim := strings.TrimSpace(strings.ToLower(query))
	if qTrim == "" {
		return nil, 0, nil
	}
	tokens := splitTokens(qTrim)
	domFilter := strings.ToLower(strings.TrimSpace(domain))
	if domFilter == "all" {
		domFilter = ""
	}
	skillFilter := strings.ToLower(strings.TrimSpace(skill))

	var matches []Hit
	for i := range idx.entries {
		e := &idx.entries[i]
		if domFilter != "" && !strings.EqualFold(e.domain, domFilter) {
			continue
		}
		if skillFilter != "" && !strings.EqualFold(e.skill, skillFilter) {
			continue
		}
		score := scoreEntry(e, qTrim, tokens)
		if score <= 0 {
			continue
		}
		matches = append(matches, Hit{
			Skill:          e.skill,
			Domain:         e.domain,
			Kind:           e.kind,
			Name:           e.name,
			Qualified:      e.qualified,
			File:           e.file,
			LineStart:      e.lineStart,
			LineEnd:        e.lineEnd,
			Excerpt:        e.excerpt,
			Score:          score,
			EvidenceTier:   e.evidenceTier,
			RequiresPlugin: e.requiresPlugin,
			Aliases:        e.aliases,
		})
	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].Score != matches[j].Score {
			return matches[i].Score > matches[j].Score
		}
		if matches[i].Skill != matches[j].Skill {
			return matches[i].Skill < matches[j].Skill
		}
		return matches[i].Name < matches[j].Name
	})
	total := len(matches)
	if len(matches) > limit {
		matches = matches[:limit]
	}
	return matches, total, nil
}

func scoreEntry(e *entry, q string, tokens []string) int {
	score := 0
	if e.nameLower == q || e.qualLower == q {
		score += 100
	} else {
		for _, a := range e.exactTokens {
			if a == q {
				score += 90
				break
			}
		}
	}
	if score == 0 && (strings.HasPrefix(e.nameLower, q) || strings.HasPrefix(e.qualLower, q)) {
		score += 60
	} else if score == 0 && strings.Contains(e.nameLower, q) {
		score += 35
	} else if score == 0 && e.qualLower != "" && strings.Contains(e.qualLower, q) {
		score += 30
	}
	if strings.Contains(e.searchText, q) {
		score += 15
	}
	matchedTokens := 0
	for _, tok := range tokens {
		if tok == "" {
			continue
		}
		if strings.Contains(e.nameLower, tok) || strings.Contains(e.qualLower, tok) {
			score += 12
			matchedTokens++
		} else if strings.Contains(e.searchText, tok) {
			score += 4
			matchedTokens++
		}
	}
	if len(tokens) > 1 && matchedTokens == len(tokens) {
		score += 20
	}
	return score
}

func splitTokens(s string) []string {
	parts := tokenSplitRe.Split(s, -1)
	var out []string
	seen := map[string]bool{}
	for _, p := range parts {
		if len(p) < 2 || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

func (idx *Index) load() error {
	skillsDir := filepath.Join(idx.repoRoot, "skills")
	items, err := os.ReadDir(skillsDir)
	if err != nil {
		return err
	}
	for _, item := range items {
		if !item.IsDir() {
			continue
		}
		name := item.Name()
		dir := filepath.Join(skillsDir, name)
		skillMD := filepath.Join(dir, "SKILL.md")
		if _, err := os.Stat(skillMD); err != nil {
			continue
		}
		domain := skillDomain[name]
		if domain == "" {
			domain = name
		}
		idx.loadIndexJSONL(name, domain, dir)
		idx.loadMarkdownSections(name, domain, skillMD)
		refsDir := filepath.Join(dir, "references")
		if refs, err := os.ReadDir(refsDir); err == nil {
			for _, ref := range refs {
				if ref.IsDir() || !strings.HasSuffix(strings.ToLower(ref.Name()), ".md") {
					continue
				}
				if strings.EqualFold(ref.Name(), "_CORPUS_STATUS.md") {
					continue
				}
				// Skip individual papyrus-reference shard markdown files (already covered by 7,345 index.jsonl entries).
				if name == "papyrus-reference" {
					continue
				}
				idx.loadMarkdownSections(name, domain, filepath.Join(refsDir, ref.Name()))
			}
		}
	}
	idx.loadIDNames()
	return nil
}

func (idx *Index) loadIndexJSONL(skill, domain, skillDir string) {
	p := filepath.Join(skillDir, "references", "index.jsonl")
	f, err := os.Open(p)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var raw struct {
			Name           string   `json:"name"`
			Topic          string   `json:"topic"`
			Qualified      string   `json:"qualified"`
			Kind           string   `json:"kind"`
			Sig            string   `json:"sig"`
			File           string   `json:"file"`
			Section        any      `json:"section"`
			Note           string   `json:"note"`
			Source         string   `json:"source"`
			RequiresPlugin string   `json:"requires_plugin"`
			Line           int      `json:"line"`
			LineStart      int      `json:"line_start"`
			LineEnd        int      `json:"line_end"`
			Aliases        []string `json:"aliases"`
		}
		if json.Unmarshal([]byte(line), &raw) != nil {
			continue
		}
		display := raw.Name
		if display == "" {
			display = raw.Topic
		}
		if display == "" {
			continue
		}
		ls, le := raw.LineStart, raw.LineEnd
		if ls == 0 && raw.Line > 0 {
			ls, le = raw.Line, raw.Line
		}
		relFile := raw.File
		if relFile != "" && !strings.HasPrefix(relFile, "references/") {
			relFile = "references/" + relFile
		}
		fullRel := filepath.ToSlash(filepath.Join("skills", skill, relFile))
		var exact []string
		if raw.Sig != "" {
			for _, s := range strings.Split(raw.Sig, ",") {
				s = strings.ToLower(strings.TrimSpace(s))
				if s != "" {
					exact = append(exact, s)
				}
			}
		}
		for _, a := range raw.Aliases {
			exact = append(exact, strings.ToLower(a))
		}
		sectionStr := ""
		if raw.Section != nil {
			sectionStr = fmt.Sprint(raw.Section)
		}
		searchParts := []string{display, raw.Qualified, raw.Kind, raw.Sig, sectionStr, raw.Note, raw.Source}
		searchParts = append(searchParts, raw.Aliases...)
		excerpt := strings.TrimSpace(strings.Join(nonEmpty(raw.Qualified, raw.Sig, sectionStr, raw.Note), " | "))
		idx.entries = append(idx.entries, entry{
			skill:          skill,
			domain:         domain,
			kind:           raw.Kind,
			name:           display,
			nameLower:      strings.ToLower(display),
			qualified:      raw.Qualified,
			qualLower:      strings.ToLower(raw.Qualified),
			searchText:     strings.ToLower(strings.Join(searchParts, " ")),
			file:           fullRel,
			lineStart:      ls,
			lineEnd:        le,
			excerpt:        truncate(excerpt, 240),
			requiresPlugin: raw.RequiresPlugin,
			aliases:        raw.Aliases,
			exactTokens:    exact,
		})
	}
}

func (idx *Index) loadMarkdownSections(skill, domain, path string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	rel, err := filepath.Rel(idx.repoRoot, path)
	if err != nil {
		return
	}
	relSlash := filepath.ToSlash(rel)

	flush := func(heading string, start, end int, body []string) {
		heading = strings.TrimSpace(heading)
		if heading == "" {
			return
		}
		text := strings.Join(body, "\n")
		tier := ""
		if m := evidenceRe.FindString(text); m != "" {
			tier = m
		}
		excerpt := firstMeaningfulLines(body, 280)
		idx.entries = append(idx.entries, entry{
			skill:        skill,
			domain:       domain,
			kind:         "section",
			name:         heading,
			nameLower:    strings.ToLower(heading),
			searchText:   strings.ToLower(heading + " " + truncate(text, 2000)),
			file:         relSlash,
			lineStart:    start,
			lineEnd:      end,
			excerpt:      excerpt,
			evidenceTier: tier,
		})
	}

	curHeading := ""
	curStart := 1
	var curBody []string
	inFence := false
	for i, line := range lines {
		lineNo := i + 1
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") {
			inFence = !inFence
		}
		if !inFence && (strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "### ")) {
			if curHeading != "" {
				flush(curHeading, curStart, lineNo-1, curBody)
			}
			curHeading = strings.TrimLeft(line, "# ")
			curStart = lineNo
			curBody = nil
			continue
		}
		if curHeading != "" {
			curBody = append(curBody, line)
		}
	}
	if curHeading != "" {
		flush(curHeading, curStart, len(lines), curBody)
	}
}

func (idx *Index) loadIDNames() {
	p := filepath.Join(idx.repoRoot, "data", "se_id_names.tsv")
	f, err := os.Open(p)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		if lineNo == 1 {
			continue
		}
		parts := strings.Split(sc.Text(), "\t")
		if len(parts) < 3 {
			continue
		}
		id, name, where := parts[0], parts[1], parts[2]
		idx.entries = append(idx.entries, entry{
			skill:       "skyrim-reverse-engineering",
			domain:      "re",
			kind:        "rel_id",
			name:        name,
			nameLower:   strings.ToLower(name),
			qualified:   "ID " + id,
			qualLower:   "id " + strings.ToLower(id),
			searchText:  strings.ToLower(id + " " + name + " " + where),
			file:        "data/se_id_names.tsv",
			lineStart:   lineNo,
			lineEnd:     lineNo,
			excerpt:     "SE REL::ID " + id + " -> " + name + " [" + where + "]",
			exactTokens: []string{strings.ToLower(id)},
		})
	}
}

func nonEmpty(items ...string) []string {
	var out []string
	for _, s := range items {
		if strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

func firstMeaningfulLines(lines []string, maxLen int) string {
	var out []string
	cur := 0
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t == "" || strings.HasPrefix(t, "---") {
			continue
		}
		out = append(out, t)
		cur += len(t) + 1
		if cur >= maxLen || len(out) >= 4 {
			break
		}
	}
	return truncate(strings.Join(out, " | "), maxLen)
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
