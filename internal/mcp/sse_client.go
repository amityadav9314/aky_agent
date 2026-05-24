package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// SSEClient handles communication with a remote MCP server via HTTP and SSE.
type SSEClient struct {
	sseURL       string
	postURL      string
	httpClient   *http.Client

	pendingMu    sync.Mutex
	pending      map[string]chan *JSONRPCResponse
	nextID       int64
	done         chan struct{}

	endpointChan chan struct{} // Closed when postURL is discovered
	headers      map[string]string
}

// NewSSEClient initializes a new SSE client.
func NewSSEClient(sseURL string) *SSEClient {
	return &SSEClient{
		sseURL:       sseURL,
		httpClient:   &http.Client{Timeout: 0},
		pending:      make(map[string]chan *JSONRPCResponse),
		done:         make(chan struct{}),
		endpointChan: make(chan struct{}),
		headers:      make(map[string]string),
	}
}

// SetHeader sets a custom HTTP header to be sent with all requests.
func (c *SSEClient) SetHeader(key, value string) {
	c.pendingMu.Lock()
	defer c.pendingMu.Unlock()
	c.headers[key] = value
}

// Start opens the SSE stream, waits for the POST endpoint to be sent, and completes initialization.
func (c *SSEClient) Start(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.sseURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	c.pendingMu.Lock()
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}
	c.pendingMu.Unlock()

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to connect to sse stream: %w", err)
	}

	if resp.StatusCode == http.StatusMethodNotAllowed || resp.StatusCode == http.StatusNotFound {
		// Pure Streamable HTTP server (no persistent GET SSE stream)
		resp.Body.Close()
		c.postURL = c.sseURL
		close(c.endpointChan)
	} else if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return fmt.Errorf("sse stream returned status: %s", resp.Status)
	} else {
		// Standard SSE stream, read in background
		go c.readLoop(resp.Body)
	}

	// Wait for POST endpoint URL to be received or resolved
	select {
	case <-ctx.Done():
		c.Close()
		return ctx.Err()
	case <-c.endpointChan:
		// postURL is populated, proceed
	}

	// Run initialize handshake
	if err := c.initialize(ctx); err != nil {
		c.Close()
		return fmt.Errorf("sse initialization failed: %w", err)
	}

	return nil
}

// Close closes the client.
func (c *SSEClient) Close() error {
	select {
	case <-c.done:
		return nil
	default:
		close(c.done)
	}

	c.pendingMu.Lock()
	for id, ch := range c.pending {
		close(ch)
		delete(c.pending, id)
	}
	c.pendingMu.Unlock()

	return nil
}

// readLoop reads the Server-Sent Events stream line-by-line.
func (c *SSEClient) readLoop(body io.ReadCloser) {
	defer body.Close()

	reader := bufio.NewReader(body)
	var eventType string

	for {
		select {
		case <-c.done:
			return
		default:
		}

		line, err := reader.ReadString('\n')
		if err != nil {
			c.Close()
			return
		}

		line = strings.TrimSpace(line)
		if line == "" {
			eventType = ""
			continue
		}

		if strings.HasPrefix(line, "event:") {
			eventType = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			continue
		}

		if strings.HasPrefix(line, "data:") {
			data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))

			switch eventType {
			case "endpoint":
				c.pendingMu.Lock()
				u, err := url.Parse(data)
				if err == nil && !u.IsAbs() {
					base, _ := url.Parse(c.sseURL)
					data = base.ResolveReference(u).String()
				}
				c.postURL = data

				select {
				case <-c.endpointChan:
				default:
					close(c.endpointChan)
				}
				c.pendingMu.Unlock()

			case "message":
				var resp JSONRPCResponse
				if err := json.Unmarshal([]byte(data), &resp); err == nil {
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
			}
		}
	}
}

