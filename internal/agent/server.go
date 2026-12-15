package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Handler runs one operation. log streams progress lines to the caller.
type Handler func(ctx context.Context, params json.RawMessage, log func(string)) (any, error)

// RawHandler takes over the connection after the request line (terminal).
type RawHandler func(ctx context.Context, params json.RawMessage, in *bufio.Reader, out io.Writer) error

type op struct {
	h       Handler
	raw     RawHandler
	timeout time.Duration
}

type Server struct {
	Socket   string
	PanelUID int // -1 disables the peer check (dev only)
	PanelGID int
	ops      map[string]op
}

func NewServer(socket string, panelUID, panelGID int) *Server {
	return &Server{Socket: socket, PanelUID: panelUID, PanelGID: panelGID, ops: map[string]op{}}
}

func (s *Server) Handle(name string, timeout time.Duration, h Handler) {
	s.ops[name] = op{h: h, timeout: timeout}
}

func (s *Server) HandleRaw(name string, h RawHandler) {
	s.ops[name] = op{raw: h}
}

// readLine reads one '\n'-terminated line of at most max bytes.
func readLine(r *bufio.Reader, max int) ([]byte, error) {
	var buf []byte
	for {
		chunk, err := r.ReadSlice('\n')
		buf = append(buf, chunk...)
		if len(buf) > max {
			return nil, errors.New("request too large")
		}
		if err == nil {
			return buf, nil
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return nil, err
		}
	}
}

func (s *Server) Serve(ctx context.Context) error {
	if err := os.MkdirAll(filepath.Dir(s.Socket), 0o750); err != nil {
		return err
	}
	if err := os.Remove(s.Socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	ln, err := net.Listen("unix", s.Socket)
	if err != nil {
		return err
	}
	defer ln.Close()
	if err := os.Chmod(s.Socket, 0o660); err != nil {
		return err
	}
	if s.PanelGID >= 0 {
		if err := os.Chown(s.Socket, 0, s.PanelGID); err != nil {
			return err
		}
		if err := os.Chown(filepath.Dir(s.Socket), 0, s.PanelGID); err != nil {
			return err
		}
	}
	slog.Info("agent listening", "socket", s.Socket)

	go func() { <-ctx.Done(); ln.Close() }()
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		c, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.serveConn(ctx, c.(*net.UnixConn))
		}()
	}
}

func (s *Server) authorized(c *net.UnixConn) error {
	if s.PanelUID < 0 {
		return nil
	}
	uid, err := peerUID(c)
	if err != nil {
		return err
	}
	if uid != 0 && uid != s.PanelUID {
		return fmt.Errorf("peer uid %d not allowed", uid)
	}
	return nil
}

func (s *Server) serveConn(ctx context.Context, c *net.UnixConn) {
	defer c.Close()
	var mu sync.Mutex
	enc := json.NewEncoder(c)
	send := func(e Event) {
		mu.Lock()
		defer mu.Unlock()
		enc.Encode(e)
	}
	fail := func(err error) { send(Event{Type: "error", Error: err.Error()}) }

	if err := s.authorized(c); err != nil {
		slog.Warn("rejected connection", "err", err)
		fail(errors.New("unauthorized"))
		return
	}

	c.SetReadDeadline(time.Now().Add(30 * time.Second))
	br := bufio.NewReaderSize(c, 64*1024)
	line, err := readLine(br, maxRequestBytes)
	if err != nil {
		fail(errors.New("bad request"))
		return
	}
	c.SetReadDeadline(time.Time{})
	var req Request
	if err := json.Unmarshal(line, &req); err != nil {
		fail(errors.New("bad request"))
		return
	}
	o, ok := s.ops[req.Op]
	if !ok {
		fail(fmt.Errorf("unknown op %q", req.Op))
		return
	}

	if o.raw != nil {
		slog.Info("raw op start", "op", req.Op)
		err := o.raw(ctx, req.Params, br, c)
		slog.Info("raw op end", "op", req.Op, "err", err)
		if err != nil {
			fail(err)
		}
		return
	}

	ctx, cancel := context.WithTimeout(ctx, o.timeout)
	defer cancel()
	// Cancel the operation if the caller hangs up.
	go func() {
		buf := make([]byte, 1)
		c.Read(buf)
		cancel()
	}()

	start := time.Now()
	data, err := o.h(ctx, req.Params, func(l string) { send(Event{Type: "log", Line: l}) })
	slog.Info("op", "op", req.Op, "dur", time.Since(start).Round(time.Millisecond), "err", err)
	if err != nil {
		fail(err)
		return
	}
	b, err := json.Marshal(data)
	if err != nil {
		fail(err)
		return
	}
	send(Event{Type: "result", Data: b})
}
