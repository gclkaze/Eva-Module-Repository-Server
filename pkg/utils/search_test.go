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
	where, args := BuildSearchWhere([]string{"json", "parser"}, []string{"fast"}, nil)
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
	where, args := BuildSearchWhere(nil, nil, []string{"a1", "b2"})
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

func TestBuildSearchWhereNoWords(t *testing.T) {
	where, args := BuildSearchWhere(nil, nil, nil)
	if where != "" || len(args) != 0 {
		t.Fatalf("no words must give no condition, got %q %v", where, args)
	}
}
