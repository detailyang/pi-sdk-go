package rpcclient

import (
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

// TestReadJSONLLinesFramesSplitRecords ports upstream jsonl.ts framing with
// every UTF-8 byte boundary forced into a separate read.
func TestReadJSONLLinesFramesSplitRecords(t *testing.T) {
	input := "{\"a\":1}\r\n\nnot json\n{\"b\":\"x\u2028y\u2029z\"}\n{\"c\":3}\n\r"
	var got []string
	err := ReadJSONLLines(iotest.OneByteReader(strings.NewReader(input)), func(line []byte) bool {
		got = append(got, string(line))
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{`{"a":1}`, "", "not json", "{\"b\":\"x\u2028y\u2029z\"}", `{"c":3}`, ""}
	if !slices.Equal(got, want) {
		t.Fatalf("lines = %q, want %q", got, want)
	}
}
