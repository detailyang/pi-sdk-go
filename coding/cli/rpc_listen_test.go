package cli

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/coding/rpcclient"
	"github.com/Pi-in-Go/PiG/internal/testbudget"
	"github.com/Pi-in-Go/PiG/internal/testenv"
)

// halfCloseConn ends a connection's write side on Close, as a client's stdin end: the server still flushes its records to the open read side.
type halfCloseConn struct{ *net.UnixConn }

func (c halfCloseConn) Close() error { return c.CloseWrite() }

// listenTempDir is a short-path directory for a socket: the grouped test runner's scoped TMPDIR pushes a socket path past the 104-byte sun_path of macOS, so Unix hosts root it at /tmp.
func listenTempDir(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		return shortTempDir(t)
	}
	//portlint:allow hardtmp a socket path must stay under the 104-byte sun_path of macOS, which a scoped TMPDIR exceeds
	dir, err := os.MkdirTemp("/tmp", "pig-listen-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Errorf("remove %s: %v", dir, err)
		}
	})
	return dir
}

// listenServer is one `pig --mode rpc --listen` child.
type listenServer struct {
	t      *testing.T
	cmd    *exec.Cmd
	path   string
	errBuf *lockedBuffer
	exited chan struct{}
	code   int
	budget time.Duration
}

func listenEnv(t *testing.T, dir string) []string {
	t.Helper()
	return []string{
		"PIG_TEST_FAUX=1",
		"PIG_HOME=" + filepath.Join(dir, "home"),
		"PI_HOME=" + filepath.Join(dir, "pihome"),
		"PIG_CODING_AGENT_DIR=" + filepath.Join(dir, "agent"),
		"PI_CODING_AGENT_DIR=" + filepath.Join(dir, "piagent"),
	}
}

// startListenServerBinary starts the server from the pig executable at binary.
func startListenServerBinary(t *testing.T, binary string, env []string, args ...string) *listenServer {
	t.Helper()
	return startListenServerBinaryAt(t, "", binary, env, args...)
}

// startListenServerBinaryAt is startListenServerBinary with the server's working directory set to cwd ("" keeps the test's).
func startListenServerBinaryAt(t *testing.T, cwd, binary string, env []string, args ...string) *listenServer {
	t.Helper()
	testenv.RequireSubprocess(t, "rpc-listen")
	s := &listenServer{t: t, errBuf: &lockedBuffer{}, exited: make(chan struct{}), budget: testbudget.Wait(t)}
	cmd := exec.Command(binary, args...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), env...)
	cmd.Stderr = s.errBuf
	cmd.WaitDelay = 10 * time.Second
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	s.cmd = cmd
	go func() {
		err := cmd.Wait()
		s.code = cmd.ProcessState.ExitCode()
		if err != nil && s.code == -1 {
			s.code = -1
		}
		close(s.exited)
	}()
	t.Cleanup(func() {
		select {
		case <-s.exited:
			return
		default:
		}
		if runtime.GOOS != "windows" {
			_ = cmd.Process.Signal(syscall.SIGTERM)
			timer := time.NewTimer(s.budget)
			defer timer.Stop()
			select {
			case <-s.exited:
				return
			case <-timer.C:
			}
		}
		_ = cmd.Process.Kill()
		<-s.exited
	})
	return s
}

func (s *listenServer) stderr() string { return s.errBuf.String() }

// waitForStderr returns the server's stderr once it contains want. A line the server wrote before an event the test saw on a connection is not in stderr() yet at that event: stderr reaches the test through a pipe and exec's copy goroutine, which nothing orders against the connection.
func (s *listenServer) waitForStderr(want string) string {
	s.t.Helper()
	got, ok := s.errBuf.waitFor(want, s.exited, s.budget)
	if !ok {
		s.t.Fatalf("the server's stderr never contained %q (budget %s)\n%s", want, s.budget, got)
	}
	return got
}

// dial connects and returns the session's client.
func (s *listenServer) dial() *rpcProcess {
	s.t.Helper()
	uc := s.dialConn()
	p := newRPCClient(s.t, halfCloseConn{uc}, uc)
	p.stderr = s.errBuf
	s.t.Cleanup(func() {
		close(p.stopOutput)
		_ = uc.Close()
		<-p.outputDone
	})
	return p
}

