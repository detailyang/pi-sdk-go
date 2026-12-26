package cli

// pi: packages/coding-agent/src/core/provider-composer.ts

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

const unknownAPIRefusal = "No API provider registered for api: "

func unknownAPIListener(t *testing.T) (string, *atomic.Int32) {
	t.Helper()
	requests := &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		_, _ = io.Copy(io.Discard, request.Body)
		requests.Add(1)
		w.Header().Set("content-type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"listener says no"}}`))
	}))
	t.Cleanup(server.Close)
	return server.URL + "/v1", requests
}

// unknownAPIHome is one scratch home: every directory pig or Pi would read is inside it.
type unknownAPIHome struct{ root, agent, cwd string }

func newUnknownAPIHome(t *testing.T, models, settings, auth string) unknownAPIHome {
	t.Helper()
	root := shortTempDir(t)
	home := unknownAPIHome{root: root, agent: filepath.Join(root, "agent"), cwd: filepath.Join(root, "cwd")}
	for _, dir := range []string{home.agent, home.cwd, filepath.Join(root, "other")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	home.write(t, "models.json", models)
	if settings != "" {
		home.write(t, "settings.json", settings)
	}
	if auth != "" {
		home.write(t, "auth.json", auth)
	}
	return home
}

func (home unknownAPIHome) write(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(home.agent, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (home unknownAPIHome) command(ctx context.Context, bin string, extraEnv []string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, bin, append([]string{"--offline", "--no-extensions", "--no-skills", "--no-prompt-templates", "--no-context-files"}, args...)...)
	cmd.Dir = home.cwd
	other := filepath.Join(home.root, "other")
	cmd.Env = append(append(os.Environ(), "HOME="+home.root, "PIG_HOME="+home.agent, "PIG_CODING_AGENT_DIR="+home.agent, "PI_HOME="+other, "PI_CODING_AGENT_DIR="+other, "TERM=dumb"), extraEnv...)
	return cmd
}

func (home unknownAPIHome) run(t *testing.T, bin string, extraEnv []string, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testbudget.Wait(t))
	defer cancel()
	cmd := home.command(ctx, bin, extraEnv, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatalf("run pig: %v\nstderr: %s", err, stderr.String())
	}
	return stdout.String(), stderr.String(), code
}

func unknownAPIModels(baseURL, api string) string {
	return fmt.Sprintf(`{"providers":{"odd":{"baseUrl":%q,"apiKey":"k","api":%q,"models":[{"id":"m"}]}}}`, baseURL, api)
}

type unknownAPIMessage struct {
	API          string `json:"api"`
	StopReason   string `json:"stopReason"`
	ErrorMessage string `json:"errorMessage"`
}

func unknownAPITurnEnd(t *testing.T, output io.Reader) unknownAPIMessage {
	t.Helper()
	scanner := bufio.NewScanner(output)
	scanner.Buffer(make([]byte, 0, 1<<20), 64<<20)
	for scanner.Scan() {
		var event struct {
			Type    string            `json:"type"`
			Message unknownAPIMessage `json:"message"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &event); err == nil && event.Type == "turn_end" {
			return event.Message
		}
	}
	t.Fatalf("no turn_end event (%v)", scanner.Err())
	return unknownAPIMessage{}
}
