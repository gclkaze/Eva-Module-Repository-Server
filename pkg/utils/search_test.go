package utils

import (
	"reflect"
	"strings"
	"testing"
)

func TestSplitWords(t *testing.T) {
	got := SplitWords([]string{"json parser", " csv ", ""})
	want := []string{"json", "parser", "csv"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SplitWords = %v, want %v", got, want)
	}
}

// S2: a module must contain ALL words, so the word conditions are ANDed, never ORed.
func TestBuildSearchWhereAllWordsMustMatch(t *testing.T) {
	where, args := BuildSearchWhere([]string{"json", "parser"}, []string{"fast"}, nil, nil)
	if got := strings.Count(where, " AND "); got != 2 {
		t.Fatalf("3 words need 2 ANDs, got %d in %q", got, where)
	}
	if strings.Contains(where, " OR title") || strings.Contains(where, ") OR (") {
		t.Fatalf("words must not be ORed: %q", where)
	}
	want := []interface{}{"%json%", "%parser%", "%fast%"}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %v, want %v", args, want)
	}
}

// S4: keywords are matched with EXISTS, not a join that repeats a module once per matching keyword.
func TestBuildSearchWhereTagsDoNotJoinKeywords(t *testing.T) {
	where, args := BuildSearchWhere(nil, nil, []string{"a1", "b2"}, nil)
	if !strings.Contains(where, "EXISTS") {
		t.Fatalf("keywords must be matched with EXISTS: %q", where)
	}
	if strings.Contains(strings.ReplaceAll(where, "FROM module_keywords mk JOIN keywords k", ""), "JOIN") {
		t.Fatalf("no outer join on keywords: %q", where)
	}
	if len(args) != 4 {
		t.Fatalf("2 tag words need 4 args (handle and keyword each), got %d", len(args))
	}
}

func TestParsePaging(t *testing.T) {
	tests := []struct {
		page, size   string
		wantP, wantS int
		wantErr      bool
	}{
		{"", "", 1, 20, false},
		{"3", "50", 3, 50, false},
		{"1", "100", 1, 100, false},
		{"0", "", 0, 0, true},
		{"x", "", 0, 0, true},
		{"", "101", 0, 0, true},
		{"", "0", 0, 0, true},
	}
	for _, tt := range tests {
		p, s, err := ParsePaging(tt.page, tt.size)
		if (err != nil) != tt.wantErr || p != tt.wantP || s != tt.wantS {
			t.Fatalf("ParsePaging(%q,%q) = %d,%d,%v", tt.page, tt.size, p, s, err)
		}
	}
}

func TestParseSearchSort(t *testing.T) {
	for in, want := range map[string]string{"": "relevance", "relevance": "relevance", "newest": "newest", "most_used": "most_used"} {
		if got, err := ParseSearchSort(in); err != nil || got != want {
			t.Fatalf("ParseSearchSort(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := ParseSearchSort("random"); err == nil {
		t.Fatal("unknown sort must be refused")
	}
}

func TestBuildSearchOrder(t *testing.T) {
	order, args := BuildSearchOrder(SortNewest, nil, 7)
	if !strings.Contains(order, "released_at") || !strings.Contains(order, "status_id = 7") || len(args) != 0 {
		t.Fatalf("newest order: %q %v", order, args)
	}
	order, _ = BuildSearchOrder(SortMostUsed, nil, 7)
	if !strings.Contains(order, "download_count") {
		t.Fatalf("most_used order: %q", order)
	}
	order, args = BuildSearchOrder(SortRelevance, []string{"a", "b"}, 7)
	if strings.Count(order, "?") != 8 || len(args) != 8 || !strings.Contains(order, " + ") {
		t.Fatalf("relevance order: %q %v", order, args)
	}
	if strings.Index(order, "100 *") > strings.Index(order, "10 *") || !strings.Contains(order, "modules.description LIKE ?") {
		t.Fatalf("relevance must weigh title 100, tags 10, description 1: %q", order)
	}
}

// q: every free-text word may match in the title, a tag or the description, but ALL words are required.
func TestBuildSearchWhereFreeTextWords(t *testing.T) {
	where, args := BuildSearchWhere(nil, nil, nil, []string{"frontend", "testing"})
	if got := strings.Count(where, ") AND ("); got != 1 {
		t.Fatalf("2 q words need 1 AND between their groups, got %d in %q", got, where)
	}
	if !strings.Contains(where, "modules.title LIKE ?") || !strings.Contains(where, "EXISTS") || !strings.Contains(where, "modules.description LIKE ?") {
		t.Fatalf("each q word must look in title, tags and description: %q", where)
	}
	if len(args) != 8 {
		t.Fatalf("2 q words need 8 args (title, handle, keyword, description each), got %d", len(args))
	}
}

func TestBuildSearchWhereNoWords(t *testing.T) {
	where, args := BuildSearchWhere(nil, nil, nil, nil)
	if where != "" || len(args) != 0 {
		t.Fatalf("no words must give no condition, got %q %v", where, args)
	}
}
