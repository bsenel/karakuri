package cliagent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/providerquota"
)

// ClaudeCode is a CLIAgentAdapter that delegates tasks to the Claude Code CLI.
// It invokes:
//
//	claude --print --output-format=stream-json "<prompt>"
//
// inside the requested worktree. The stream-json reporter emits NDJSON events;
// we parse each line into a DelegateChunk so the loop can stream live output
// AND we accumulate a final DelegateOutput at completion.
type ClaudeCode struct {
	bin string // path to claude binary; "claude" by default
	// now is the clock quota resets are measured against; tests fix it. Nil
	// means time.Now.
	now func() time.Time
	// configDir is the CLI's configuration directory, whose projects/ holds the
	// session logs a quota's return time may be read from. Empty means the
	// CLI's own default, ~/.claude.
	configDir string
	// windows is the latest observation of each quota window, by name.
	quotaMu sync.Mutex
	windows map[string]providerquota.Window
}

func (c *ClaudeCode) clock() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

func NewClaudeCode(bin string) *ClaudeCode {
	if bin == "" {
		bin = "claude"
	}
	return &ClaudeCode{bin: bin}
}

// claudeEnv is what the Claude CLI needs to reach its provider: a key or
// gateway token, the gateway's address and headers, the model an unpinned run
// uses, and where its login is kept. CLAUDE_CODE_* is not here:
// procenv.ScrubNestedSession strips it.
var claudeEnv = []string{
	"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL",
	"ANTHROPIC_CUSTOM_HEADERS", "ANTHROPIC_MODEL", "CLAUDE_CONFIG_DIR",
}

func (c *ClaudeCode) Name() string { return "claude_code" }

func (c *ClaudeCode) Active() bool { return binaryAvailable(c.bin) }

func (c *ClaudeCode) Delegate(ctx context.Context, in DelegateInput) (DelegateOutput, error) {
	var out DelegateOutput
	var raw strings.Builder

	stream, err := c.Stream(ctx, in)
	if err != nil {
		return out, err
	}
	// Drain to close even after an error: Stream removes the per-run MCP
	// configuration, which holds the credential, before it closes the channel.
	var runErr error
	var sessionID string
	// Where each call sits in ToolUses, by id: several can be in flight, and
	// their results arrive in any order.
	calls := map[string]int{}
	for chunk := range stream {
		if runErr != nil {
			continue
		}
		// Counts are for the call's record, never part of what the run said.
		if chunk.Kind == "usage" {
			out.Usage = chunk.Usage
			continue
		}
		if chunk.Kind == "session" {
			sessionID = chunk.Content
			continue
		}
		raw.WriteString(chunk.Content)
		switch chunk.Kind {
		case "text":
			out.Summary += chunk.Content
		case "tool_use":
			if chunk.Tool != nil {
				if chunk.ToolUseID != "" {
					calls[chunk.ToolUseID] = len(out.ToolUses)
				}
				out.ToolUses = append(out.ToolUses, *chunk.Tool)
			}
		case "tool_result":
			// A call is reported before its outcome, so a failure is put on it
			// here; the use stays, as it was still made. A result's Tool.Name is
			// the id of its call.
			if chunk.Tool != nil && !chunk.Tool.OK {
				if i, ok := calls[chunk.Tool.Name]; ok {
					out.ToolUses[i].OK = false
				}
			}
		case "error":
			if chunk.Err != nil {
				runErr = withOutputTail(chunk.Err, out.Summary)
			}
		}
	}
	if runErr != nil {
		return out, classifyClaudeExit(runErr, c.clock(), c.sessionLog(in.WorktreePath, sessionID))
	}
	out.RawOutput = raw.String()
	return out, nil
}

