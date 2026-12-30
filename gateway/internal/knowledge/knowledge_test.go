package knowledge

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSearchRepoKnowledge(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "skills", "README.md")); err != nil {
		t.Skip("repo root skills not found")
	}
	idx := New(root)
	n, err := idx.Count()
	if err != nil {
		t.Fatal(err)
	}
	if n < 5000 {
		t.Fatalf("expected >5000 indexed entries, got %d", n)
	}
	hits, total, err := idx.Search("GetActorValue", "papyrus", "", 5)
	if err != nil || total == 0 || len(hits) == 0 {
		t.Fatalf("GetActorValue search: total=%d err=%v", total, err)
	}
	if hits[0].Skill != "papyrus-reference" || hits[0].LineStart <= 0 {
		t.Fatalf("unexpected top hit: %+v", hits[0])
	}
	hits, total, err = idx.Search("ARMO", "mutagen", "", 5)
	if err != nil || total == 0 || hits[0].Skill != "mutagen-reference" {
		t.Fatalf("ARMO mutagen search: total=%d err=%v hits=%+v", total, err, hits)
	}
	hits, total, err = idx.Search("35565", "re", "", 5)
	if err != nil || total == 0 {
		t.Fatalf("REL::ID 35565 search: total=%d err=%v", total, err)
	}
	hits, total, err = idx.Search("10878", "re", "", 5)
	if err != nil || total == 0 || hits[0].File != "data/se_id_names.tsv" {
		t.Fatalf("REL::ID 10878 search: total=%d err=%v hits=%+v", total, err, hits)
	}
}