// sendRequest sends a JSON-RPC request as an HTTP POST and waits for a response.
func (c *SSEClient) sendRequest(ctx context.Context, method string, params any, result interface{}) error {
	idVal := atomic.AddInt64(&c.nextID, 1)
	idStr := fmt.Sprintf("%d", idVal)

	req := JSONRPCRequest{
		JSONRPC: "2.0",
		ID:      idStr,
		Method:  method,
		Params:  params,
	}

	bodyBytes, err := json.Marshal(req)
	if err != nil {
		return err
	}

	ch := make(chan *JSONRPCResponse, 1)
	c.pendingMu.Lock()
	c.pending[idStr] = ch
	postURL := c.postURL
	c.pendingMu.Unlock()

	defer func() {
		c.pendingMu.Lock()
		delete(c.pending, idStr)
		c.pendingMu.Unlock()
	}()

	// Send POST request
	postReq, err := http.NewRequestWithContext(ctx, http.MethodPost, postURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return err
	}
	postReq.Header.Set("Content-Type", "application/json")
	postReq.Header.Set("Accept", "application/json, text/event-stream")
	c.pendingMu.Lock()
	for k, v := range c.headers {
		postReq.Header.Set(k, v)
	}
	c.pendingMu.Unlock()

	postResp, err := http.DefaultClient.Do(postReq)
	if err != nil {
		return fmt.Errorf("failed to send post request: %w", err)
	}
	defer postResp.Body.Close()

	// If response is text/event-stream, read the event stream directly from response body (Streamable HTTP)
	contentType := postResp.Header.Get("Content-Type")
	if strings.Contains(contentType, "text/event-stream") {
		reader := bufio.NewReader(postResp.Body)
		var eventType string
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				if err == io.EOF {
					break
				}
				return fmt.Errorf("failed to read streamed post response: %w", err)
			}
			line = strings.TrimSpace(line)
			if line == "" {
				eventType = ""
				continue
			}
			if strings.HasPrefix(line, "event:") {
				eventType = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
				continue
			}
			if strings.HasPrefix(line, "data:") {
				data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
				if eventType == "message" || eventType == "" {
					var resp JSONRPCResponse
					if err := json.Unmarshal([]byte(data), &resp); err != nil {
						return fmt.Errorf("failed to unmarshal streamed post response: %w", err)
					}
					if resp.Error != nil {
						return fmt.Errorf("mcp error (code: %d): %s", resp.Error.Code, resp.Error.Message)
					}
					if result != nil {
						if err := json.Unmarshal(resp.Result, result); err != nil {
							return err
						}
					}
					return nil // Success!
				}
			}
		}
		return fmt.Errorf("streamed post response ended without a message event")
	}

	// Fallback: If not event-stream (legacy SSE), check POST status and wait for GET stream response
	if postResp.StatusCode != http.StatusAccepted && postResp.StatusCode != http.StatusOK {
		return fmt.Errorf("post request returned status: %s", postResp.Status)
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.done:
		return fmt.Errorf("client was closed")
	case resp, ok := <-ch:
		if !ok {
			return fmt.Errorf("connection closed")
		}
		if resp.Error != nil {
			return fmt.Errorf("mcp error (code: %d): %s", resp.Error.Code, resp.Error.Message)
		}
		if result != nil {
			if err := json.Unmarshal(resp.Result, result); err != nil {
				return err
			}
		}
		return nil
	}
}

func (c *SSEClient) sendNotification(method string, params any) error {
	req := JSONRPCRequest{
		JSONRPC: "2.0",
		Method:  method,
		Params:  params,
	}

	bodyBytes, err := json.Marshal(req)
	if err != nil {
		return err
	}

	c.pendingMu.Lock()
	postURL := c.postURL
	c.pendingMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	postReq, err := http.NewRequestWithContext(ctx, http.MethodPost, postURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return err
	}
	postReq.Header.Set("Content-Type", "application/json")
	c.pendingMu.Lock()
	for k, v := range c.headers {
		postReq.Header.Set(k, v)
	}
	c.pendingMu.Unlock()

	postResp, err := http.DefaultClient.Do(postReq)
	if err != nil {
		return err
	}
	postResp.Body.Close()
	return nil
}

func (c *SSEClient) initialize(ctx context.Context) error {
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

func (c *SSEClient) ListTools(ctx context.Context) ([]MCPToolDefinition, error) {
	var result ListToolsResult
	if err := c.sendRequest(ctx, "tools/list", map[string]any{}, &result); err != nil {
		return nil, err
	}
	return result.Tools, nil
}

func (c *SSEClient) CallTool(ctx context.Context, name string, args map[string]any) (*CallToolResult, error) {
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
