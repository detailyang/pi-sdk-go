//go:build !pig_strip_mcp

package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Pi-in-Go/PiG/internal/testbudget"
)

// The built-in MCP extension in the real binary: `builtin:mcp` is loaded in every mode (print, JSON, RPC) the way Pi's
// extensions/index.ts registers it, so the servers of `mcp.json` connect in the Session, their tools reach codemode and
// tool_search per exposure, the `mcp_servers` prompt section lists them, and a server that is slow to start does not hold
// the first prompt. The model is a local OpenAI-compatible endpoint the test scripts; the MCP server is a real stdio
// process (testdata/mcp-stdio-server.go).

// chatRequest is one request the binary sent to the scripted model.
type chatRequest struct {
	System   string
	Tools    []string
	Messages []map[string]any
	// Results are the contents of the tool messages.
	Results []string
}

type chatStep func(request chatRequest) chatReply

// chatReply is a model answer: text, or tool calls (name, JSON arguments).
type chatReply struct {
	Text  string
	Calls [][2]string
}

func chatText(text string) chatStep {
	return func(chatRequest) chatReply { return chatReply{Text: text} }
}

func chatCall(name string, arguments map[string]any) chatStep {
	raw, _ := json.Marshal(arguments)
	return func(chatRequest) chatReply { return chatReply{Calls: [][2]string{{name, string(raw)}}} }
}

// scriptedChatServer serves /v1/chat/completions, answering request n with steps[n] and recording the requests.
type scriptedChatServer struct {
	URL string

	mu       sync.Mutex
	steps    []chatStep
	requests []chatRequest
}

func (s *scriptedChatServer) recorded() []chatRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

func startScriptedChatServer(t *testing.T, steps ...chatStep) *scriptedChatServer {
	t.Helper()
	s := &scriptedChatServer{steps: steps}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []map[string]any `json:"messages"`
			Tools    []struct {
				Function struct {
					Name string `json:"name"`
				} `json:"function"`
			} `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		request := chatRequest{Messages: body.Messages}
		for _, tool := range body.Tools {
			request.Tools = append(request.Tools, tool.Function.Name)
		}
		for _, message := range body.Messages {
			content, _ := message["content"].(string)
			switch message["role"] {
			case "system", "developer":
				request.System += content
			case "tool":
				request.Results = append(request.Results, content)
			}
		}
		s.mu.Lock()
		index := len(s.requests)
		s.requests = append(s.requests, request)
		s.mu.Unlock()
		reply := chatReply{Text: "no scripted answer"}
		if index < len(s.steps) {
			reply = s.steps[index](request)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		chunk := func(delta map[string]any, finish any) {
			data, _ := json.Marshal(map[string]any{"id": "chatcmpl-1", "object": "chat.completion.chunk", "created": 0, "model": "test", "choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}})
			_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
		}
		if len(reply.Calls) > 0 {
			for i, call := range reply.Calls {
				chunk(map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"index": i, "id": fmt.Sprintf("call_%d_%d", index, i), "type": "function", "function": map[string]any{"name": call[0], "arguments": call[1]}}}}, nil)
			}
			chunk(map[string]any{}, "tool_calls")
		} else {
			chunk(map[string]any{"role": "assistant", "content": reply.Text}, nil)
			chunk(map[string]any{}, "stop")
		}
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(server.Close)
	s.URL = server.URL + "/v1"
	return s
}

type mcpBinaryServer struct {
	name   string
	config map[string]any
	// env is the environment of the server process.
	env map[string]string
}

type mcpBinaryRun struct {
	mode    string
	servers []mcpBinaryServer
	steps   []chatStep
	// prompt is the user message. In RPC mode, prompts are sent one after the other, each after the agent settled.
	prompt  string
	prompts []string
	// extensions are loaded with -e; each gets MCP_REGISTER_COMMAND (the fixture server) and MCP_REGISTER_LOG in its environment.
	extensions []string
	// projectConfig puts the servers in the project's `<config dir>/mcp.json` instead of the global one; trustProject stores a
	// decision that trusts the project before the run.
	projectConfig bool
	trustProject  bool
	// args are added to the command line.
	args []string
}

type mcpBinaryResult struct {
	chat   *scriptedChatServer
	output string
	log    []string
	// started has one `<server>:start` line for each server process that started.
	started []string
}

// driveRPCPrompts starts cmd in RPC mode and sends each prompt after the agent settled from the one before, then closes
// stdin so the runtime disposes as it does at input end (rpc-mode.ts).
func driveRPCPrompts(t *testing.T, cmd *exec.Cmd, prompts []string, output *strings.Builder) {
	t.Helper()
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	settled := make(chan struct{}, len(prompts))
	var mu sync.Mutex
	go func() {
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(nil, 16<<20)
		for scanner.Scan() {
			mu.Lock()
			output.WriteString(scanner.Text() + "\n")
			mu.Unlock()
			var event struct {
				Type string `json:"type"`
			}
			if json.Unmarshal(scanner.Bytes(), &event) == nil && event.Type == "agent_settled" {
				settled <- struct{}{}
			}
		}
	}()
	for i, prompt := range prompts {
		command, _ := json.Marshal(map[string]any{"id": fmt.Sprint(i), "type": "prompt", "message": prompt})
		if _, err := fmt.Fprintf(stdin, "%s\n", command); err != nil {
			t.Fatal(err)
		}
		select {
		case <-settled:
		case <-time.After(testbudget.Wait(t)):
			_ = cmd.Process.Kill()
			mu.Lock()
			defer mu.Unlock()
			t.Fatalf("the agent did not settle after prompt %d\nstdout:\n%s\nstderr:\n%s", i, output.String(), stderr.String())
		}
	}
	_ = stdin.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("rpc mode: %v\n%s", err, stderr.String())
	}
}

// The tool of the `docs` server, called as a codemode script calls it.
const docsSearchScript = `return (await tools.mcp__docs__search({ query: "q" })).content[0].text;`
