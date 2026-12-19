package middleware

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	guuid "github.com/google/uuid"

	"github.com/guliangiam/guliangiam/internal/domain/idempotency"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	httperr "github.com/guliangiam/guliangiam/internal/platform/http"
)

// IdempotencyKeyHeader is the standard header clients send with write requests
// to achieve end-to-end idempotency (ADR-018).
const IdempotencyKeyHeader = "Idempotency-Key"

type idempotencyKeyContextKey struct{}

// IdempotencyKeyFromContext returns the validated key bound to this request.
// It is available to downstream use cases that must fix a provider-side
// idempotency reference before a network call.
func IdempotencyKeyFromContext(ctx context.Context) string {
	key, _ := ctx.Value(idempotencyKeyContextKey{}).(string)
	return key
}

// IdempotencyReplayedHeader is the response header set when a request was
// served from cache rather than executed fresh.
const IdempotencyReplayedHeader = "Idempotency-Replayed"

// idempotencyBodyLimit bounds how much of a keyed request body the middleware
// can fingerprint. Larger keyed bodies are rejected with 413 (never executed
// without an idempotency record); unkeyed naturally-idempotent requests bypass
// this middleware and remain subject to the bootstrap request-body wall.
const idempotencyBodyLimit = 1 << 20 // 1 MiB
const idempotencyResponseLimit = 1 << 20
const maxIdempotencyKeyLength = 36 // canonical UUIDv7 length; ULID is 26

// idempotencyCompleteTimeout bounds the post-response Complete write, which
// runs on a context detached from the request (BE-E-06) so a client
// disconnect cannot strand the record in in_progress.
const idempotencyCompleteTimeout = 5 * time.Second

