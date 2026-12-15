// Package rpc is a tiny JSON-RPC over newline-delimited JSON, used between
// the afk client and the afkd daemon on a unix socket. Besides request and
// response it carries notifications in both directions (the daemon pushes
// session events this way).
package rpc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
)

type Msg struct {
	ID     int64           `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *Error          `json:"error,omitempty"`
}

type Error struct {
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Message }

type conn struct {
	c  net.Conn
	mu sync.Mutex
}

func (c *conn) send(m Msg) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	_, err = c.c.Write(append(b, '\n'))
	return err
}

func readMsgs(c net.Conn, fn func(Msg)) error {
	sc := bufio.NewScanner(c)
	sc.Buffer(make([]byte, 1<<20), 256<<20)
	for sc.Scan() {
		var m Msg
		if json.Unmarshal(sc.Bytes(), &m) == nil {
			fn(m)
		}
	}
	return sc.Err()
}

// ---- server ----------------------------------------------------------------

// Peer is one connected client, as the handler sees it.
type Peer struct {
	conn *conn
	done chan struct{}
	// Data is free for the handler to keep per-connection state.
	Data any
}

// Notify pushes a notification to the client.
func (p *Peer) Notify(method string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return p.conn.send(Msg{Method: method, Params: b})
}

// Done closes when the client disconnects.
func (p *Peer) Done() <-chan struct{} { return p.done }

type Handler func(p *Peer, method string, params json.RawMessage) (any, error)

// Serve accepts clients until the listener closes. onClose is called when a
// client goes away.
func Serve(l net.Listener, h Handler, onClose func(*Peer)) error {
	for {
		c, err := l.Accept()
		if err != nil {
			return err
		}
		go func() {
			p := &Peer{conn: &conn{c: c}, done: make(chan struct{})}
			defer func() {
				close(p.done)
				c.Close()
				if onClose != nil {
					onClose(p)
				}
			}()
			readMsgs(c, func(m Msg) {
				if m.Method == "" || m.ID == 0 {
					return
				}
				// requests run one at a time per client, in order
				res, err := h(p, m.Method, m.Params)
				resp := Msg{ID: m.ID}
				if err != nil {
					resp.Error = &Error{Message: err.Error()}
				} else if b, e := json.Marshal(res); e != nil {
					resp.Error = &Error{Message: e.Error()}
				} else {
					resp.Result = b
				}
				p.conn.send(resp)
			})
		}()
	}
}

// ---- client ----------------------------------------------------------------

type Client struct {
	conn    *conn
	mu      sync.Mutex
	next    int64
	waiting map[int64]chan Msg
	notes   chan Msg
	closed  chan struct{}
}

var ErrClosed = errors.New("connection closed")

// Dial connects to a unix socket.
func Dial(path string) (*Client, error) {
	c, err := net.Dial("unix", path)
	if err != nil {
		return nil, err
	}
	cl := &Client{conn: &conn{c: c}, waiting: map[int64]chan Msg{}, notes: make(chan Msg, 1024), closed: make(chan struct{})}
	go func() {
		readMsgs(c, func(m Msg) {
			if m.ID != 0 && m.Method == "" {
				cl.mu.Lock()
				ch := cl.waiting[m.ID]
				delete(cl.waiting, m.ID)
				cl.mu.Unlock()
				if ch != nil {
					ch <- m
				}
				return
			}
			select {
			case cl.notes <- m:
			default: // a client that never reads notifications must not stall the connection
			}
		})
		close(cl.closed)
		cl.mu.Lock()
		for id, ch := range cl.waiting {
			delete(cl.waiting, id)
			close(ch)
		}
		cl.mu.Unlock()
	}()
	return cl, nil
}

// Notifications delivers server pushes. It is not closed; watch Closed.
func (c *Client) Notifications() <-chan Msg { return c.notes }

// Closed closes when the connection is gone.
func (c *Client) Closed() <-chan struct{} { return c.closed }

func (c *Client) Close() error { return c.conn.c.Close() }

// Call sends a request and decodes the result into out (may be nil).
func (c *Client) Call(ctx context.Context, method string, params, out any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.next++
	id := c.next
	ch := make(chan Msg, 1)
	c.waiting[id] = ch
	c.mu.Unlock()

	if err := c.conn.send(Msg{ID: id, Method: method, Params: raw}); err != nil {
		return fmt.Errorf("%w: %v", ErrClosed, err)
	}
	select {
	case m, ok := <-ch:
		if !ok {
			return ErrClosed
		}
		if m.Error != nil {
			return m.Error
		}
		if out != nil && len(m.Result) > 0 {
			return json.Unmarshal(m.Result, out)
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
