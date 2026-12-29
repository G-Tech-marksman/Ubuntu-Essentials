package main

import (
	"errors"
	"golang.org/x/crypto/ssh"
	"io"
	"net"
	"strings"
	"sync"
	"time"
)

type request struct {
	Settings                         settings
	Host, User, Port, Password, Data string
	Save                             bool
	Index, Rows, Cols                int
}

func (r request) address() string { return net.JoinHostPort(strings.ToLower(r.Host), r.Port) }
func (r request) account() string { return "UbuntuEssentials/login/" + r.User + "@" + r.address() }
func (r request) check() bool {
	return valid(r.Host, r.User, r.Port) && r.Port[0] != '0' && r.Index >= -2 && r.Index < len(catalog)
}

type link struct {
	sync.Mutex
	conn    net.Conn
	session *ssh.Session
	input   chan string
	done    chan struct{}
	closed  bool
}

func (l *link) stop() {
	l.Lock()
	defer l.Unlock()
	if !l.closed {
		l.closed = true
		close(l.done)
		if l.conn != nil {
			l.conn.Close()
		}
	}
}
func (l *link) resize(rows, cols int) {
	l.Lock()
	s := l.session
	l.Unlock()
	if s != nil && rows > 0 && cols > 0 {
		go s.WindowChange(rows, cols)
	}
}
func (l *link) run(r request, cfg *ssh.ClientConfig, out io.Writer, ready func()) error {
	defer l.stop()
	if !r.check() {
		return errors.New("Invalid server, user, port or task")
	}
	c, e := net.DialTimeout("tcp", r.address(), 15*time.Second)
	if e != nil {
		return e
	}
	defer c.Close()
	l.Lock()
	if l.closed {
		l.Unlock()
		return errors.New("Canceled")
	}
	l.conn = c
	l.Unlock()
	c.SetDeadline(time.Now().Add(90 * time.Second))
	cc, ch, req, e := ssh.NewClientConn(c, r.address(), cfg)
	if e != nil {
		return e
	}
	client := ssh.NewClient(cc, ch, req)
	defer client.Close()
	s, e := client.NewSession()
	if e != nil {
		return e
	}
	defer s.Close()
	s.Stdout = out
	s.Stderr = out
	in, e := s.StdinPipe()
	if e != nil {
		return e
	}
	if e = s.RequestPty("xterm-256color", r.Rows, r.Cols, ssh.TerminalModes{ssh.ECHO: 1}); e != nil {
		return e
	}
	if r.Index == -2 {
		e = s.Shell()
	} else {
		e = s.Start(remote(r.Index))
	}
	if e != nil {
		return e
	}
	c.SetDeadline(time.Time{})
	l.Lock()
	l.session = s
	l.Unlock()
	go func() {
		for {
			select {
			case <-l.done:
				return
			case data := <-l.input:
				if _, err := io.WriteString(in, data); err != nil {
					return
				}
			}
		}
	}()
	ready()
	return s.Wait()
}