// IdempotencyMiddleware enforces HTTP write idempotency per ADR-018.
//
// POST and PATCH require a key (428 when absent). Full-field PUT and conditional
// DELETE may omit it, but every supplied key is validated and recorded. DELETE
// is not exempt: its downstream side effects need the same replay protection.
// identity must resolve the trusted organization ID and authenticated user or
// client ID from verified context, never from request parameters.
func IdempotencyMiddleware(repo idempotency.Repository, identity func(ctx context.Context) (organizationID, subject string), exempt ...func(*http.Request) bool) func(http.Handler) http.Handler {
	var exemptRequest func(*http.Request) bool
	if len(exempt) > 0 {
		exemptRequest = exempt[0]
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if exemptRequest != nil && exemptRequest(r) {
				next.ServeHTTP(w, r)
				return
			}
			switch r.Method {
			case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			default:
				next.ServeHTTP(w, r)
				return
			}

			key := r.Header.Get(IdempotencyKeyHeader)
			if key == "" {
				if r.Method == http.MethodPost || r.Method == http.MethodPatch {
					httperr.WriteError(w, r, apperrors.NewPreconditionRequired("idempotency: Idempotency-Key is required"))
					return
				}
				next.ServeHTTP(w, r)
				return
			}
			if !validIdempotencyKey(key) {
				httperr.WriteError(w, r, apperrors.NewUnprocessableEntity("idempotency: Idempotency-Key must be a canonical UUIDv7 or ULID"))
				return
			}

			// LimitReader(limit+1) detects overflow without truncation. Restore the
			// entire stream before rejecting so observers and downstream readers never
			// receive a corrupted prefix.
			body, err := io.ReadAll(io.LimitReader(r.Body, idempotencyBodyLimit+1))
			if err != nil {
				var tooLarge *http.MaxBytesError
				if errors.As(err, &tooLarge) {
					httperr.WriteError(w, r, apperrors.NewRequestEntityTooLarge("idempotency: request body exceeds fingerprinting limit"))
					return
				}
				httperr.WriteError(w, r, apperrors.NewInvalidArgument("idempotency: read request body"))
				return
			}
			r.Body = struct {
				io.Reader
				io.Closer
			}{
				Reader: io.MultiReader(bytes.NewReader(body), r.Body),
				Closer: r.Body,
			}
			if len(body) > idempotencyBodyLimit {
				httperr.WriteError(w, r, apperrors.NewRequestEntityTooLarge("idempotency: request body exceeds fingerprinting limit"))
				return
			}
			_ = r.Body.Close()
			r.Body = io.NopCloser(bytes.NewReader(body))

			hash := requestFingerprint(r, body)
			organizationID, subject := identity(r.Context())
			if organizationID == "" || subject == "" {
				httperr.WriteError(w, r, apperrors.NewUnauthorized("idempotency: authenticated identity required"))
				return
			}
			scope := idempotency.ScopeFor(idempotencyResource(r.URL.Path), organizationID, subject)

			rec := &idempotency.Record{
				OrganizationID: &organizationID,
				Scope:          scope,
				Key:            key,
				RequestMethod:  r.Method,
				RequestPath:    r.URL.Path,
				RequestHash:    hash,
			}

			if repo == nil {
				httperr.WriteError(w, r, apperrors.NewInternal("idempotency: service unavailable"))
				return
			}
			existing, acquired, err := repo.TryAcquire(r.Context(), rec)
			if err != nil {
				slog.WarnContext(r.Context(), "idempotency: acquire failed; failing closed", "error", err)
				httperr.WriteError(w, r, apperrors.NewInternal("idempotency: service unavailable"))
				return
			}

			if !acquired && existing == nil {
				httperr.WriteError(w, r, apperrors.NewInternal("idempotency: service unavailable"))
				return
			}

			if !acquired && existing != nil {
				// 已有记录 — 检查状态 + 哈希
				if existing.RequestHash != hash {
					// 同键不同体 → 409 Conflict
					httperr.WriteError(w, r, apperrors.NewConflict(
						"idempotency: key reused with different request body"))
					return
				}
				switch existing.Status {
				case idempotency.StatusSucceeded:
					// 成功的缓存响应
					w.Header().Set(IdempotencyReplayedHeader, "true")
					// 还原捕获的 Content-Type（BE-E-12）；旧行 NULL/空则保持
					// 既有默认行为（不设置显式头，由 net/http 按 body 嗅探）。
					if existing.ContentType != nil && *existing.ContentType != "" {
						w.Header().Set("Content-Type", *existing.ContentType)
					}
					w.WriteHeader(intSafe(existing.ResponseStatus, 200))
					if existing.ResponseBody != nil {
						if _, err := w.Write([]byte(*existing.ResponseBody)); err != nil {
							slog.Warn("idempotency: replay response write failed", "error", err)
						}
					}
					return
				case idempotency.StatusInProgress:
					// Another request owns the key. This is a retryable conflict, not
					// a backend outage (规范 4.9.1).
					w.Header().Set("Retry-After", "2")
					httperr.WriteError(w, r, apperrors.NewConflict(
						"idempotency: request in progress, retry later"))
					return
				case idempotency.StatusFailed:
					// 失败的请求 — 不缓存，允许重试。重新执行并捕获终态（BE-E-12）：
					// A repository that cannot atomically reclaim a failed row may
					// return it as non-acquired. Preserve retry compatibility by
					// completing the reused row; PostgreSQL/MySQL now reclaim it directly.
					rec.ID = existing.ID
				}
			}

			// 成功获取（或 failed 重试）— 包装 ResponseWriter 来捕获响应。
			// Expose only the validated key, never a raw/unvalidated header.
			r = r.WithContext(context.WithValue(r.Context(), idempotencyKeyContextKey{}, key))
			cw := &captureWriter{ResponseWriter: w}
			next.ServeHTTP(cw, r)

			if cw.overflow {
				slog.WarnContext(r.Context(), "idempotency: response exceeds replay limit; retaining in_progress record",
					"scope", scope,
					"request_path", r.URL.Path,
					"status", cw.status,
				)
				return
			}

			// 记录响应
			status := idempotency.StatusSucceeded
			if cw.status >= 500 {
				status = idempotency.StatusFailed
			}
			respBody := cw.body.String()
			// 还原捕获的显式 Content-Type（BE-E-12）：在首次写出时取值，
			// 只记录 handler 显式设置的头；未设置则为空 → 存 NULL，
			// 回放保持既有默认行为（由 net/http 按 body 嗅探）。
			respContentType := cw.contentType
			// Complete 必须脱离请求取消（BE-E-06）：客户端断连会取消 r.Context()，
			// 若沿用该 ctx，落库失败会让行滞留 in_progress，同 key 后续请求最长
			// 409 到 24h 过期。WithoutCancel 保留 trace 等值，仅剥离取消信号。
			completeCtx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), idempotencyCompleteTimeout)
			defer cancel()
			if err := repo.Complete(completeCtx, rec.ID, status, cw.status, respBody, respContentType); err != nil {
				slog.WarnContext(completeCtx, "idempotency: complete failed",
					"error", err,
					"scope", scope,
					"request_path", r.URL.Path,
					"status", cw.status,
				)
			}
		})
	}
}

