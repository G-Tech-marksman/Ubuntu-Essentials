package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"golang.org/x/crypto/ssh"
	"io"
	"net"
	"sync"
	"testing"
	"time"
)

func TestInteractive(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	key, _ := ssh.NewSignerFromKey(priv)
	cfg := &ssh.ServerConfig{PasswordCallback: func(c ssh.ConnMetadata, b []byte) (*ssh.Permissions, error) {
		if c.User() == "demo" && string(b) == "test-only" {
			return nil, nil
		}
		return nil, fmt.Errorf("denied")
	}}
	cfg.AddHostKey(key)
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer ln.Close()
	go func() {
		c, e := ln.Accept()
		if e != nil {
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(8 * time.Second))
		conn, ch, req, e := ssh.NewServerConn(c, cfg)
		if e != nil {
			return
		}
		defer conn.Close()
		go ssh.DiscardRequests(req)
		newch := <-ch
		if newch == nil {
			return
		}
		s, msgs, e := newch.Accept()
		if e != nil {
			return
		}
		defer s.Close()
		for m := range msgs {
			switch m.Type {
			case "pty-req":
				m.Reply(true, nil)
			case "shell":
				m.Reply(true, nil)
				buf := make([]byte, 5)
				io.ReadFull(s, buf)
				s.Write(buf)
				s.SendRequest("exit-status", false, []byte{0, 0, 0, 0})
				return
			default:
				m.Reply(false, nil)
			}
		}
	}()
	h, p, _ := net.SplitHostPort(ln.Addr().String())
	r := request{Host: h, Port: p, User: "demo", Index: -2, Rows: 25, Cols: 80}
	l := &link{input: make(chan string, 1), done: make(chan struct{})}
	var out testSink
	e = l.run(r, &ssh.ClientConfig{User: r.User, HostKeyCallback: ssh.FixedHostKey(key.PublicKey()), Auth: []ssh.AuthMethod{ssh.Password("test-only")}}, &out, func() { l.input <- "hello" })
	if e != nil || out.String() != "hello" {
		t.Fatal(e, out.String())
	}
}
func TestDownload(t *testing.T) {
	b := []byte("test")
	m := manifest{Size: 4, SHA256: fmt.Sprintf("%x", sha256.Sum256(b))}
	v := 0
	for _, s := range []string{"test", "tes", "test!", "best"} {
		v = 0
		e := stream(bytes.NewBufferString(s), io.Discard, m, func(i int) { v = i })
		if (e == nil) != (s == "test") || (v == 100) != (s == "test") {
			t.Fatal(s, e)
		}
	}
	if (settings{Repo: "https://evil.example/x/y", Branch: "main"}).valid() {
		t.Fatal("invalid host accepted")
	}
}

// SSH copies stdout and stderr concurrently.
type testSink struct {
	mu   sync.Mutex
	data bytes.Buffer
}

func (s *testSink) Write(b []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.Write(b)
}
func (s *testSink) String() string { return s.data.String() }
