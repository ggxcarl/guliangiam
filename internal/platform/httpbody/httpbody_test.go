package httpbody

import (
	"errors"
	"io"
	"strings"
	"testing"
)

type endlessReader struct{}

func (endlessReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'x'
	}
	return len(p), nil
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 7, errors.New("read failed")
}

func TestReadLimitedBoundary(t *testing.T) {
	got, err := ReadLimited(strings.NewReader(strings.Repeat("a", 16)), 16)
	if err != nil {
		t.Fatalf("exact limit must be accepted: %v", err)
	}
	if len(got) != 16 {
		t.Fatalf("length = %d, want 16", len(got))
	}

	_, err = ReadLimited(strings.NewReader(strings.Repeat("a", 17)), 16)
	var tooLarge *TooLargeError
	if !errors.As(err, &tooLarge) {
		t.Fatalf("one byte over limit must return *TooLargeError, got %T: %v", err, err)
	}
	if !errors.Is(err, ErrBodyTooLarge) || tooLarge.Limit != 16 {
		t.Fatalf("unexpected limit error: %+v", tooLarge)
	}
}

func TestReadLimitedEndlessStreamIsBounded(t *testing.T) {
	got, err := ReadLimited(endlessReader{}, 1024)
	if err == nil {
		t.Fatal("endless stream must be rejected")
	}
	if len(got) != 0 {
		t.Fatalf("oversized payload must not be returned, got %d bytes", len(got))
	}
	var tooLarge *TooLargeError
	if !errors.As(err, &tooLarge) {
		t.Fatalf("want *TooLargeError, got %T: %v", err, err)
	}
}

func TestReadLimitedReadErrorPreserved(t *testing.T) {
	data, err := ReadLimited(failingReader{}, 16)
	if err == nil || err.Error() != "read failed" {
		t.Fatalf("read error not preserved: data=%d err=%v", len(data), err)
	}
}

func TestReadLimitedInvalidArguments(t *testing.T) {
	if _, err := ReadLimited(nil, 16); err == nil {
		t.Fatal("nil reader must fail")
	}
	if _, err := ReadLimited(strings.NewReader("x"), 0); err == nil {
		t.Fatal("zero limit must fail")
	}
	if _, err := ReadLimited(strings.NewReader("x"), -1); err == nil {
		t.Fatal("negative limit must fail")
	}
}

var _ io.Reader = endlessReader{}
