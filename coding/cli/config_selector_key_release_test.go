package cli

import (
	"io"
)

// chunkReader hands back one chunk per Read so a press and its release arrive
// in separate reads, as they do when a key is held briefly.
type chunkReader struct {
	chunks []string
	i      int
}

func (c *chunkReader) Read(p []byte) (int, error) {
	if c.i >= len(c.chunks) {
		return 0, io.EOF
	}
	n := copy(p, c.chunks[c.i])
	c.i++
	return n, nil
}
