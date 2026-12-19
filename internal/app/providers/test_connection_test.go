package providers

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/providers"
	"github.com/guliangiam/guliangiam/internal/platform/smtpclient"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDialProviderSMTPBlocksUnsafeTargets(t *testing.T) {
	for _, host := range []string{"169.254.169.254", "0.0.0.0", "::ffff:169.254.169.254"} {
		t.Run(host, func(t *testing.T) {
			client, err := dialProviderSMTPWithPolicy(context.Background(), host, 25, &tls.Config{MinVersion: tls.VersionTLS12}, ProviderNetworkPolicy{AllowPrivateTargets: true})
			if client != nil {
				_ = client.Close()
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), "blocked target")
		})
	}
}

func TestDialProviderSMTPStrictDefaultBlocksLoopback(t *testing.T) {
	client, err := dialProviderSMTPWithPolicy(context.Background(), "127.0.0.1", 1, nil, ProviderNetworkPolicy{})
	if client != nil {
		_ = client.Close()
	}
	require.Error(t, err)
	assert.Contains(t, err.Error(), "blocked target")
}

func TestDialProviderSMTPAllowsPrivateRelayWithExplicitPolicy(t *testing.T) {
	// The deployment-level exception allows 127.0.0.0/8. There is no listener
	// on this port, so connection refusal proves SSRF validation passed.
	client, err := dialProviderSMTPWithPolicy(context.Background(), "127.0.0.1", 1, nil, ProviderNetworkPolicy{AllowPrivateTargets: true})
	if client != nil {
		_ = client.Close()
	}
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "blocked target")
}

func TestSMTPNetworkPolicyControlledLoopbackRange(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	var accepted atomic.Int32
	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			accepted.Add(1)
			_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
			go func(net.Conn) {
				defer conn.Close()
				reader := textproto.NewConn(conn)
				_ = reader.PrintfLine("220 localhost ESMTP")
				for {
					line, readErr := reader.ReadLine()
					if readErr != nil {
						return
					}
					switch {
					case strings.HasPrefix(line, "EHLO"), strings.HasPrefix(line, "HELO"):
						_ = reader.PrintfLine("250-localhost")
					case line == "QUIT":
						_ = reader.PrintfLine("221 bye")
						return
					}
				}
			}(conn)
		}
	}()

	host, rawPort, err := net.SplitHostPort(listener.Addr().String())
	require.NoError(t, err)
	port, err := strconv.Atoi(rawPort)
	require.NoError(t, err)

	result, err := testEmailConnectionWithPolicy(context.Background(), &domain.Provider{Host: host, Port: port}, ProviderNetworkPolicy{})
	require.NoError(t, err)
	assert.False(t, result.Connected)
	assert.Zero(t, accepted.Load(), "strict SMTP policy must reject before TCP accept")

	result, err = testEmailConnectionWithPolicy(context.Background(), &domain.Provider{Host: host, Port: port}, ProviderNetworkPolicy{AllowPrivateTargets: true})
	require.NoError(t, err)
	assert.True(t, result.Connected, result.Error)
	assert.Equal(t, int32(1), accepted.Load())
	_ = listener.Close()
	select {
	case <-serverDone:
	case <-time.After(5 * time.Second):
		t.Fatal("SMTP test listener did not stop")
	}
}

func TestEmailConnectionViaSafeDialer(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		_, _ = conn.Write([]byte("220 localhost ESMTP\r\n"))
		buf := make([]byte, 128)
		for {
			n, readErr := conn.Read(buf)
			if readErr != nil {
				return
			}
			if strings.HasPrefix(string(buf[:n]), "QUIT") {
				_, _ = conn.Write([]byte("221 bye\r\n"))
				return
			}
		}
	}()
	host, rawPort, err := net.SplitHostPort(listener.Addr().String())
	require.NoError(t, err)
	port, err := strconv.Atoi(rawPort)
	require.NoError(t, err)

	result, err := testEmailConnectionWithPolicy(context.Background(), &domain.Provider{Host: host, Port: port}, ProviderNetworkPolicy{AllowPrivateTargets: true})
	require.NoError(t, err)
	assert.True(t, result.Connected, result.Error)
	_ = listener.Close()
	select {
	case <-serverDone:
	case <-time.After(5 * time.Second):
		t.Fatal("SMTP test server did not finish")
	}
}

func TestEmailConnectionImplicitTLS(t *testing.T) {
	httpServer := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	certificate := httpServer.TLS.Certificates[0]
	httpServer.Close()
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{certificate},
		MinVersion:   tls.VersionTLS12,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	originalDial := dialSMTPContext
	dialSMTPContext = func(ctx context.Context, host string, port int, _ *tls.Config, _ ProviderNetworkPolicy) (*smtp.Client, error) {
		return smtpclient.DialImplicitTLSContext(ctx, host, port, &tls.Config{InsecureSkipVerify: true}) // #nosec G402 -- local test certificate
	}
	t.Cleanup(func() { dialSMTPContext = originalDial })

	serverResult := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			serverResult <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		protocol := textproto.NewConn(conn)
		if err := protocol.PrintfLine("220 localhost ESMTP"); err != nil {
			serverResult <- err
			return
		}
		for {
			line, err := protocol.ReadLine()
			if err == io.EOF {
				serverResult <- nil
				return
			}
			if err != nil {
				serverResult <- err
				return
			}
			switch {
			case strings.HasPrefix(line, "EHLO"), strings.HasPrefix(line, "HELO"):
				if err := protocol.PrintfLine("250-localhost"); err != nil {
					serverResult <- err
					return
				}
				if err := protocol.PrintfLine("250 AUTH PLAIN"); err != nil {
					serverResult <- err
					return
				}
			case strings.HasPrefix(line, "AUTH PLAIN "):
				decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(line, "AUTH PLAIN "))
				if err != nil || string(decoded) != "\x00user\x00pass" {
					serverResult <- fmt.Errorf("unexpected SMTP authentication payload")
					return
				}
				if err := protocol.PrintfLine("235 authenticated"); err != nil {
					serverResult <- err
					return
				}
			default:
				serverResult <- fmt.Errorf("unexpected SMTP command: %s", line)
				return
			}
		}
	}()

	host, rawPort, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(rawPort)
	if err != nil {
		t.Fatal(err)
	}
	result, err := testEmailConnectionWithPolicy(context.Background(), &domain.Provider{
		Host: host, Port: port, Admin: "user", Password: "pass",
	}, ProviderNetworkPolicy{AllowPrivateTargets: true})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Connected {
		t.Fatalf("implicit TLS probe failed: %s", result.Error)
	}
	if err := <-serverResult; err != nil {
		t.Fatal(err)
	}
}
