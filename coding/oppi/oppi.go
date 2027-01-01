// SPDX-License-Identifier: MIT

// Package oppi is the Go form of Oppi (https://github.com/huggingface/oppi), a Pi extension that rebuilds Pi's four default tools and its system
// prompt from what failed in the trajectories of a coding-agent leaderboard. A program adds it to a session:
//
//	cli.EmbeddedSession{Extensions: []extension.InlineExtension{oppi.Extension(oppi.Options{})}}
//
// pig additive (D672): Pi has no such tools. Nothing loads the extension unless a program names it.
package oppi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/Pi-in-Go/PiG/agent"
	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding/extension"
	"github.com/Pi-in-Go/PiG/internal/codingagent/tools"
)

const (
	defaultTimeout     = 300 * time.Second // pig additive (D672): oppi's OPPI_BASH_TIMEOUT.
	maxTimeout         = 24 * time.Hour    // pig additive (D672): oppi's MAX_TIMEOUT_S.
	defaultOutputBytes = 12_000
	diffBytes          = 3_000
	progressBytes      = 8 << 10
	// slowCommand is the run time from which the result states it.
	slowCommand = 30 * time.Second // pig additive (D672): oppi states the time of a command from 30 seconds.
	// structuredBytes bounds the output a codemode script receives, as in Pi's bash tool.
	structuredBytes = 1 << 20
)

// Options changes the defaults. The zero value is Oppi's behavior.
type Options struct {
	// BashTimeout applies to a command without a timeout of its own; zero is 300 seconds.
	BashTimeout time.Duration
	// MaxOutputBytes is how much output a bash result holds; zero is 12000.
	MaxOutputBytes int
	// OutputDir holds the full output of commands whose result was cut; empty is the temporary directory of the system.
	OutputDir string
	// BinDir is prepended to the PATH of commands. The bin directory of the agent directory has the rg and fd that the session downloaded.
	BinDir string
	// KeepSystemPrompt leaves the session's system prompt as it is. Oppi's tells the model that nobody will answer questions, which is wrong for a
	// session with a user.
	KeepSystemPrompt bool
}

// Extension replaces the bash, read, edit and write tools of a session, and its system prompt unless the session has a custom one.
func Extension(options Options) extension.NamedInlineExtension {
	if options.BashTimeout <= 0 {
		options.BashTimeout = defaultTimeout
	}
	options.BashTimeout = min(options.BashTimeout, maxTimeout)
	if options.MaxOutputBytes <= 0 {
		options.MaxOutputBytes = defaultOutputBytes
	}
	return extension.NamedInlineExtension{Name: "oppi", Factory: func(pi extension.API) error {
		s := &session{Options: options, settings: pi.GetSettings}
		for _, define := range []func() (extension.ToolDefinition, error){s.bash, s.read, s.edit, s.write} {
			definition, err := define()
			if err != nil {
				return err
			}
			pi.RegisterTool(definition)
		}
		pi.OnBeforeAgentStart(s.beforeAgentStart)
		return nil
	}}
}

// session is the extension in one session.
type session struct {
	Options
	settings func() extension.Settings
	// cwd is the working directory of the current run, which orders parallel edits by file.
	cwd atomic.Pointer[string]
}

func (s *session) setting(path ...string) any {
	var value any = s.settings()
	for _, name := range path {
		object, _ := value.(map[string]any)
		value = object[name]
	}
	return value
}

func (s *session) timeoutText() string {
	return strconv.FormatFloat(s.BashTimeout.Seconds(), 'f', -1, 64) + "s"
}

func (s *session) beforeAgentStart(ctx context.Context, event extension.BeforeAgentStartEvent) (extension.BeforeAgentStartEventResult, error) {
	cwd := event.SystemPromptOptions.Cwd
	s.cwd.Store(&cwd)
	// A custom prompt replaces the preamble and the sections about tools and documentation. Project instructions, skills and appended text stay.
	if options := extension.BeforeAgentStartOptions(ctx); options != nil && !s.KeepSystemPrompt && options.CustomPrompt == "" && !options.CustomPromptSet {
		options.CustomPrompt = s.systemPrompt(cwd, options.SelectedTools)
	}
	return extension.BeforeAgentStartEventResult{}, nil
}

