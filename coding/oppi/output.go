// SPDX-License-Identifier: MIT

package oppi

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

// outputWindow is how much of each end of a long output is read: a command can write more than fits in memory.
const outputWindow = 2 << 20

// capture is the output of a command. head and tail are the same text when whole is set.
type capture struct {
	head, tail string
	whole      bool
	bytes      int64
	lines      int
}

func readCapture(file *os.File, size, window int64) (capture, error) {
	read := func(from, to int64) (string, error) {
		data, err := io.ReadAll(io.NewSectionReader(file, from, to-from))
		return collapseCarriageReturns(strings.ToValidUTF8(string(data), "\uFFFD")), err
	}
	if size <= 2*window {
		text, err := read(0, size)
		return capture{head: text, tail: text, whole: true, bytes: int64(len(text)), lines: countLines(text)}, err
	}
	c := capture{bytes: size}
	var err error
	if c.head, err = read(0, window); err != nil {
		return c, err
	}
	if c.tail, err = read(size-window, size); err != nil {
		return c, err
	}
	all, buffer := io.NewSectionReader(file, 0, size), make([]byte, 256<<10)
	for {
		n, err := all.Read(buffer)
		c.lines += bytes.Count(buffer[:n], []byte{'\n'})
		if err == io.EOF {
			break
		}
		if err != nil {
			return c, err
		}
	}
	if !strings.HasSuffix(c.tail, "\n") {
		c.lines++
	}
	return c, nil
}

// clip keeps about limit bytes, a third from the start and the rest from the end, cut between lines where a line end is near. path is the file with
// the full output. The line numbers it gives are those of the file.
func (c capture) clip(limit int, path string) (text string, clipped bool) {
	if c.whole && len(c.head) <= limit {
		return c.head, false
	}
	budget := limit / 3
	head := c.head
	if len(head) > budget {
		end := strings.LastIndexByte(head[:budget], '\n') + 1
		if end < budget/2 { // one very long line: cut inside it
			for end = budget; end > 0 && !utf8.RuneStart(head[end]); end-- {
			}
		}
		head = head[:end]
	}
	budget = limit - budget
	tail, atLine := c.tail, false
	if start := len(tail) - budget; start > 0 {
		if next := strings.IndexByte(tail[start:], '\n'); next >= 0 && next < budget/2 && start+next+1 < len(tail) {
			start += next + 1
		}
		for start < len(tail) && !utf8.RuneStart(tail[start]) {
			start++
		}
		atLine = tail[start-1] == '\n'
		tail = tail[start:]
	}
	first, last := countLines(head), c.lines-countLines(tail)
	if head == "" || strings.HasSuffix(head, "\n") {
		first++
	}
	if !atLine {
		last++
	}
	separator := ""
	if head != "" && !strings.HasSuffix(head, "\n") {
		separator = "\n"
	}
	return fmt.Sprintf("%s%s[... %d bytes omitted (lines %d-%d of %d). Full output: %s. Search it with grep -n PATTERN %s, or print a range with sed -n 'START,ENDp' %s. ...]\n%s",
		head, separator, c.bytes-int64(len(head)+len(tail)), first, max(first, last), c.lines, path, path, path, tail), true
}

// collapseCarriageReturns keeps what a terminal would show of a progress bar: the last text written to each line.
func collapseCarriageReturns(text string) string {
	if !strings.Contains(text, "\r") {
		return text
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i, line := range lines {
		line = strings.TrimRight(line, "\r")
		lines[i] = line[strings.LastIndexByte(line, '\r')+1:]
	}
	return strings.Join(lines, "\n")
}

func countLines(text string) int {
	n := strings.Count(text, "\n")
	if text != "" && !strings.HasSuffix(text, "\n") {
		n++
	}
	return n
}
