package bootstrap

import (
	"context"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// v30CaptureSMS is an in-process controlled SMS provider installed in the
// deployment sender factory. It exercises the real verification send path,
// digest persistence and HTTP login/reset flow without an external vendor.
type v30CaptureSMS struct {
	mu    sync.Mutex
	codes []string
	sends int
}

func (s *v30CaptureSMS) Send(_ context.Context, phone, code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sends++
	s.codes = append(s.codes, phone+"|"+code)
	return nil
}

func (s *v30CaptureSMS) wait(t *testing.T) (phone, code string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		if len(s.codes) > 0 {
			raw := s.codes[0]
			s.codes = s.codes[1:]
			s.mu.Unlock()
			parts := regexp.MustCompile(`^(\+?[0-9]+)\|([0-9]{6})$`).FindStringSubmatch(raw)
			require.Len(t, parts, 3, "captured SMS must contain a synthetic phone and six-digit code")
			return parts[1], parts[2]
		}
		s.mu.Unlock()
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("timed out waiting for controlled SMS verification message")
	return "", ""
}
