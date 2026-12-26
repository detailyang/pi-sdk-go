package cli

import (
	"bufio"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// listenCapRefusalLine is the line the response of rpc mode to an error that belongs to no command has (Pi's rpc-mode.ts error(undefined, "parse", message), the shape of the "Failed to parse command" line): no id, command "parse", success false.
func listenCapRefusalLine(max string) string {
	return `{"type":"response","command":"parse","success":false,"error":"too many connections (max ` + max + `)"}` + "\n"
}

// capPair returns the two ends of a Unix socket connection: the server's accepted end and the client's.
var capPairs atomic.Uint64

func capPair(t *testing.T, dir string) (server, client net.Conn) {
	t.Helper()
	l, err := net.Listen("unix", filepath.Join(dir, "c"+strconv.FormatUint(capPairs.Add(1), 10)))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	accepted := make(chan net.Conn, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			accepted <- nil
			return
		}
		accepted <- c
	}()
	client, err = net.Dial("unix", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	server = <-accepted
	if server == nil {
		t.Fatal("accept failed")
	}
	t.Cleanup(func() { _ = server.Close(); _ = client.Close() })
	return server, client
}

func expectRefusal(t *testing.T, client net.Conn, max string) {
	t.Helper()
	_ = client.SetReadDeadline(time.Now().Add(testbudget.Wait(t)))
	r := bufio.NewReader(client)
	line, err := r.ReadString('\n')
	if err != nil || line != listenCapRefusalLine(max) {
		t.Fatalf("refused client got %q, %v; want %q", line, err, listenCapRefusalLine(max))
	}
	if _, err := r.ReadByte(); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("refused connection was not closed after the line: %v", err)
	}
}

func expectStillOpen(t *testing.T, client net.Conn) {
	t.Helper()
	_ = client.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	var b [1]byte
	if _, err := client.Read(b[:]); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("an admitted connection was closed or sent data: %v", err)
	}
}

// recordingConn records what refuseConnection does to a connection and when; a method it does not list panics through the nil Conn.
type recordingConn struct {
	net.Conn
	calls    []string
	deadline time.Time
	armedAt  time.Time
	wroteAt  time.Time
	payload  []byte
}

func (c *recordingConn) SetWriteDeadline(t time.Time) error {
	c.armedAt = time.Now()
	c.calls = append(c.calls, "SetWriteDeadline")
	c.deadline = t
	return nil
}

func (c *recordingConn) Write(p []byte) (int, error) {
	c.wroteAt = time.Now()
	c.calls = append(c.calls, "Write")
	c.payload = append(c.payload, p...)
	return len(p), nil
}

func (c *recordingConn) Close() error {
	c.calls = append(c.calls, "Close")
	return nil
}
