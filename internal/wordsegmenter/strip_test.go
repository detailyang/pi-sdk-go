package wordsegmenter

import (
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/pigstrip"
)

// A Piglet that strips word-dictionaries segments each CJK or Southeast Asian run as one word, as a Binary built without the
// dictionaries does; stock splits the run with the dictionary.
func TestRuntimeStripWordDictionariesKeepsRunsWhole(t *testing.T) {
	segments := func(text string) []string {
		var out []string
		for segment := range Segments(text) {
			out = append(out, segment.Segment)
		}
		return out
	}
	cases := []struct {
		text  string
		stock []string
	}{
		{"日本語文章", []string{"日本語", "文章"}},
		{"สวัสดีครับ", []string{"สวัสดี", "ครับ"}},
	}
	for _, c := range cases {
		if got := segments(c.text); !slices.Equal(got, c.stock) {
			t.Fatalf("stock %q segments %q, want %q", c.text, got, c.stock)
		}
	}
	t.Cleanup(pigstrip.Strip(pigstrip.ListFeatures, pigstrip.WordDictionaries))
	for _, c := range cases {
		if got := segments(c.text); !slices.Equal(got, []string{c.text}) {
			t.Fatalf("stripped %q segments %q, want one word", c.text, got)
		}
	}
}
