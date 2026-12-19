package bootstrap

import (
	"bufio"
	"net"
	"net/textproto"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// v30CaptureSMTP is a deliberately tiny plaintext SMTP sink for integration
// tests. It accepts one message per connection and exposes only the captured
// body to the test; no external network or real mailbox is involved.
type v30CaptureSMTP struct {
	listener net.Listener
	mu       sync.Mutex
	codes    []string
}

func startV30CaptureSMTP(t *testing.T) *v30CaptureSMTP {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	sink := &v30CaptureSMTP{listener: listener}
	go sink.serve()
	t.Cleanup(func() { _ = listener.Close() })
	return sink
}

func (s *v30CaptureSMTP) addr() string {
	return s.listener.Addr().String()
}

func (s *v30CaptureSMTP) waitCode(t *testing.T) string {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		if len(s.codes) > 0 {
			code := s.codes[0]
			s.codes = s.codes[1:]
			s.mu.Unlock()
			return code
		}
		s.mu.Unlock()
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("timed out waiting for SMTP verification message")
	return ""
}

func (s *v30CaptureSMTP) serve() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		go s.handle(conn)
	}
}

func (s *v30CaptureSMTP) handle(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	protocol := textproto.NewConn(conn)
	defer protocol.Close()
	_ = protocol.PrintfLine("220 localhost ESMTP")

	for {
		line, err := protocol.ReadLine()
		if err != nil {
			return
		}
		command := strings.ToUpper(strings.Fields(line)[0])
		switch command {
		case "EHLO", "HELO":
			_ = protocol.PrintfLine("250-localhost")
			_ = protocol.PrintfLine("250 OK")
		case "MAIL", "RCPT":
			_ = protocol.PrintfLine("250 OK")
		case "DATA":
			_ = protocol.PrintfLine("354 End data with <CR><LF>.<CR><LF>")
			reader := bufio.NewReader(protocol.R)
			var body strings.Builder
			for {
				messageLine, readErr := reader.ReadString('\n')
				if readErr != nil {
					return
				}
				if messageLine == ".\r\n" || messageLine == ".\n" {
					break
				}
				body.WriteString(messageLine)
			}
			re := regexp.MustCompile(`Your verification code is: ([0-9]{6})`)
			if match := re.FindStringSubmatch(body.String()); len(match) == 2 {
				s.mu.Lock()
				s.codes = append(s.codes, match[1])
				s.mu.Unlock()
			}
			_ = protocol.PrintfLine("250 OK queued")
		case "QUIT":
			_ = protocol.PrintfLine("221 Bye")
			return
		default:
			_ = protocol.PrintfLine("250 OK")
		}
	}
}