func (c *ClaudeCode) Stream(ctx context.Context, in DelegateInput) (<-chan DelegateChunk, error) {
	if in.MCP != nil && len(in.MCP.Tools) == 0 {
		return nil, fmt.Errorf("claude_code: MCP server %q attached with no tool: nothing would be allowed", in.MCP.ServerName)
	}

	allowed := in.AllowedTools
	if in.MCP != nil {
		allowed = append([]string{}, in.AllowedTools...)
		for _, tool := range in.MCP.Tools {
			allowed = append(allowed, "mcp__"+in.MCP.ServerName+"__"+tool)
		}
	}
	args := []string{"--print", "--output-format=stream-json", "--verbose"}
	if in.Model != "" {
		args = append(args, "--model="+in.Model)
	}
	if len(allowed) > 0 {
		args = append(args, "--allowed-tools="+strings.Join(allowed, ","))
	}
	if len(in.DisallowedTools) > 0 {
		args = append(args, "--disallowed-tools="+strings.Join(in.DisallowedTools, ","))
	}

	ch := make(chan DelegateChunk, 16)
	go func() {
		defer close(ch)

		if in.MCP != nil {
			dir, path, err := writeClaudeMCPConfig(in.MCP)
			if dir != "" {
				// The file holds the run's credential: it goes when the run does, on every path.
				defer func() { _ = os.RemoveAll(dir) }()
			}
			if err != nil {
				ch <- DelegateChunk{Kind: "error", Err: fmt.Errorf("claude_code: %w", err)}
				return
			}
			args = append(args, "--mcp-config", path, "--strict-mcp-config")
		}
		args = append(args, in.Prompt)

		in.providerEnv = claudeEnv
		var said strings.Builder
		exitCode, stderr, err := runStreaming(ctx, in, c.bin, args, func(line string) {
			c.observeRateLimit(line)
			parseClaudeStreamLine(line, &said, ch)
		})

		if err != nil {
			ch <- DelegateChunk{Kind: "error", Err: fmt.Errorf("claude_code: %w (stderr: %s)", err, stderr)}
			return
		}
		if exitCode != 0 {
			ch <- DelegateChunk{Kind: "error", Err: &claudeExitError{code: exitCode, stderr: stderr}}
		}
		ch <- DelegateChunk{Kind: "done"}
	}()
	return ch, nil
}

// writeClaudeMCPConfig writes the one-server MCP configuration for one run
// into a fresh directory under os.TempDir() (0700, file 0600), so the token
// reaches the CLI through neither argv nor the environment and never lands in
// the worktree. The caller removes dir whenever it is non-empty.
//
// Verified 2026-10-10 by running the real claude binary: --mcp-config with this
// JSON shape ({"mcpServers": {<name>: {"type": "http", "url", "headers"}}})
// and --strict-mcp-config are accepted, and the server is connected (the CLI
// received its instructions).
//
// NOT YET SHOWN: the mcp__<server>__<tool> naming used in the allow-list. No
// tool was offered in that run, because Karakuri's server refused the client's
// post-handshake requests (a handshake-era MCP-Protocol-Version header was
// routed to the modern ladder; fixed in mcp.IsModernRequest in the same pull
// request). The end-to-end rerun with the real binary is pending.
func writeClaudeMCPConfig(m *MCPAttachment) (dir, path string, err error) {
	type server struct {
		Type    string            `json:"type"`
		URL     string            `json:"url"`
		Headers map[string]string `json:"headers"`
	}
	body, err := json.Marshal(map[string]map[string]server{
		"mcpServers": {m.ServerName: {
			Type:    "http",
			URL:     m.URL,
			Headers: map[string]string{"Authorization": "Bearer " + m.Token},
		}},
	})
	if err != nil {
		return "", "", fmt.Errorf("encode MCP configuration: %w", err)
	}
	dir, err = os.MkdirTemp("", "karakuri-mcp-")
	if err != nil {
		return "", "", fmt.Errorf("create MCP configuration directory: %w", err)
	}
	path = filepath.Join(dir, "mcp.json")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		return dir, "", fmt.Errorf("write MCP configuration: %w", err)
	}
	return dir, path, nil
}

// parseClaudeStreamLine inspects one NDJSON line from `claude --output-format=stream-json`
// and emits one or more DelegateChunks. Claude Code's event shape (paraphrased):
//
//	{"type": "system", "subtype": "init", ...}
//	{"type": "assistant", "message": {"content": [
//	    {"type": "text", "text": "..."},
//	    {"type": "tool_use", "id": "...", "name": "...", "input": {...}}
//	]}}
//	{"type": "user", "message": {"content": [
//	    {"type": "tool_result", "tool_use_id": "...", "content": "..."}
//	]}}
//	{"type": "result", "result": "...", "subtype": "success"}
//
// Unknown shapes are silently swallowed so a CLI format change degrades the
// adapter rather than crashing the loop.
// exitOutputTailBytes bounds how much of a failed run's output its error
// carries: enough for the CLI's closing message, short enough for one audit row.
const exitOutputTailBytes = 500

// withOutputTail adds the end of what the run printed to its error. A usage
// limit exits 1 with nothing on stderr; its reason is only in the output, and
// without this the audit log said "exit 1 (stderr: )".
func withOutputTail(err error, output string) error {
	tail := strings.TrimSpace(output)
	if tail == "" {
		return err
	}
	if len(tail) > exitOutputTailBytes {
		start := len(tail) - exitOutputTailBytes
		for start < len(tail) && !utf8.RuneStart(tail[start]) {
			start++
		}
		tail = "..." + tail[start:]
	}
	return fmt.Errorf("%w; last output: %s", err, tail)
}

