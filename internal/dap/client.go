package dap

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// ErrClientClosed is returned when the connection to the adapter is gone.
var ErrClientClosed = errors.New("dap: client closed")

// RequestError is a DAP response with Success=false.
type RequestError struct {
	Command  string
	Message  string
	Response *Response
}

func (e *RequestError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("dap: %s failed: %s", e.Command, e.Message)
	}
	return fmt.Sprintf("dap: %s failed", e.Command)
}

// ReverseHandler handles adapter-initiated requests (for example runInTerminal
// or startDebugging). Returning a non-empty message sends a failure response.
type ReverseHandler func(command string, arguments json.RawMessage) (body any, message string)

// Client speaks DAP over an io.ReadWriteCloser. It is safe for concurrent
// requests; events and reverse requests are dispatched asynchronously.
type Client struct {
	conn io.ReadWriteCloser

	writeMu   sync.Mutex
	mu        sync.Mutex
	seq       int
	pending   map[int]chan *Response
	closed    bool
	err       error
	done      chan struct{}
	closeOnce sync.Once

	onEvent   func(Event)
	onReverse ReverseHandler

	// capabilities cached from initialize.
	capabilities Capabilities
}

// NewClient wraps conn and starts the read loop. onEvent may be nil.
func NewClient(conn io.ReadWriteCloser, onEvent func(Event)) *Client {
	c := &Client{
		conn:    conn,
		pending: map[int]chan *Response{},
		done:    make(chan struct{}),
		onEvent: onEvent,
	}
	go c.readLoop()
	return c
}

// SetReverseHandler installs the adapter-initiated request handler.
func (c *Client) SetReverseHandler(h ReverseHandler) {
	c.mu.Lock()
	c.onReverse = h
	c.mu.Unlock()
}

// Done is closed when the read loop ends or Close is called.
func (c *Client) Done() <-chan struct{} { return c.done }

// Err reports the terminal transport error, if any.
func (c *Client) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

// Capabilities returns the capabilities announced by initialize.
func (c *Client) Capabilities() Capabilities {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.capabilities
}

// Close closes the underlying transport. Pending requests fail with
// ErrClientClosed.
func (c *Client) Close() error {
	var err error
	c.closeOnce.Do(func() {
		c.mu.Lock()
		c.closed = true
		pending := c.pending
		c.pending = map[int]chan *Response{}
		c.mu.Unlock()
		for _, ch := range pending {
			close(ch)
		}
		close(c.done)
		if c.conn != nil {
			err = c.conn.Close()
		}
	})
	return err
}

func (c *Client) nextSeq() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seq++
	return c.seq
}

func (c *Client) writeMessage(v any) error {
	payload, err := json.Marshal(v)
	if err != nil {
		return err
	}
	header := fmt.Sprintf("Content-Length: %d\r\n\r\n", len(payload))
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if _, err := io.WriteString(c.conn, header); err != nil {
		return err
	}
	_, err = c.conn.Write(payload)
	return err
}

type envelope struct {
	Seq        int             `json:"seq"`
	Type       string          `json:"type"`
	RequestSeq int             `json:"requestSeq"`
	Success    bool            `json:"success"`
	Command    string          `json:"command"`
	Message    string          `json:"message"`
	Event      string          `json:"event"`
	Arguments  json.RawMessage `json:"arguments"`
	Body       json.RawMessage `json:"body"`
}

func (c *Client) readLoop() {
	br := bufio.NewReader(c.conn)
	for {
		payload, err := readFrame(br)
		if err != nil {
			c.fail(err)
			return
		}
		var env envelope
		if err := json.Unmarshal(payload, &env); err != nil {
			c.fail(fmt.Errorf("dap: bad message: %w", err))
			return
		}
		switch env.Type {
		case "response":
			c.mu.Lock()
			ch := c.pending[env.RequestSeq]
			delete(c.pending, env.RequestSeq)
			c.mu.Unlock()
			resp := &Response{
				Seq: env.Seq, Type: "response", RequestSeq: env.RequestSeq,
				Success: env.Success, Command: env.Command, Message: env.Message, Body: env.Body,
			}
			if ch != nil {
				ch <- resp
			}
		case "event":
			ev := Event{Seq: env.Seq, Type: "event", Event: env.Event, Body: env.Body}
			c.mu.Lock()
			cb := c.onEvent
			c.mu.Unlock()
			if cb != nil {
				go cb(ev)
			}
		case "request":
			go c.handleReverse(env)
		default:
			c.fail(fmt.Errorf("dap: unknown message type %q", env.Type))
			return
		}
	}
}

func (c *Client) handleReverse(env envelope) {
	c.mu.Lock()
	h := c.onReverse
	c.mu.Unlock()
	var body any
	message := fmt.Sprintf("unsupported reverse request %q", env.Command)
	if h != nil {
		body, message = h(env.Command, env.Arguments)
	}
	resp := Response{
		Seq: c.nextSeq(), Type: "response", RequestSeq: env.Seq,
		Success: message == "", Command: env.Command, Message: message,
	}
	if resp.Success && body != nil {
		if raw, err := json.Marshal(body); err == nil {
			resp.Body = raw
		}
	}
	_ = c.writeMessage(resp)
}

