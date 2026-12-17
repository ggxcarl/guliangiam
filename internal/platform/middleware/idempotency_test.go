package middleware

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guliangiam/guliangiam/internal/domain/idempotency"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
)

// stubIdempotencyRepository drives the middleware through the three denial
// branches without a database. TryAcquire never completes a record here: every
// test asserts a response the middleware writes before delegating downstream.
type stubIdempotencyRepository struct {
	existing     *idempotency.Record
	acquired     bool
	acquireCalls int
	lastRecord   *idempotency.Record
	completed    bool
}

func (r *stubIdempotencyRepository) GetByScopeAndKey(context.Context, string, string) (*idempotency.Record, error) {
	return nil, nil
}

func (r *stubIdempotencyRepository) TryAcquire(_ context.Context, rec *idempotency.Record) (*idempotency.Record, bool, error) {
	r.acquireCalls++
	r.lastRecord = rec
	return r.existing, r.acquired, nil
}

func (r *stubIdempotencyRepository) Complete(context.Context, string, idempotency.Status, int, string, string) error {
	r.completed = true
	return nil
}

// errReader fails on the first Read so io.ReadAll(io.LimitReader(...)) returns
// the same error the middleware turns into a 400.
type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }

func serveIdempotency(repo idempotency.Repository, body io.Reader, requestID string) *httptest.ResponseRecorder {
	handler := IdempotencyMiddleware(repo, func(context.Context) (string, string) { return "acme", "user-1" })(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			panic("idempotency denial branches must not call the next handler")
		}))
	request := httptest.NewRequest(http.MethodPost, "/api/v1/users", body)
	request.Header.Set(IdempotencyKeyHeader, "0193a7e2-7a3b-700c-9f2a-1b9c0a4d7e99")
	return serveMiddlewareWithRequestID(handler, request, requestID)
}

func TestIdempotencyMiddleware_ExposesValidatedKeyToDownstream(t *testing.T) {
	repo := &stubIdempotencyRepository{acquired: true}
	var got string
	handler := IdempotencyMiddleware(repo, func(context.Context) (string, string) { return "org-1", "user-1" })(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = IdempotencyKeyFromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		}))
	const key = "0193a7e2-7a3b-700c-9f2a-1b9c0a4d7e99"
	req := httptest.NewRequest(http.MethodPost, "/api/v1/payments/pay-1/refund", strings.NewReader(`{"amount":20}`))
	req.Header.Set(IdempotencyKeyHeader, key)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, key, got)
}

func TestIdempotencyMiddleware_ExemptCallbackSkipsClientKeyGate(t *testing.T) {
	repo := &stubIdempotencyRepository{}
	var nextCalls int
	handler := IdempotencyMiddleware(repo, func(context.Context) (string, string) { return "", "" },
		func(r *http.Request) bool { return r.URL.Path == "/api/v1/payments/notify/stripe" })(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			nextCalls++
			w.WriteHeader(http.StatusOK)
		}))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/payments/notify/stripe", strings.NewReader("provider-body"))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || nextCalls != 1 || repo.acquireCalls != 0 {
		t.Fatalf("exempt callback status/next/acquire = %d/%d/%d", rec.Code, nextCalls, repo.acquireCalls)
	}

	protected := httptest.NewRequest(http.MethodPost, "/api/v1/payments/stripe/refund", http.NoBody)
	protectedRec := httptest.NewRecorder()
	handler.ServeHTTP(protectedRec, protected)
	if protectedRec.Code != http.StatusPreconditionRequired || nextCalls != 1 {
		t.Fatalf("sibling write must keep idempotency gate: status=%d next=%d", protectedRec.Code, nextCalls)
	}
}

func TestIdempotencyMiddleware_UnreadableBodyCanonicalEnvelope(t *testing.T) {
	repo := &stubIdempotencyRepository{}
	recorder := serveIdempotency(repo, errReader{err: errors.New("body read failed")}, "req-e1b3-idem-400")

	assertUnifiedErrorBody(t, recorder, http.StatusBadRequest,
		string(apperrors.CodeInvalidArgument), "idempotency: read request body", "req-e1b3-idem-400")
	if repo.acquireCalls != 0 {
		t.Errorf("TryAcquire calls = %d, want 0 when the body cannot be read", repo.acquireCalls)
	}
}