// dialConn connects, retrying until the server listens.
func (s *listenServer) dialConn() *net.UnixConn {
	s.t.Helper()
	deadline := time.Now().Add(s.budget)
	for {
		conn, err := net.Dial("unix", s.path)
		if err == nil {
			return conn.(*net.UnixConn)
		}
		select {
		case <-s.exited:
			s.t.Fatalf("server exited before accepting: %d\n%s", s.code, s.stderr())
		default:
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("server never listened: %v\n%s", err, s.stderr())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (s *listenServer) signal(sig os.Signal) {
	s.t.Helper()
	if runtime.GOOS == "windows" {
		s.t.Skip("a termination signal cannot be delivered to a child on windows")
	}
	if err := s.cmd.Process.Signal(sig); err != nil {
		s.t.Fatal(err)
	}
}

func (s *listenServer) waitForExit() int {
	s.t.Helper()
	timer := time.NewTimer(s.budget)
	defer timer.Stop()
	select {
	case <-s.exited:
		return s.code
	case <-timer.C:
		_ = s.cmd.Process.Kill()
		<-s.exited
		s.t.Fatalf("server did not exit within %s\n%s", s.budget, s.stderr())
		return 0
	}
}

func (s *listenServer) requireSocketGone() {
	s.t.Helper()
	if _, err := os.Lstat(s.path); !errors.Is(err, os.ErrNotExist) {
		s.t.Fatalf("socket %s still exists after exit: %v", s.path, err)
	}
}

// requestResponse sends a command and returns its response record.
func requestResponse(p *rpcProcess, id, command string) rpcRecord {
	p.t.Helper()
	p.sendJSON(map[string]any{"id": id, "type": command})
	var response rpcRecord
	p.await(command+" response", func(r rpcRecord) bool {
		if r["type"] == "response" && r["id"] == id {
			response = r
			return true
		}
		return false
	})
	return response
}

var (
	listenVolatileKeys = map[string]bool{
		"id": true, "parentId": true, "sessionId": true, "responseId": true, "timestamp": true,
		"sessionFile": true, "duration": true, "durationMs": true, "startTime": true, "endTime": true,
	}
	listenTempPath = regexp.MustCompile(`(?:/|[A-Za-z]:\\)[^"\s]*?/(?:pig-|go-build|T)[^"\s]*`)
)

// normalizeRPCRecord applies the parity runner's JSON alias rules by key name: ids, timestamps, durations and session files are scalar identities, and temp directory paths are roots (compareJSONResults in test/parity/runner is build-tagged and unexported, so its rules are copied here).
func normalizeRPCRecord(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			if listenVolatileKeys[key] {
				if _, isString := item.(string); isString || key != "id" {
					out[key] = "<" + key + ">"
					continue
				}
			}
			out[key] = normalizeRPCRecord(item)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = normalizeRPCRecord(item)
		}
		return out
	case string:
		return listenTempPath.ReplaceAllString(v, "<path>")
	}
	return value
}

// runListenScript runs the equality script and returns every record the client saw, normalized.
func runListenScript(p *rpcProcess) []rpcRecord {
	p.t.Helper()
	var records []rpcRecord
	collect := func(done func(rpcRecord) bool) func(rpcRecord) bool {
		return func(r rpcRecord) bool {
			records = append(records, normalizeRPCRecord(r).(map[string]any))
			return done(r)
		}
	}
	response := func(id string) func(rpcRecord) bool {
		return func(r rpcRecord) bool { return r["type"] == "response" && r["id"] == id }
	}
	for _, step := range []struct{ id, command string }{{"1", "get_state"}, {"2", "get_available_models"}} {
		p.sendJSON(map[string]any{"id": step.id, "type": step.command})
		p.await(step.command, collect(response(step.id)))
	}
	p.sendJSON(map[string]any{"id": "3", "type": "prompt", "message": "hello"})
	p.await("agent_end", collect(func(r rpcRecord) bool { return r["type"] == "agent_end" }))
	for _, step := range []struct{ id, command string }{{"4", "get_messages"}, {"5", "get_session_stats"}} {
		p.sendJSON(map[string]any{"id": step.id, "type": step.command})
		p.await(step.command, collect(response(step.id)))
	}
	return records
}

// waitForEOF consumes records until the server closes the connection.
func (p *rpcProcess) waitForEOF() {
	p.t.Helper()
	timer := time.NewTimer(p.budget)
	defer timer.Stop()
	for {
		select {
		case _, ok := <-p.records:
			if !ok {
				return
			}
		case <-timer.C:
			p.t.Fatalf("connection stayed open after its input ended\n%s", p.stderr.String())
		}
	}
}

// waitForFile polls until path exists.
func (s *listenServer) waitForFile(path, what string) {
	s.t.Helper()
	deadline := time.Now().Add(s.budget)
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("%s: %s never appeared\n%s", what, path, s.stderr())
		}
		select {
		case <-s.exited:
			s.t.Fatalf("%s: the server exited (%d) before %s appeared\n%s", what, s.code, path, s.stderr())
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// flood sends count get_available_models commands, each answered by a response of several hundred bytes, then a bash command that creates marker, and returns once marker exists: the server has dispatched every command, and its responses wait in the connection's tail for a peer that is not reading. marker is created through the shell, so the flood needs a POSIX shell.
func (s *listenServer) flood(conn net.Conn, count int, marker string) {
	s.t.Helper()
	var batch strings.Builder
	for i := range count {
		batch.WriteString(`{"id":"r` + strconv.Itoa(i) + `","type":"get_available_models"}` + "\n")
	}
	markerCommand, err := json.Marshal(map[string]string{"id": "marker", "type": "bash", "command": ": > '" + filepath.ToSlash(marker) + "'"})
	if err != nil {
		s.t.Fatal(err)
	}
	batch.Write(markerCommand)
	batch.WriteString("\n")
	written := make(chan error, 1)
	go func() {
		_, err := conn.Write([]byte(batch.String()))
		written <- err
	}()
	deadline := time.Now().Add(s.budget)
	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("the server never dispatched the flood\n%s", s.stderr())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := <-written; err != nil {
		s.t.Fatal(err)
	}
}

// readJSONLRecords reads conn to its end and calls fn with each record.
func readJSONLRecords(conn net.Conn, fn func(rpcRecord)) error {
	return rpcclient.ReadJSONLLines(conn, func(line []byte) bool {
		var record rpcRecord
		if err := json.Unmarshal(line, &record); err != nil {
			return false
		}
		fn(record)
		return true
	})
}
