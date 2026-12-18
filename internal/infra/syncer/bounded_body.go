package syncer

import (
	"io"

	"github.com/guliangiam/guliangiam/internal/platform/httpbody"
)

// maxSyncerResponseBodyBytes bounds external directory JSON responses.
// Directory pagination can carry hundreds of users/groups (including group
// members), so the ceiling follows the Okta pagination precedent of 8 MiB.
// It applies only to buffered external HTTP response bodies, not to
// streaming, LDAP or database reads.
const maxSyncerResponseBodyBytes int64 = 8 << 20

// readSyncerBody reads an external HTTP response body up to
// maxSyncerResponseBodyBytes. A body of exactly the limit is accepted; one
// extra byte makes it return an error wrapping httpbody.ErrBodyTooLarge
// (matchable with errors.Is). The caller remains responsible for closing the
// original response body. It is intended for buffered directory JSON
// payloads and is not suitable for streaming responses.
func readSyncerBody(r io.Reader) ([]byte, error) {
	return httpbody.ReadLimited(r, maxSyncerResponseBodyBytes)
}
