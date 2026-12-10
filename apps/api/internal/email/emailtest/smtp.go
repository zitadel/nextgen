// Package emailtest holds a fake SMTP server for tests of the SMTP provider.
package emailtest

import (
	"bufio"
	"encoding/base64"
	"net"
	"net/mail"
	"strings"
	"sync"
	"testing"
)

// Received is one message the server took.
type Received struct {
	From string
	To   []string
	// Auth is "username:password" as AUTH PLAIN sent them, empty without.
	Auth string
	// Message is the parsed message.
	Message *mail.Message
	Raw     string
}

// SMTPServer is a minimal SMTP server on a loopback port, without TLS: what
// the SMTP provider needs to deliver to it, and no more.
type SMTPServer struct {
	Host string
	Port int
	// Reject, when set, answers MAIL FROM with this reply.
	Reject string

	listener net.Listener
	mu       sync.Mutex
	received []Received
}

// NewSMTPServer starts a server that stops with the test.
func NewSMTPServer(t testing.TB) *SMTPServer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("emailtest: listen: %v", err)
	}
	addr := listener.Addr().(*net.TCPAddr)
	s := &SMTPServer{Host: "127.0.0.1", Port: addr.Port, listener: listener}
	go s.serve()
	t.Cleanup(func() { _ = listener.Close() })
	return s
}

// Messages returns what the server took so far.
func (s *SMTPServer) Messages() []Received {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Received(nil), s.received...)
}

func (s *SMTPServer) serve() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		go s.handle(conn)
	}
}

func (s *SMTPServer) handle(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	w := bufio.NewWriter(conn)
	reply := func(line string) {
		_, _ = w.WriteString(line + "\r\n")
		_ = w.Flush()
	}
	reply("220 emailtest ready")
	var current Received
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		verb := strings.ToUpper(strings.SplitN(line, " ", 2)[0])
		switch verb {
		case "EHLO", "HELO":
			_, _ = w.WriteString("250-emailtest\r\n250 AUTH PLAIN\r\n")
			_ = w.Flush()
		case "AUTH":
			parts := strings.Fields(line)
			if len(parts) == 3 {
				raw, _ := base64.StdEncoding.DecodeString(parts[2])
				fields := strings.Split(string(raw), "\x00")
				if len(fields) == 3 {
					current.Auth = fields[1] + ":" + fields[2]
				}
			}
			reply("235 ok")
		case "MAIL":
			if s.Reject != "" {
				reply(s.Reject)
				continue
			}
			current.From = addressOf(line)
			reply("250 ok")
		case "RCPT":
			current.To = append(current.To, addressOf(line))
			reply("250 ok")
		case "DATA":
			reply("354 go ahead")
			var body strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				body.WriteString(strings.TrimPrefix(l, "."))
			}
			current.Raw = body.String()
			current.Message, _ = mail.ReadMessage(strings.NewReader(current.Raw))
			s.mu.Lock()
			s.received = append(s.received, current)
			s.mu.Unlock()
			current = Received{Auth: current.Auth}
			reply("250 queued")
		case "RSET":
			current = Received{Auth: current.Auth}
			reply("250 ok")
		case "QUIT":
			reply("221 bye")
			return
		default:
			reply("502 not implemented")
		}
	}
}

func addressOf(line string) string {
	start := strings.IndexByte(line, '<')
	end := strings.LastIndexByte(line, '>')
	if start < 0 || end < start {
		return ""
	}
	return line[start+1 : end]
}
