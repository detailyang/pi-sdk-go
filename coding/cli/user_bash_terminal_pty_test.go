//go:build linux

package cli

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"testing"
)

// procStat is the part of /proc/<pid>/stat these tests read.
type procStat struct {
	state rune
	// group is the process group of the process, foregroundGroup the foreground group of its terminal.
	group, foregroundGroup int
}

func readProcStat(t *testing.T, pid int) procStat {
	t.Helper()
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		t.Fatal(err)
	}
	// The command name is in parentheses and may hold spaces; the fields after it are: state ppid pgrp session tty_nr tpgid.
	fields := strings.Fields(string(data[bytes.LastIndexByte(data, ')')+1:]))
	if len(fields) < 6 {
		t.Fatalf("short /proc/%d/stat: %q", pid, data)
	}
	group, err := strconv.Atoi(fields[2])
	if err != nil {
		t.Fatal(err)
	}
	foreground, err := strconv.Atoi(fields[5])
	if err != nil {
		t.Fatal(err)
	}
	return procStat{state: rune(fields[0][0]), group: group, foregroundGroup: foreground}
}
