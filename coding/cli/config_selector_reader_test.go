package cli

import (
	"io"
)

type configInputReader struct {
	*io.PipeReader
	closed chan struct{}
}

func (r *configInputReader) Close() error { err := r.PipeReader.Close(); close(r.closed); return err }
