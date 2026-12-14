package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseAmount(t *testing.T) {
	valid := map[string]int64{
		"0.01": 1, "12.5": 1250, "12,50": 1250,
		"100": 10000, "10000000": maxAmount,
	}
	for input, want := range valid {
		got, err := parseAmount(input)
		if err != nil || got != want {
			t.Errorf("parseAmount(%q) = %d, %v; want %d", input, got, err, want)
		}
	}
	for _, input := range []string{"0", "-1", "abc", "1.234", "NaN", "1e3", "10000000.01", "1."} {
		if _, err := parseAmount(input); err == nil {
			t.Errorf("parseAmount(%q): expected error", input)
		}
	}
}

func TestValidate(t *testing.T) {
	if err := validate(Expense{"2024-02-29", "Еда", 100}); err != nil {
		t.Fatal(err)
	}
	for _, e := range []Expense{
		{"2026-02-29", "Еда", 100}, {"2026-2-01", "Еда", 100},
		{"2026-12-14", " ", 100}, {"2026-12-14", "Еда", 0},
	} {
		if validate(e) == nil {
			t.Errorf("validate(%+v): expected error", e)
		}
	}
}

func TestPersistenceAndFailure(t *testing.T) {
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	if err := run([]string{"add", "2026-12-14", "Еда", "12.50"}); err != nil {
		t.Fatal(err)
	}
	entries, err := load()
	if err != nil || len(entries) != 1 || entries[0].Kopecks != 1250 {
		t.Fatalf("loaded %v, %v", entries, err)
	}
	before, _ := os.ReadFile(fileName)
	if run([]string{"add", "2026-02-30", "Еда", "1"}) == nil {
		t.Fatal("invalid date accepted")
	}
	after, _ := os.ReadFile(fileName)
	if string(before) != string(after) {
		t.Fatal("invalid input changed database")
	}
	if err := os.WriteFile(fileName, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if run([]string{"add", "2026-12-14", "Еда", "1"}) == nil {
		t.Fatal("corruption ignored")
	}
	after, _ = os.ReadFile(fileName)
	if string(after) != "broken" {
		t.Fatal("corrupted file overwritten")
	}
	leftovers, _ := filepath.Glob("expenses-*.tmp")
	if len(leftovers) != 0 {
		t.Fatal("temporary files remain")
	}
}