// said holds the assistant text of the run so far: each block starts on a line
// of its own, and the closing result, which repeats the last one, is not
// emitted again.
func parseClaudeStreamLine(line string, said *strings.Builder, ch chan<- DelegateChunk) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	var evt claudeEvent
	if err := json.Unmarshal([]byte(line), &evt); err != nil {
		// Not JSON — surface raw text so callers can still see CLI output.
		ch <- DelegateChunk{Kind: "text", Content: line + "\n"}
		return
	}
	switch evt.Type {
	case "system":
		if evt.Subtype == "init" && evt.SessionID != "" {
			ch <- DelegateChunk{Kind: "session", Content: evt.SessionID}
		}
	case "assistant":
		for _, block := range evt.Message.Content {
			switch block.Type {
			case "text":
				if block.Text != "" {
					text := block.Text
					if s := said.String(); s != "" && !strings.HasSuffix(s, "\n") {
						text = "\n" + text
					}
					said.WriteString(text)
					ch <- DelegateChunk{Kind: "text", Content: text}
				}
			case "tool_use":
				ch <- DelegateChunk{Kind: "tool_use", ToolUseID: block.ID, Tool: &ToolUse{
					Name: block.Name, Input: block.Input, OK: true,
				}}
			}
		}
	case "user":
		// tool_result blocks live inside user messages; surface them so callers
		// know whether a tool succeeded.
		for _, block := range evt.Message.Content {
			if block.Type == "tool_result" {
				ch <- DelegateChunk{Kind: "tool_result", Tool: &ToolUse{
					Name:   block.ToolUseID,
					Result: stringifyContent(block.Content),
					OK:     !block.IsError,
				}}
			}
		}
	case "result":
		if usage, ok := claudeTokenUsage(evt.Usage); ok {
			ch <- DelegateChunk{Kind: "usage", Usage: usage}
		}
		// The closing line repeats the last assistant text; emitted only when
		// it says something no assistant block did, as a refusal to run does.
		if evt.Result != "" && !strings.HasSuffix(strings.TrimSpace(said.String()), strings.TrimSpace(evt.Result)) {
			ch <- DelegateChunk{Kind: "text", Content: evt.Result}
		}
	}
}

type claudeEvent struct {
	Type    string        `json:"type"`
	Message claudeMessage `json:"message,omitempty"`
	Result  string        `json:"result,omitempty"`
	Subtype string        `json:"subtype,omitempty"`
	// SessionID is on the stream's init line; it names the session log.
	SessionID string `json:"session_id,omitempty"`
	// Usage is on the closing result line. Raw, so a shape this does not know
	// leaves the counts unknown instead of failing the line.
	Usage json.RawMessage `json:"usage,omitempty"`
}

// claudeTokenUsage reads the counts of a result event's usage. A count that is
// not there stays nil. Usage that cannot be decoded is dropped whole, because a
// field of the wrong type would otherwise read as 0.
func claudeTokenUsage(raw json.RawMessage) (environment.TokenUsage, bool) {
	var u struct {
		InputTokens      *int `json:"input_tokens"`
		CacheReadTokens  *int `json:"cache_read_input_tokens"`
		CacheWriteTokens *int `json:"cache_creation_input_tokens"`
		OutputTokens     *int `json:"output_tokens"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &u) != nil {
		return environment.TokenUsage{}, false
	}
	return environment.TokenUsage{
		InputTokens: u.InputTokens, CacheReadTokens: u.CacheReadTokens,
		CacheWriteTokens: u.CacheWriteTokens, OutputTokens: u.OutputTokens,
	}, true
}

type claudeMessage struct {
	Content []claudeBlock `json:"content"`
}

type claudeBlock struct {
	Type      string         `json:"type"`
	Text      string         `json:"text,omitempty"`
	ID        string         `json:"id,omitempty"` // a tool_use block's own
	Name      string         `json:"name,omitempty"`
	Input     map[string]any `json:"input,omitempty"`
	ToolUseID string         `json:"tool_use_id,omitempty"`
	Content   any            `json:"content,omitempty"` // tool_result can be string or []block
	IsError   bool           `json:"is_error,omitempty"`
}

func stringifyContent(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	// Could be array of blocks for nested content; serialize defensively.
	if b, err := json.Marshal(v); err == nil {
		return string(b)
	}
	return ""
}