func (c *Client) fail(err error) {
	c.closeOnce.Do(func() {
		c.mu.Lock()
		c.closed = true
		if c.err == nil {
			c.err = err
		}
		pending := c.pending
		c.pending = map[int]chan *Response{}
		c.mu.Unlock()
		for _, ch := range pending {
			close(ch)
		}
		close(c.done)
		if c.conn != nil {
			_ = c.conn.Close()
		}
	})
}

func readFrame(br *bufio.Reader) ([]byte, error) {
	contentLen := -1
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			if err == io.EOF && line == "" {
				return nil, io.EOF
			}
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		if k, v, ok := strings.Cut(line, ":"); ok {
			if strings.EqualFold(strings.TrimSpace(k), "Content-Length") {
				n, err := strconv.Atoi(strings.TrimSpace(v))
				if err != nil || n < 0 {
					return nil, fmt.Errorf("dap: bad Content-Length %q", strings.TrimSpace(v))
				}
				contentLen = n
			}
		}
	}
	if contentLen < 0 {
		return nil, fmt.Errorf("dap: missing Content-Length header")
	}
	payload := make([]byte, contentLen)
	if _, err := io.ReadFull(br, payload); err != nil {
		return nil, err
	}
	return payload, nil
}

// Request sends a DAP request and waits for its response or ctx cancellation.
func (c *Client) Request(ctx context.Context, command string, arguments any) (*Response, error) {
	seq := c.nextSeq()
	ch := make(chan *Response, 1)
	c.mu.Lock()
	if c.closed {
		err := c.err
		c.mu.Unlock()
		if err != nil {
			return nil, err
		}
		return nil, ErrClientClosed
	}
	c.pending[seq] = ch
	c.mu.Unlock()
	req := Request{Seq: seq, Type: "request", Command: command, Arguments: arguments}
	if err := c.writeMessage(req); err != nil {
		c.mu.Lock()
		delete(c.pending, seq)
		c.mu.Unlock()
		return nil, err
	}
	select {
	case resp, ok := <-ch:
		return resolveResponse(command, resp, ok, c)
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.pending, seq)
		c.mu.Unlock()
		return nil, ctx.Err()
	case <-c.done:
		// The transport may close right after writing the final response
		// (e.g. adapters closing after "disconnect"). Prefer a response that
		// already arrived over the terminal transport error.
		select {
		case resp, ok := <-ch:
			return resolveResponse(command, resp, ok, c)
		default:
		}
		c.mu.Lock()
		err := c.err
		c.mu.Unlock()
		if err != nil {
			return nil, err
		}
		return nil, ErrClientClosed
	}
}

func resolveResponse(command string, resp *Response, ok bool, c *Client) (*Response, error) {
	if !ok {
		c.mu.Lock()
		err := c.err
		c.mu.Unlock()
		if err != nil {
			return nil, err
		}
		return nil, ErrClientClosed
	}
	if !resp.Success {
		return resp, &RequestError{Command: command, Message: resp.Message, Response: resp}
	}
	return resp, nil
}

// Initialize performs the DAP initialize handshake and caches capabilities.
func (c *Client) Initialize(ctx context.Context, args InitializeArguments) (Capabilities, error) {
	if args.ClientID == "" {
		args.ClientID = "one-editor-new"
	}
	if args.ClientName == "" {
		args.ClientName = "ONE Editor"
	}
	if args.PathFormat == "" {
		args.PathFormat = "path"
	}
	if !args.LinesStartAt1 && !args.ColumnsStartAt1 {
		args.LinesStartAt1 = true
		args.ColumnsStartAt1 = true
	}
	resp, err := c.Request(ctx, "initialize", args)
	if err != nil {
		return Capabilities{}, err
	}
	var caps Capabilities
	if err := decodeResponseBody(resp, &caps); err != nil {
		return Capabilities{}, err
	}
	c.mu.Lock()
	c.capabilities = caps
	c.mu.Unlock()
	return caps, nil
}

// DecodeBody unmarshals a response body.
func DecodeBody(resp *Response, out any) error { return decodeResponseBody(resp, out) }

// Launch sends launch with arbitrary launch.json arguments.
func (c *Client) Launch(ctx context.Context, args map[string]any) error {
	_, err := c.Request(ctx, "launch", args)
	return err
}

// Attach sends attach with arbitrary launch.json arguments.
func (c *Client) Attach(ctx context.Context, args map[string]any) error {
	_, err := c.Request(ctx, "attach", args)
	return err
}

// ConfigurationDone finishes configuration after launch/attach/breakpoints.
func (c *Client) ConfigurationDone(ctx context.Context) error {
	_, err := c.Request(ctx, "configurationDone", nil)
	return err
}

