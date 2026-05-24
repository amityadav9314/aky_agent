package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Client represents any MCP client connection (Stdio or HTTP/SSE).
type Client interface {
	Start(ctx context.Context) error
	Close() error
	ListTools(ctx context.Context) ([]MCPToolDefinition, error)
	CallTool(ctx context.Context, name string, args map[string]any) (*CallToolResult, error)
}

// StdioClient handles communication with an external MCP server via stdio.
type StdioClient struct {
	command string
	args    []string

	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser

	stdinMu   sync.Mutex
	pendingMu sync.Mutex
	pending   map[string]chan *JSONRPCResponse
	nextID    int64
	done      chan struct{}
}

// NewStdioClient initializes a new Stdio client.
func NewStdioClient(command string, args []string) *StdioClient {
	return &StdioClient{
		command: command,
		args:    args,
		pending: make(map[string]chan *JSONRPCResponse),
		done:    make(chan struct{}),
	}
}

// Start spawns the process, starts the read loop, and performs the initialization handshake.
func (c *StdioClient) Start(ctx context.Context) error {
	c.cmd = exec.Command(c.command, c.args...)

	var err error
	c.stdin, err = c.cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("failed to get stdin pipe: %w", err)
	}

	c.stdout, err = c.cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("failed to get stdout pipe: %w", err)
	}

	// Forward stderr to console so we can see error logs from the subprocess
	c.cmd.Stderr = os.Stderr

	// Prepend the directory of the command to PATH so npx can find the node binary sibling
	cmdDir := filepath.Dir(c.command)
	if cmdDir != "." {
		env := os.Environ()
		pathFound := false
		for i, e := range env {
			if strings.HasPrefix(e, "PATH=") {
				pathVal := strings.TrimPrefix(e, "PATH=")
				env[i] = fmt.Sprintf("PATH=%s:%s", cmdDir, pathVal)
				pathFound = true
				break
			}
		}
		if !pathFound {
			env = append(env, fmt.Sprintf("PATH=%s", cmdDir))
		}
		c.cmd.Env = env
	}

	// Start the server process
	if err := c.cmd.Start(); err != nil {
		return fmt.Errorf("failed to start mcp process: %w", err)
	}

	// Start asynchronous background reading of stdout
	go c.readLoop()

	// Perform initialize handshake
	if err := c.initialize(ctx); err != nil {
		c.Close()
		return fmt.Errorf("initialization handshake failed: %w", err)
	}

	return nil
}

// Close gracefully terminates the process.
func (c *StdioClient) Close() error {
	select {
	case <-c.done:
		return nil // already closed
	default:
		close(c.done)
	}

	// Close stdin pipe, which signals EOF to the subprocess, letting it exit cleanly
	if c.stdin != nil {
		c.stdin.Close()
	}

	// Wait or kill the process if it doesn't exit
	if c.cmd != nil && c.cmd.Process != nil {
		waitErr := make(chan error, 1)
		go func() {
			waitErr <- c.cmd.Wait()
		}()

		select {
		case <-waitErr:
			// exited cleanly
		case <-time.After(2 * time.Second):
			// force kill
			c.cmd.Process.Kill()
		}
	}

	// Notify and clean up all remaining pending requests
	c.pendingMu.Lock()
	for id, ch := range c.pending {
		close(ch)
		delete(c.pending, id)
	}
	c.pendingMu.Unlock()

	return nil
}

// readLoop runs in a background goroutine and reads server messages line-by-line.
func (c *StdioClient) readLoop() {
	scanner := bufio.NewScanner(c.stdout)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		var resp JSONRPCResponse
		if err := json.Unmarshal(line, &resp); err != nil {
			continue
		}

		idStr := fmt.Sprintf("%v", resp.ID)
		c.pendingMu.Lock()
		ch, ok := c.pending[idStr]
		if ok {
			delete(c.pending, idStr)
		}
		c.pendingMu.Unlock()

		if ok {
			ch <- &resp
		}
	}

	c.Close()
}

// sendRequest serializes and writes a JSON-RPC request to stdin, then waits for a response or timeout.
func (c *StdioClient) sendRequest(ctx context.Context, method string, params any, result interface{}) error {
	idVal := atomic.AddInt64(&c.nextID, 1)
	idStr := fmt.Sprintf("%d", idVal)

	req := JSONRPCRequest{
		JSONRPC: "2.0",
		ID:      idStr,
		Method:  method,
		Params:  params,
	}

	data, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	ch := make(chan *JSONRPCResponse, 1)

	c.pendingMu.Lock()
	c.pending[idStr] = ch
	c.pendingMu.Unlock()

	defer func() {
		c.pendingMu.Lock()
		delete(c.pending, idStr)
		c.pendingMu.Unlock()
	}()

	c.stdinMu.Lock()
	if c.stdin == nil {
		c.stdinMu.Unlock()
		return fmt.Errorf("client stdin is nil, process not started or closed")
	}
	_, err = c.stdin.Write(append(data, '\n'))
	c.stdinMu.Unlock()
	if err != nil {
		return fmt.Errorf("failed to write to process stdin: %w", err)
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.done:
		return fmt.Errorf("client was closed while waiting for response")
	case resp, ok := <-ch:
		if !ok {
			return fmt.Errorf("connection closed while waiting for response")
		}

		if resp.Error != nil {
			return fmt.Errorf("mcp error (code: %d): %s", resp.Error.Code, resp.Error.Message)
		}

		if result != nil {
			if err := json.Unmarshal(resp.Result, result); err != nil {
				return fmt.Errorf("failed to unmarshal response result: %w", err)
			}
		}
		return nil
	}
}

// sendNotification writes a one-way notification to stdin (no response expected).
func (c *StdioClient) sendNotification(method string, params any) error {
	req := JSONRPCRequest{
		JSONRPC: "2.0",
		Method:  method,
		Params:  params,
	}

	data, err := json.Marshal(req)
	if err != nil {
		return err
	}

	c.stdinMu.Lock()
	defer c.stdinMu.Unlock()
	if c.stdin == nil {
		return fmt.Errorf("client not started or closed")
	}

	_, err = c.stdin.Write(append(data, '\n'))
	return err
}

// initialize handshakes with the server.
func (c *StdioClient) initialize(ctx context.Context) error {
	params := InitializeParams{
		ProtocolVersion: "2024-11-05",
		Capabilities:    map[string]any{},
		ClientInfo: ImplementationInfo{
			Name:    "aky-agent",
			Version: "1.0.0",
		},
	}

	var result InitializeResult
	if err := c.sendRequest(ctx, "initialize", params, &result); err != nil {
		return err
	}

	return c.sendNotification("notifications/initialized", map[string]any{})
}

// ListTools retrieves the tools offered by the MCP server.
func (c *StdioClient) ListTools(ctx context.Context) ([]MCPToolDefinition, error) {
	var result ListToolsResult
	if err := c.sendRequest(ctx, "tools/list", map[string]any{}, &result); err != nil {
		return nil, err
	}
	return result.Tools, nil
}

// CallTool executes a tool on the MCP server.
func (c *StdioClient) CallTool(ctx context.Context, name string, args map[string]any) (*CallToolResult, error) {
	params := CallToolParams{
		Name:      name,
		Arguments: args,
	}

	var result CallToolResult
	if err := c.sendRequest(ctx, "tools/call", params, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
