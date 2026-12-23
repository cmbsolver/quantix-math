package loader

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProcessFileIncludesFinalLineWithoutNewline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "words.txt")
	if err := os.WriteFile(path, []byte("first\nsecond"), 0600); err != nil {
		t.Fatalf("write input file: %v", err)
	}

	words := make(map[string]bool)
	if err := processFile(path, words); err != nil {
		t.Fatalf("process input file: %v", err)
	}
	if len(words) != 2 || !words["first"] || !words["second"] {
		t.Fatalf("got words %#v, want first and second", words)
	}
}

func TestProcessFileReturnsOpenError(t *testing.T) {
	words := make(map[string]bool)
	err := processFile(filepath.Join(t.TempDir(), "missing.txt"), words)
	if err == nil {
		t.Fatal("expected an error for a missing input file")
	}
}