func (s *session) systemPrompt(cwd string, active []string) string {
	lines := []string{"You are an autonomous coding agent working in a terminal. No one will answer questions: work until the task is fully done, verify the result, then reply with a short summary.", "", "Tools:"}
	for _, tool := range []struct{ name, text string }{
		{"bash", fmt.Sprintf(`each call runs in a fresh shell in %s (cd does not carry over). A command is stopped after %s unless you pass a larger timeout (seconds). Output over %d bytes keeps its start and end; the full output is saved to a file.
- Start servers and long jobs in the background: nohup CMD > /tmp/NAME.log 2>&1 & . They keep running after the call returns and after you finish.`, strings.ReplaceAll(cwd, `\`, "/"), s.timeoutText(), s.MaxOutputBytes)},
		{"read", "view a file (offset/limit for long ones) or an image."},
		{"edit", "exact-text replacements in one file; put several changes to a file in one call."},
		{"write", "create or overwrite a file."},
	} {
		if slices.Contains(active, tool.name) {
			lines = append(lines, "- "+tool.name+": "+tool.text)
		}
	}
	return strings.Join(append(lines, "", "Use the facts the task and its files give you (dates, versions, paths, data) over your own assumptions."), "\n")
}

func text(format string, args ...any) []ai.ToolResultMessageContent {
	return []ai.ToolResultMessageContent{ai.TextContent{Text: fmt.Sprintf(format, args...)}}
}

func (s *session) bash() (extension.ToolDefinition, error) {
	definition, err := tools.BuiltinToolDefinition(tools.CreateBashTool("", nil))
	definition.Description = fmt.Sprintf("Run a bash command in a fresh shell in the working directory and return its combined stdout and stderr. Stopped after %s unless timeout is set; most background jobs (cmd > log 2>&1 &) keep running. Output over %d bytes keeps the start and end, and the full output is saved to a file.", s.timeoutText(), s.MaxOutputBytes)
	definition.Parameters = json.RawMessage(fmt.Sprintf(`{"type":"object","required":["command"],"properties":{"command":{"type":"string","description":"Bash command to run"},"timeout":{"type":"number","description":"Seconds before the command is stopped (default %s)"}}}`, strings.TrimSuffix(s.timeoutText(), "s")))
	definition.PrepareArguments = prepareBash
	definition.Execute = s.runBash
	return definition, err
}

func (s *session) runBash(ctx context.Context, _ string, params json.RawMessage, onUpdate extension.AgentToolUpdateCallback) (extension.AgentToolResult, error) {
	var input struct {
		Command string   `json:"command"`
		Timeout *float64 `json:"timeout"`
	}
	if err := json.Unmarshal(params, &input); err != nil {
		return extension.AgentToolResult{}, fmt.Errorf("bash: invalid params: %w", err)
	}
	shell := tools.ForegroundShell{Command: input.Command, BinDir: s.BinDir, OutputDir: s.OutputDir, Timeout: s.BashTimeout}
	if input.Timeout != nil {
		if !(*input.Timeout > 0) {
			return extension.AgentToolResult{}, fmt.Errorf("Invalid timeout %v: give a positive number of seconds (default %s, max %.0f).", *input.Timeout, strings.TrimSuffix(s.timeoutText(), "s"), maxTimeout.Seconds())
		}
		shell.Timeout = time.Duration(min(*input.Timeout, maxTimeout.Seconds()) * float64(time.Second))
	}
	shell.ShellPath, _ = s.setting("shellPath").(string)
	if prefix, _ := s.setting("shellCommandPrefix").(string); prefix != "" {
		shell.Command = prefix + "\n" + shell.Command
	}
	if agent.ToolUpdatesObserved(ctx, onUpdate) {
		onUpdate(extension.AgentToolResult{Content: []ai.ToolResultMessageContent{}})
		shell.Progress = func(output *os.File, size int64) {
			from := max(size-progressBytes, 0)
			tail, _ := io.ReadAll(io.NewSectionReader(output, from, size-from))
			onUpdate(extension.AgentToolResult{Content: text("%s", collapseCarriageReturns(strings.ToValidUTF8(string(tail), "")))})
		}
	}
	run, err := shell.Run(ctx)
	if err != nil {
		return extension.AgentToolResult{}, err
	}
	path, keep := run.Output.Name(), false
	defer func() {
		_ = run.Output.Close()
		if !keep {
			_ = os.Remove(path)
		}
	}()
	// Background jobs may still write: the result is what there is now.
	info, err := run.Output.Stat()
	if err != nil {
		return extension.AgentToolResult{}, err
	}
	output, err := readCapture(run.Output, info.Size(), max(outputWindow, int64(s.MaxOutputBytes)))
	if err != nil {
		return extension.AgentToolResult{}, err
	}
	body, clipped := output.clip(s.MaxOutputBytes, path)
	details := &tools.BashDetails{}
	if keep = clipped; keep {
		details.FullOutputPath = path
	}
	if body = strings.TrimRight(body, "\n"); strings.TrimSpace(body) == "" {
		body = "(no output)"
	}
	result := extension.AgentToolResult{Details: details, IsError: run.Aborted || run.TimedOut || run.ExitCode != 0}
	var notes []string
	switch {
	case run.Aborted:
		notes = append(notes, "[command aborted]")
	case run.TimedOut:
		notes = append(notes, fmt.Sprintf("[timed out after %s: the command was stopped; background jobs it started may have stopped too, so check any you need. If it needs longer, run it again with a larger timeout (seconds), or in the background (nohup CMD > /tmp/NAME.log 2>&1 &) and check the log.]", seconds(shell.Timeout)))
	case run.ExitCode != 0:
		notes = append(notes, fmt.Sprintf("[exit code %d]", run.ExitCode))
	}
	if !run.TimedOut && run.Elapsed >= slowCommand {
		notes = append(notes, fmt.Sprintf("[took %s]", seconds(run.Elapsed)))
	}
	if len(notes) > 0 {
		body += "\n" + strings.Join(notes, " ")
	}
	result.Content = text("%s", body)
	if !run.Aborted && !run.TimedOut {
		full, cut := output.clip(structuredBytes, path)
		structured := struct {
			Output    string  `json:"output"`
			Truncated bool    `json:"truncated"`
			Path      string  `json:"full_output_path,omitempty"`
			ExitCode  int     `json:"exit_code"`
			Seconds   float64 `json:"wall_time_seconds"`
		}{Output: full, Truncated: cut, ExitCode: run.ExitCode, Seconds: math.Round(run.Elapsed.Seconds()*10) / 10}
		if cut {
			structured.Path, keep = path, true
		}
		if result.StructuredContent, err = json.Marshal(structured); err != nil {
			return extension.AgentToolResult{}, err
		}
	}
	return result, nil
}

func seconds(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	d = d.Round(time.Second)
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}

func (s *session) read() (extension.ToolDefinition, error) {
	definition, err := tools.BuiltinToolDefinition(tools.CreateReadTool("", nil))
	definition.PrepareArguments = prepareRead
	definition.Execute = func(ctx context.Context, id string, params json.RawMessage, onUpdate extension.AgentToolUpdateCallback) (extension.AgentToolResult, error) {
		options := &tools.ReadToolOptions{}
		if resize, ok := s.setting("images", "autoResize").(bool); ok {
			options.AutoResizeImages = &resize
		}
		return tools.CreateReadTool("", options).Execute(ctx, id, params, onUpdate)
	}
	return definition, err
}

func (s *session) edit() (extension.ToolDefinition, error) {
	tool := tools.CreateEditTool("", nil)
	definition, err := tools.BuiltinToolDefinition(tool)
	definition.Description = "Edit one file by exact text replacement. Each edits[].oldText must match exactly once in the original file (keep it small but unique); edits must not overlap. Put all changes to one file in a single call. The result shows the changed lines."
	definition.PrepareArguments = func(raw json.RawMessage) (json.RawMessage, error) { return prepareEdit(raw, tool.PrepareArguments) }
	definition.ReserveCallOrder = s.reserve(func(cwd string) agent.QueueOrderable { return tools.CreateEditTool(cwd, nil) })
	definition.Execute = func(ctx context.Context, id string, params json.RawMessage, onUpdate extension.AgentToolUpdateCallback) (extension.AgentToolResult, error) {
		result, err := tool.Execute(ctx, id, params, onUpdate)
		details, ok := result.Details.(*tools.EditToolDetails)
		if err != nil || result.IsError || !ok {
			return result, err
		}
		var input struct {
			Path  string            `json:"path"`
			Edits []json.RawMessage `json:"edits"`
		}
		_ = json.Unmarshal(params, &input)
		diff := details.Diff
		if len(diff) > diffBytes {
			end := diffBytes
			for end > 0 && !utf8.RuneStart(diff[end]) {
				end--
			}
			diff = diff[:end] + "\n[... diff cut; read the file to see the rest]"
		}
		result.Content = text("Edited %s (%s). Changed lines (- old, + new):\n%s", input.Path, count(len(input.Edits), "replacement"), diff)
		return result, nil
	}
	return definition, err
}

func (s *session) write() (extension.ToolDefinition, error) {
	tool := tools.CreateWriteTool("", nil)
	definition, err := tools.BuiltinToolDefinition(tool)
	definition.PrepareArguments = prepareWrite
	definition.ReserveCallOrder = s.reserve(func(cwd string) agent.QueueOrderable { return tools.CreateWriteTool(cwd, nil) })
	definition.Execute = func(ctx context.Context, id string, params json.RawMessage, onUpdate extension.AgentToolUpdateCallback) (extension.AgentToolResult, error) {
		result, err := tool.Execute(ctx, id, params, onUpdate)
		if err != nil || result.IsError {
			return result, err
		}
		var input struct{ Path, Content string }
		_ = json.Unmarshal(params, &input)
		result.Content = text("Wrote %s (%s, %s).", input.Path, count(countLines(input.Content), "line"), count(len(input.Content), "byte"))
		return result, nil
	}
	return definition, err
}

// reserve keeps parallel edits and writes of one file in call order, as the session does for its own tools. The tool and the session both release.
func (s *session) reserve(tool func(cwd string) agent.QueueOrderable) func(json.RawMessage) *extension.CallOrder {
	return func(params json.RawMessage) *extension.CallOrder {
		cwd := s.cwd.Load()
		if cwd == nil {
			return nil
		}
		ticket, ok := tool(*cwd).ReserveMutationOrder(params)
		if !ok {
			return nil
		}
		return &extension.CallOrder{Wait: ticket.Wait, Release: sync.OnceFunc(ticket.Release)}
	}
}

func count(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return strconv.Itoa(n) + " " + noun
}
