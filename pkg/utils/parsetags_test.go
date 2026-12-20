package utils

import (
	"reflect"
	"testing"
)

// S5: module tags go through the same rules as release tags.
func TestParseTags(t *testing.T) {
	got, err := ParseTags(" Super,module,SUPER,Tagged ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := []string{"super", "module", "tagged"}; !reflect.DeepEqual(got, want) {
		t.Errorf("ParseTags = %v, want %v", got, want)
	}

	if got, err := ParseTags("  "); err != nil || len(got) != 0 {
		t.Errorf("empty tags: got %v, %v; want no tags and no error", got, err)
	}

	for _, bad := range []string{"has space", "a,,b", "semi;colon", "ok,bad!"} {
		if _, err := ParseTags(bad); err == nil {
			t.Errorf("ParseTags(%q) accepted, want an error", bad)
		}
	}
}
