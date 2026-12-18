// Package httpbody provides bounded reads for HTTP response bodies and other
// untrusted external streams.
package httpbody

import (
	"errors"
	"fmt"
	"io"
)

// ErrBodyTooLarge is the stable sentinel callers can match with errors.Is.
var ErrBodyTooLarge = errors.New("response body exceeds size limit")

// TooLargeError reports that a stream contained more than the configured
// number of bytes. The reader deliberately stops after limit+1 bytes and does
// not retain the oversized payload.
type TooLargeError struct {
	Limit int64
}

func (e *TooLargeError) Error() string {
	return fmt.Sprintf("%s: limit %d bytes", ErrBodyTooLarge, e.Limit)
}

func (e *TooLargeError) Unwrap() error {
	return ErrBodyTooLarge
}

// ReadLimited reads at most limit bytes. A body of exactly limit bytes is
// accepted; limit+1 bytes proves overflow and returns a *TooLargeError without
// the truncated data. The caller remains responsible for closing the original
// stream (typically an http.Response.Body).
func ReadLimited(r io.Reader, limit int64) ([]byte, error) {
	if r == nil {
		return nil, errors.New("httpbody: reader is nil")
	}
	if limit <= 0 {
		return nil, fmt.Errorf("httpbody: limit must be positive, got %d", limit)
	}

	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return data, err
	}
	if int64(len(data)) > limit {
		return nil, &TooLargeError{Limit: limit}
	}
	return data, nil
}
