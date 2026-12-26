package cli

import (
	"testing"
)

// An empty search is still a supplied list-models request, and repeated flags use the last value.
// Pi: packages/coding-agent/src/main.ts:32 (Args.listModels).
func TestListModelsFlagPresence(t *testing.T) {
	for _, tc := range []struct {
		args   []string
		search string
		all    bool
	}{
		{[]string{"--list-models", ""}, "", true},
		{[]string{"--list-models", "old", "--list-models"}, "", true},
		{[]string{"--list-models", "--list-models", "new"}, "new", false},
	} {
		got := parseArgs(tc.args)
		if got.ListModels != tc.search || got.ListModelsAll != tc.all {
			t.Errorf("%q: search=%q all=%v, want %q/%v", tc.args, got.ListModels, got.ListModelsAll, tc.search, tc.all)
		}
	}
}