func TestIdempotencyMiddleware_FingerprintIncludesRequestTarget(t *testing.T) {
	repo := &stubIdempotencyRepository{acquired: true}
	handler := IdempotencyMiddleware(repo, func(context.Context) (string, string) { return "acme", "user-1" })(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	serve := func(target string) {
		request := httptest.NewRequest(http.MethodPost, target, strings.NewReader(`{"enabled":true}`))
		request.Header.Set(IdempotencyKeyHeader, "0193a7e2-7a3b-700c-9f2a-1b9c0a4d7e99")
		recorder := serveMiddlewareWithRequestID(handler, request, "req-idem-fingerprint")
		if recorder.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204", recorder.Code)
		}
	}

	serve("/api/v1/users?mode=invite")
	firstHash := repo.lastRecord.RequestHash
	serve("/api/v1/users?mode=reactivate")
	if repo.lastRecord.RequestHash == firstHash {
		t.Fatal("different request targets must produce different idempotency fingerprints")
	}
}

func TestIdempotencyMiddleware_FingerprintIncludesOperationSemantics(t *testing.T) {
	body := []byte(`{"enabled":true}`)
	base := func() *http.Request {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/users/1", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("If-Match", `"rev-1"`)
		return req
	}
	want := requestFingerprint(base(), body)
	for _, tc := range []struct {
		name   string
		mutate func(*http.Request)
	}{
		{name: "method", mutate: func(r *http.Request) { r.Method = http.MethodPut }},
		{name: "target", mutate: func(r *http.Request) { r.URL.RawQuery = "mode=reactivate" }},
		{name: "content type", mutate: func(r *http.Request) { r.Header.Set("Content-Type", "application/x-www-form-urlencoded") }},
		{name: "if match", mutate: func(r *http.Request) { r.Header.Set("If-Match", `"rev-2"`) }},
		{name: "if none match", mutate: func(r *http.Request) { r.Header.Set("If-None-Match", "*") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := base()
			tc.mutate(req)
			if got := requestFingerprint(req, body); got == want {
				t.Fatal("changed operation semantics must produce a different fingerprint")
			}
		})
	}
}

func TestIdempotencyMiddleware_KeyReuseConflictCanonicalEnvelope(t *testing.T) {
	const requestID = "req-e1b3-idem-409"
	repo := &stubIdempotencyRepository{
		existing: &idempotency.Record{
			Status:        idempotency.StatusSucceeded,
			RequestHash:   "hash-of-the-first-request",
			RequestMethod: http.MethodPost,
			RequestPath:   "/api/v1/users",
		},
		acquired: false,
	}

	recorder := serveIdempotency(repo, strings.NewReader(`{"email":"a@b.c"}`), requestID)

	assertUnifiedErrorBody(t, recorder, http.StatusConflict,
		string(apperrors.CodeConflict), "idempotency: key reused with different request body", requestID)

	// The key/scope derivation is unchanged: same tenant slug + path + header.
	if repo.lastRecord == nil {
		t.Fatal("TryAcquire was not called")
	}
	if repo.lastRecord.Scope != "users:/api/v1/users:acme:user-1" {
		t.Errorf("scope = %q, want users:/api/v1/users:acme:user-1", repo.lastRecord.Scope)
	}
	if repo.lastRecord.Key != "0193a7e2-7a3b-700c-9f2a-1b9c0a4d7e99" {
		t.Errorf("key = %q, want canonical UUIDv7", repo.lastRecord.Key)
	}
	if repo.lastRecord.RequestHash != requestFingerprint(httptest.NewRequest(http.MethodPost, "/api/v1/users", nil), []byte(`{"email":"a@b.c"}`)) {
		t.Errorf("request hash = %q, want fingerprint of method, target, semantic headers and body", repo.lastRecord.RequestHash)
	}
}

func TestIdempotencyMiddleware_InProgressConflictCanonicalEnvelope(t *testing.T) {
	const requestID = "req-e1b3-idem-503"
	body := []byte(`{"email":"a@b.c"}`)
	repo := &stubIdempotencyRepository{
		existing: &idempotency.Record{
			Status:        idempotency.StatusInProgress,
			RequestHash:   requestFingerprint(httptest.NewRequest(http.MethodPost, "/api/v1/users", nil), body),
			RequestMethod: http.MethodPost,
			RequestPath:   "/api/v1/users",
		},
		acquired: false,
	}

	recorder := serveIdempotency(repo, strings.NewReader(string(body)), requestID)

	assertUnifiedErrorBody(t, recorder, http.StatusConflict,
		string(apperrors.CodeConflict), "idempotency: request in progress, retry later", requestID)
	if retryAfter := recorder.Header().Get("Retry-After"); retryAfter != "2" {
		t.Errorf("Retry-After = %q, want 2 (unchanged retry semantics)", retryAfter)
	}
}
