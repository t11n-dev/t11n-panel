// Package terminal runs an interactive root shell on a PTY for the web
// terminal. Messages are NDJSON both ways:
//
//	→ {"type":"data","data":"<base64>"} | {"type":"resize","cols":120,"rows":32}
//	← {"type":"data","data":"<base64>"} | {"type":"exit","code":0}
package terminal

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"

	"github.com/creack/pty"
)

type Msg struct {
	Type string `json:"type"`
	Data string `json:"data,omitempty"`
	Cols uint16 `json:"cols,omitempty"`
	Rows uint16 `json:"rows,omitempty"`
	Code int    `json:"code,omitempty"`
}

type Params struct {
	Cols uint16 `json:"cols"`
	Rows uint16 `json:"rows"`
	Cwd  string `json:"cwd"`
}

func shell() string {
	for _, s := range []string{"/bin/bash", "/usr/bin/bash", "/bin/sh"} {
		if _, err := os.Stat(s); err == nil {
			return s
		}
	}
	return "/bin/sh"
}

// Serve runs the shell until it exits or the peer disconnects.
func Serve(ctx context.Context, p Params, in *bufio.Reader, out io.Writer) error {
	cmd := exec.Command(shell(), "-l")
	cmd.Env = []string{"TERM=xterm-256color", "COLORTERM=truecolor", "HOME=/root", "USER=root", "LOGNAME=root",
		"SHELL=" + shell(), "LANG=C.UTF-8", "PATH=/opt/t11n/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"}
	cmd.Dir = "/root"
	if p.Cwd != "" {
		if st, err := os.Stat(p.Cwd); err == nil && st.IsDir() {
			cmd.Dir = p.Cwd
		}
	}
	if p.Cols == 0 || p.Rows == 0 {
		p.Cols, p.Rows = 120, 32
	}
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: p.Cols, Rows: p.Rows})
	if err != nil {
		return err
	}
	defer f.Close()

	var wmu sync.Mutex
	enc := json.NewEncoder(out)
	send := func(m Msg) error {
		wmu.Lock()
		defer wmu.Unlock()
		return enc.Encode(m)
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// input: peer → pty
	go func() {
		defer cancel()
		sc := bufio.NewScanner(in)
		sc.Buffer(make([]byte, 64*1024), 1<<20)
		for sc.Scan() {
			var m Msg
			if json.Unmarshal(sc.Bytes(), &m) != nil {
				continue
			}
			switch m.Type {
			case "data":
				b, err := base64.StdEncoding.DecodeString(m.Data)
				if err == nil {
					f.Write(b)
				}
			case "resize":
				if m.Cols > 0 && m.Rows > 0 && m.Cols < 1000 && m.Rows < 500 {
					pty.Setsize(f, &pty.Winsize{Cols: m.Cols, Rows: m.Rows})
				}
			}
		}
	}()

	// output: pty → peer
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 32*1024)
		for {
			n, err := f.Read(buf)
			if n > 0 {
				if send(Msg{Type: "data", Data: base64.StdEncoding.EncodeToString(buf[:n])}) != nil {
					cancel()
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()

	waitErr := make(chan error, 1)
	go func() { waitErr <- cmd.Wait() }()

	select {
	case <-ctx.Done():
		cmd.Process.Signal(syscall.SIGHUP)
		err := <-waitErr
		<-done
		return ignoreExit(err)
	case err := <-waitErr:
		<-done
		code := 0
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		}
		send(Msg{Type: "exit", Code: code})
		return nil
	}
}

func ignoreExit(err error) error {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return nil
	}
	return err
}