// SetBreakpoints updates source breakpoints for path.
func (c *Client) SetBreakpoints(ctx context.Context, path string, bps []SourceBreakpoint) ([]Breakpoint, error) {
	if bps == nil {
		bps = []SourceBreakpoint{}
	}
	args := SetBreakpointsArguments{
		Source:      Source{Name: filepath.Base(path), Path: path},
		Breakpoints: bps,
	}
	resp, err := c.Request(ctx, "setBreakpoints", args)
	if err != nil {
		return nil, err
	}
	var body SetBreakpointsResponse
	if err := decodeResponseBody(resp, &body); err != nil {
		return nil, err
	}
	return body.Breakpoints, nil
}

// SetExceptionBreakpoints configures exception filters.
func (c *Client) SetExceptionBreakpoints(ctx context.Context, filters []string) error {
	if filters == nil {
		filters = []string{}
	}
	_, err := c.Request(ctx, "setExceptionBreakpoints", map[string]any{"filters": filters})
	return err
}

// Continue resumes a thread.
func (c *Client) Continue(ctx context.Context, threadID int) (ContinueResponse, error) {
	resp, err := c.Request(ctx, "continue", map[string]any{"threadId": threadID})
	if err != nil {
		return ContinueResponse{}, err
	}
	var body ContinueResponse
	if err := decodeResponseBody(resp, &body); err != nil {
		return body, err
	}
	return body, nil
}

// Next steps over one line.
func (c *Client) Next(ctx context.Context, threadID int) error {
	_, err := c.Request(ctx, "next", map[string]any{"threadId": threadID})
	return err
}

// StepIn steps into a call.
func (c *Client) StepIn(ctx context.Context, threadID int) error {
	_, err := c.Request(ctx, "stepIn", map[string]any{"threadId": threadID})
	return err
}

// StepOut steps out of the current frame.
func (c *Client) StepOut(ctx context.Context, threadID int) error {
	_, err := c.Request(ctx, "stepOut", map[string]any{"threadId": threadID})
	return err
}

// Pause requests a thread pause.
func (c *Client) Pause(ctx context.Context, threadID int) error {
	_, err := c.Request(ctx, "pause", map[string]any{"threadId": threadID})
	return err
}

// Threads lists debuggee threads.
func (c *Client) Threads(ctx context.Context) ([]Thread, error) {
	resp, err := c.Request(ctx, "threads", nil)
	if err != nil {
		return nil, err
	}
	var body struct {
		Threads []Thread `json:"threads"`
	}
	if err := decodeResponseBody(resp, &body); err != nil {
		return nil, err
	}
	return body.Threads, nil
}

// StackTrace requests frames for threadID.
func (c *Client) StackTrace(ctx context.Context, threadID int, startFrame, levels int) (StackTraceResponse, error) {
	m := map[string]any{"threadId": threadID}
	if startFrame > 0 {
		m["startFrame"] = startFrame
	}
	if levels > 0 {
		m["levels"] = levels
	}
	resp, err := c.Request(ctx, "stackTrace", m)
	if err != nil {
		return StackTraceResponse{}, err
	}
	var body StackTraceResponse
	if err := decodeResponseBody(resp, &body); err != nil {
		return body, err
	}
	return body, nil
}

// Scopes requests scopes for frameID.
func (c *Client) Scopes(ctx context.Context, frameID int) ([]Scope, error) {
	resp, err := c.Request(ctx, "scopes", map[string]any{"frameId": frameID})
	if err != nil {
		return nil, err
	}
	var body ScopesResponse
	if err := decodeResponseBody(resp, &body); err != nil {
		return nil, err
	}
	return body.Scopes, nil
}

// Variables requests variables for variablesReference.
func (c *Client) Variables(ctx context.Context, ref int) ([]Variable, error) {
	resp, err := c.Request(ctx, "variables", map[string]any{"variablesReference": ref})
	if err != nil {
		return nil, err
	}
	var body VariablesResponse
	if err := decodeResponseBody(resp, &body); err != nil {
		return nil, err
	}
	return body.Variables, nil
}

// Evaluate evaluates expression in frameID/context ("" or "hover", "watch",
// "repl", "clipboard").
func (c *Client) Evaluate(ctx context.Context, expression string, frameID int, contextName string) (EvaluateResponse, error) {
	m := map[string]any{"expression": expression}
	if frameID > 0 {
		m["frameId"] = frameID
	}
	if contextName != "" {
		m["context"] = contextName
	}
	resp, err := c.Request(ctx, "evaluate", m)
	if err != nil {
		return EvaluateResponse{}, err
	}
	var body EvaluateResponse
	if err := decodeResponseBody(resp, &body); err != nil {
		return body, err
	}
	return body, nil
}

// Terminate asks the adapter to terminate the debuggee.
func (c *Client) Terminate(ctx context.Context) error {
	_, err := c.Request(ctx, "terminate", map[string]any{})
	return err
}

// Disconnect disconnects from the adapter, optionally terminating the
// debuggee. A failure response is returned as an error.
func (c *Client) Disconnect(ctx context.Context, terminateDebuggee bool) error {
	_, err := c.Request(ctx, "disconnect", map[string]any{
		"restart": false, "terminateDebuggee": terminateDebuggee,
	})
	return err
}