func validIdempotencyKey(key string) bool {
	if key == "" || len(key) > maxIdempotencyKeyLength {
		return false
	}
	if len(key) == 36 {
		id, err := guuid.Parse(key)
		return err == nil && id.String() == key && id.Version() == guuid.Version(7) && id.Variant() == guuid.RFC4122
	}
	if len(key) != 26 || key[0] > '7' {
		return false
	}
	const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	for i := 0; i < len(key); i++ {
		if strings.IndexByte(alphabet, key[i]) < 0 {
			return false
		}
	}
	return true
}

// idempotencyResource keeps the face/resource and concrete path in one scope
// component. The concrete path prevents a key for one item from replaying a
// write to another item with an identical body.
func idempotencyResource(path string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) > 2 && isVersionSegment(parts[1]) && (parts[0] == "api" || parts[0] == "scim") {
		parts = parts[2:]
	}
	resource := "root"
	if len(parts) > 0 && parts[0] != "" {
		resource = parts[0]
	}
	return resource + ":" + path
}

func isVersionSegment(s string) bool {
	return len(s) > 1 && s[0] == 'v' && strings.Trim(s[1:], "0123456789") == ""
}

func requestFingerprint(r *http.Request, body []byte) string {
	h := sha256.New()
	_, _ = h.Write([]byte(r.Method))
	_, _ = h.Write([]byte{'\n'})
	_, _ = h.Write([]byte(r.URL.RequestURI()))
	_, _ = h.Write([]byte{'\n'})
	_, _ = h.Write([]byte(r.Header.Get("Content-Type")))
	_, _ = h.Write([]byte{'\n'})
	_, _ = h.Write([]byte(r.Header.Get("If-Match")))
	_, _ = h.Write([]byte{'\n'})
	_, _ = h.Write([]byte(r.Header.Get("If-None-Match")))
	_, _ = h.Write([]byte{'\n'})
	_, _ = h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

func intSafe(p *int, def int) int {
	if p != nil && *p >= 100 && *p <= 999 {
		return *p
	}
	return def
}

// captureWriter wraps http.ResponseWriter to capture the status code + body
// and the explicit Content-Type at first write (BE-E-12). The header must be
// sampled before the underlying writer flushes: httptest.ResponseRecorder
// backfills a sniffed Content-Type into its header map on Write, which would
// otherwise be mistaken for a handler-set value.
type captureWriter struct {
	http.ResponseWriter
	status      int
	body        bytes.Buffer
	contentType string
	overflow    bool
}

func (c *captureWriter) capture(p []byte) {
	if c.overflow || len(p) == 0 {
		return
	}
	remaining := idempotencyResponseLimit - c.body.Len()
	if len(p) > remaining {
		c.overflow = true
		c.body.Reset()
		return
	}
	_, _ = c.body.Write(p)
}

func (c *captureWriter) WriteHeader(code int) {
	c.status = code
	c.contentType = c.Header().Get("Content-Type")
	c.ResponseWriter.WriteHeader(code)
}

func (c *captureWriter) Write(b []byte) (int, error) {
	if c.status == 0 {
		c.status = http.StatusOK
		c.contentType = c.Header().Get("Content-Type")
	}
	n, err := c.ResponseWriter.Write(b)
	c.capture(b[:n])
	if c.contentType == "" && n > 0 {
		c.contentType = c.Header().Get("Content-Type")
	}
	return n, err
}

func (c *captureWriter) Unwrap() http.ResponseWriter {
	return c.ResponseWriter
}

func (c *captureWriter) FlushError() error {
	if c.status == 0 {
		c.WriteHeader(http.StatusOK)
	}
	return http.NewResponseController(c.ResponseWriter).Flush()
}

func (c *captureWriter) Flush() {
	_ = c.FlushError()
}

func (c *captureWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return http.NewResponseController(c.ResponseWriter).Hijack()
}

func (c *captureWriter) Push(target string, opts *http.PushOptions) error {
	if pusher, ok := c.ResponseWriter.(http.Pusher); ok {
		return pusher.Push(target, opts)
	}
	return http.ErrNotSupported
}

func (c *captureWriter) ReadFrom(src io.Reader) (int64, error) {
	return io.Copy(struct{ io.Writer }{c}, src)
}
