// Package lsp implements a Language Server Protocol client: JSON-RPC framing
// over stdio plus the editor's method set (completion and resolve, signature
// help, hover, navigation, references, rename, formatting, code actions,
// inlay hints, pushed and pull diagnostics).
package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
)

// Message is one JSON-RPC envelope in either direction.
type Message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *ResponseError  `json:"error,omitempty"`
}

// ResponseError is a JSON-RPC error object.
type ResponseError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *ResponseError) Error() string {
	return fmt.Sprintf("lsp error %d: %s", e.Code, e.Message)
}

// Conn is a JSON-RPC connection over a pair of streams using the LSP
// Content-Length framing.
type Conn struct {
	r *bufio.Reader
	w io.Writer

	wmu sync.Mutex
	mu  sync.Mutex

	pending   map[string]chan *Message
	nextID    int64
	onNotify  func(method string, params json.RawMessage)
	onRequest func(method string, params json.RawMessage) any

	done      chan struct{}
	closeOnce sync.Once
	readErr   error
}

// NewConn wraps r and w. Call Start to begin reading.
func NewConn(r io.Reader, w io.Writer) *Conn {
	return &Conn{
		r:       bufio.NewReader(r),
		w:       w,
		pending: map[string]chan *Message{},
		done:    make(chan struct{}),
	}
}

// SetHandlers installs callbacks for server notifications and server-to-client
// requests. Both may be called before Start.
func (c *Conn) SetHandlers(onNotify func(method string, params json.RawMessage), onRequest func(method string, params json.RawMessage) any) {
	c.onNotify = onNotify
	c.onRequest = onRequest
}

// Start runs the read loop in a goroutine.
func (c *Conn) Start() { go c.readLoop() }

// Done is closed when the connection fails or is closed by the peer.
func (c *Conn) Done() <-chan struct{} { return c.done }

// Err reports why the read loop stopped, if it did.
func (c *Conn) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.readErr
}

func (c *Conn) fail(err error) {
	c.closeOnce.Do(func() {
		c.mu.Lock()
		if c.readErr == nil {
			c.readErr = err
		}
		c.mu.Unlock()
		close(c.done)
	})
}

// Close stops the connection.
func (c *Conn) Close() { c.fail(errors.New("connection closed")) }

// Notify sends a notification (a request without an id).
func (c *Conn) Notify(method string, params any) error {
	msg := map[string]any{"jsonrpc": "2.0", "method": method}
	if params != nil {
		msg["params"] = params
	}
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	return c.writeRaw(data)
}

// Call sends a request and waits for its response or ctx's cancellation.
func (c *Conn) Call(ctx context.Context, method string, params any, result any) error {
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	key := strconv.FormatInt(id, 10)
	ch := make(chan *Message, 1)
	c.pending[key] = ch
	c.mu.Unlock()

	msg := map[string]any{"jsonrpc": "2.0", "id": id, "method": method}
	if params != nil {
		msg["params"] = params
	}
	data, err := json.Marshal(msg)
	if err != nil {
		c.removePending(key)
		return err
	}
	if err := c.writeRaw(data); err != nil {
		c.removePending(key)
		return err
	}
	select {
	case resp := <-ch:
		if resp == nil {
			return c.Err()
		}
		if resp.Error != nil {
			return resp.Error
		}
		if result != nil && len(resp.Result) > 0 && string(resp.Result) != "null" {
			if err := json.Unmarshal(resp.Result, result); err != nil {
				return fmt.Errorf("decode %s result: %w", method, err)
			}
		}
		return nil
	case <-ctx.Done():
		c.removePending(key)
		return ctx.Err()
	case <-c.done:
		return errors.New("lsp connection closed")
	}
}

func (c *Conn) removePending(key string) {
	c.mu.Lock()
	delete(c.pending, key)
	c.mu.Unlock()
}

func (c *Conn) writeRaw(body []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	header := fmt.Sprintf("Content-Length: %d\r\n\r\n", len(body))
	if _, err := io.WriteString(c.w, header); err != nil {
		return err
	}
	_, err := c.w.Write(body)
	return err
}

func (c *Conn) readLoop() {
	for {
		length := -1
		for {
			line, err := c.r.ReadString('\n')
			if err != nil {
				c.fail(err)
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if line == "" {
				break
			}
			if len(line) > 15 && strings.EqualFold(line[:15], "content-length:") {
				n, perr := strconv.Atoi(strings.TrimSpace(line[15:]))
				if perr == nil {
					length = n
				}
			}
		}
		if length < 0 {
			continue
		}
		buf := make([]byte, length)
		if _, err := io.ReadFull(c.r, buf); err != nil {
			c.fail(err)
			return
		}
		var msg Message
		if err := json.Unmarshal(buf, &msg); err != nil {
			continue
		}
		switch {
		case msg.Method != "" && len(msg.ID) > 0:
			c.handleRequest(msg)
		case msg.Method != "":
			if c.onNotify != nil {
				c.onNotify(msg.Method, msg.Params)
			}
		default:
			key := strings.Trim(string(msg.ID), `"`)
			c.mu.Lock()
			ch := c.pending[key]
			delete(c.pending, key)
			c.mu.Unlock()
			if ch != nil {
				ch <- &msg
			}
		}
	}
}

func (c *Conn) handleRequest(msg Message) {
	reply := func(result any) {
		raw, err := json.Marshal(result)
		if err != nil || result == nil {
			raw = []byte("null")
		}
		resp := map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": json.RawMessage(raw)}
		data, err := json.Marshal(resp)
		if err != nil {
			return
		}
		_ = c.writeRaw(data)
	}
	if c.onRequest != nil {
		reply(c.onRequest(msg.Method, msg.Params))
		return
	}
	reply(nil)
}
