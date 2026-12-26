package cli

// pi: packages/coding-agent/src/migrations.ts

import (
	"bytes"
	"io"
	"regexp"
	"testing"
)

var deprecationANSI = regexp.MustCompile("\x1b\\[[0-9;]*m")

// recordedLog is the ordered record of what the acknowledgement did around the key wait.
type recordedLog struct {
	out    bytes.Buffer
	events []string
}

func (l *recordedLog) Write(p []byte) (int, error) {
	l.events = append(l.events, "write")
	return l.out.Write(p)
}

type failIfRead struct{ t *testing.T }

func (f failIfRead) Read([]byte) (int, error) {
	f.t.Error("stdin was read although there is nothing to acknowledge")
	return 0, io.EOF
}
