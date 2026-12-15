package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
)

// Client is used by the unprivileged panel to call the agent.
type Client struct{ Socket string }

// Call runs op and returns its result. onLog (optional) receives progress lines.
func (c *Client) Call(ctx context.Context, op string, params any, onLog func(string)) (json.RawMessage, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", c.Socket)
	if err != nil {
		return nil, fmt.Errorf("agent unreachable: %w", err)
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()

	req := Request{Op: op}
	if params != nil {
		if req.Params, err = json.Marshal(params); err != nil {
			return nil, err
		}
	}
	b, _ := json.Marshal(req)
	if _, err := conn.Write(append(b, '\n')); err != nil {
		return nil, err
	}

	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 64*1024), 16<<20)
	for sc.Scan() {
		var e Event
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return nil, err
		}
		switch e.Type {
		case "log":
			if onLog != nil {
				onLog(e.Line)
			}
		case "result":
			return e.Data, nil
		case "error":
			return nil, errors.New(e.Error)
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return nil, errors.New("agent closed the connection")
}

// Dial sends a request for a raw op and hands back the connection.
func (c *Client) Dial(ctx context.Context, op string, params any) (net.Conn, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", c.Socket)
	if err != nil {
		return nil, fmt.Errorf("agent unreachable: %w", err)
	}
	req := Request{Op: op}
	if params != nil {
		if req.Params, err = json.Marshal(params); err != nil {
			conn.Close()
			return nil, err
		}
	}
	b, _ := json.Marshal(req)
	if _, err := conn.Write(append(b, '\n')); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

// CallInto decodes the result into out.
func (c *Client) CallInto(ctx context.Context, op string, params, out any) error {
	raw, err := c.Call(ctx, op, params, nil)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}
