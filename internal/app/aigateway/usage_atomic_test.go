package aigateway

import (
	"context"
	"errors"
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/aigateway"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/logging"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	dto "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"strings"
)

func assertSingleQuotaIncr(t *testing.T, meter *mockQuotaMeter, prefix string, want int64) {
	t.Helper()
	var keys []string
	for key := range meter.incrs {
		if strings.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
	}
	require.Len(t, keys, 1, "quota keys with prefix %s: %v", prefix, keys)
	assert.Equal(t, want, meter.incrs[keys[0]])
}

func TestGatewayService_Chat_UsageMetadataComplete(t *testing.T) {
	svc, _, _, usageLogs := makeService(t)
	ctx := logging.WithRequestIDs(context.Background(), logging.RequestIDs{RequestID: "req-usage-1"})

	if _, err := svc.Chat(ctx, "hash-xyz", "gpt-4", makeValidReq()); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if usageLogs.last == nil {
		t.Fatal("usage log was not persisted")
	}
	if usageLogs.last.APIKeyID == nil || *usageLogs.last.APIKeyID != "k-1" {
		t.Errorf("APIKeyID = %v, want k-1", usageLogs.last.APIKeyID)
	}
	if usageLogs.last.RequestID != "req-usage-1" {
		t.Errorf("RequestID = %q, want req-usage-1", usageLogs.last.RequestID)
	}
	if usageLogs.last.PriceVersionID == nil || *usageLogs.last.PriceVersionID != "pv-1" {
		t.Errorf("PriceVersionID = %v, want pv-1", usageLogs.last.PriceVersionID)
	}
}

func TestGatewayService_Chat_UsageFailureReturnsExplicitError(t *testing.T) {
	svc, _, _, usageLogs := makeService(t)
	usageLogs.err = errors.New("usage store unavailable")

	resp, err := svc.Chat(context.Background(), "hash-xyz", "gpt-4", makeValidReq())
	if err == nil {
		t.Fatal("completed upstream call with failed usage ledger must return an explicit error")
	}
	if resp != nil {
		t.Fatal("failed usage ledger must not be reported as a successful metered response")
	}
	if apperrors.FromError(err).Code != apperrors.CodeUnavailable {
		t.Fatalf("error code = %q, want %q", apperrors.FromError(err).Code, apperrors.CodeUnavailable)
	}
}

func TestGatewayService_Chat_UsageFailureDoesNotEnqueue(t *testing.T) {
	svc, _, _, usageLogs := makeService(t)
	outbox := &mockOutboxRepo{}
	svc.Outbox = outbox
	svc.UoW.(*mockAIGatewayUoW).outbox = outbox
	usageLogs.err = errors.New("usage store unavailable")

	if _, err := svc.Chat(context.Background(), "hash-xyz", "gpt-4", makeValidReq()); err == nil {
		t.Fatal("expected usage ledger failure")
	}
	if got := findOutboxEvent(outbox, "llm_usage", "ai.usage.recorded"); got != nil {
		t.Fatal("usage failure must not leave an ai.usage.recorded event")
	}
}

func TestGatewayService_Chat_OutboxFailureReturnsExplicitErrorAndRollsBackUsage(t *testing.T) {
	svc, _, _, usageLogs := makeService(t)
	outbox := &mockOutboxRepo{err: errors.New("outbox unavailable")}
	svc.Outbox = outbox
	tx := svc.UoW.(*mockAIGatewayUoW)
	tx.outbox = outbox

	resp, err := svc.Chat(context.Background(), "hash-xyz", "gpt-4", makeValidReq())
	if err == nil {
		t.Fatal("outbox failure must fail the atomic usage transaction")
	}
	if resp != nil {
		t.Fatal("outbox failure must not be reported as a successful metered response")
	}
	if usageLogs.calls != 0 || usageLogs.last != nil {
		t.Fatal("outbox failure must roll back the staged usage row")
	}
	if len(outbox.events) != 0 || tx.rollbacks != 1 {
		t.Fatal("outbox failure must roll back the staged event")
	}
}

func TestGatewayService_Chat_MissingTransactionPortFailsClosed(t *testing.T) {
	svc, _, upstream, _ := makeService(t)
	svc.UoW = nil

	resp, err := svc.Chat(context.Background(), "hash-xyz", "gpt-4", makeValidReq())
	if err == nil || resp != nil {
		t.Fatal("missing UoW must not report a successful metered response")
	}
	if upstream.chatCalls != 1 {
		t.Fatal("fixture must prove upstream completed before ledger failure")
	}
}

func TestGatewayService_Chat_MissingUsageLedgerFailsClosed(t *testing.T) {
	svc, _, _, _ := makeService(t)
	svc.UoW.(*mockAIGatewayUoW).usage = nil

	if _, err := svc.Chat(context.Background(), "hash-xyz", "gpt-4", makeValidReq()); err == nil {
		t.Fatal("missing usage ledger must fail closed")
	}
}

func TestGatewayService_Chat_UsageFailureIsNotCountedAsSuccessfulCall(t *testing.T) {
	svc, router, _, usageLogs := makeService(t)
	router.res.Provider.ID = "p-ledger-failure"
	router.res.Model.ID = "m-ledger-failure"
	usageLogs.err = errors.New("usage store unavailable")

	if _, err := svc.Chat(context.Background(), "hash-xyz", "gpt-4", makeValidReq()); err == nil {
		t.Fatal("expected usage ledger failure")
	}

	if got := gatewayCallCount(t, "p-ledger-failure", "m-ledger-failure", "success", "chat"); got != 0 {
		t.Fatalf("ledger failure must not increment successful gateway calls: got %v", got)
	}
	if got := gatewayCallCount(t, "p-ledger-failure", "m-ledger-failure", "failure", "chat"); got != 1 {
		t.Fatalf("ledger failure must increment failed gateway calls once: got %v", got)
	}
}

func TestGatewayService_ChatStream_UsageFailureIsCountedAsFailedCall(t *testing.T) {
	svc, router, upstream, usageLogs := makeService(t)
	router.res.Provider.ID = "p-stream-ledger-failure"
	router.res.Model.ID = "m-stream-ledger-failure"
	usageLogs.err = errors.New("usage store unavailable")
	events := make(chan *domain.CanonicalStreamEvent, 1)
	events <- &domain.CanonicalStreamEvent{
		Type:          "message_delta",
		UsageMetadata: map[string]any{"input_tokens": 10, "output_tokens": 5, "total_tokens": 15},
	}
	close(events)
	upstream.streamCh = events

	out, err := svc.ChatStream(context.Background(), "hash-xyz", "gpt-4", makeValidReq())
	if err != nil {
		t.Fatalf("unexpected stream setup error: %v", err)
	}
	for range out {
	}

	if got := gatewayCallCount(t, "p-stream-ledger-failure", "m-stream-ledger-failure", "success", "stream"); got != 0 {
		t.Fatalf("stream ledger failure must not increment successful gateway calls: got %v", got)
	}
	if got := gatewayCallCount(t, "p-stream-ledger-failure", "m-stream-ledger-failure", "failure", "stream"); got != 1 {
		t.Fatalf("stream ledger failure must increment failed gateway calls once: got %v", got)
	}
}

func TestGatewayService_ChatStream_UsageFailureDoesNotIncrementQuotaCounters(t *testing.T) {
	svc, _, upstream, usageLogs := makeService(t)
	meter := newMockQuotaMeter()
	svc.Meter = meter
	usageLogs.err = errors.New("usage store unavailable")
	events := make(chan *domain.CanonicalStreamEvent, 1)
	events <- &domain.CanonicalStreamEvent{
		Type:          "message_delta",
		UsageMetadata: map[string]any{"input_tokens": 10, "output_tokens": 5, "total_tokens": 15},
	}
	close(events)
	upstream.streamCh = events

	out, err := svc.ChatStream(context.Background(), "hash-xyz", "gpt-4", makeValidReq())
	if err != nil {
		t.Fatalf("unexpected stream setup error: %v", err)
	}
	for range out {
	}

	if len(meter.counters) != 0 || len(meter.incrs) != 0 {
		t.Fatalf("failed usage ledger must not increment post-call quota counters: counters=%v incrs=%v", meter.counters, meter.incrs)
	}
}

func TestGatewayService_ChatStream_InterruptedStreamIncrementsObservedQuota(t *testing.T) {
	svc, _, upstream, usageLogs := makeService(t)
	meter := newMockQuotaMeter()
	svc.Meter = meter
	events := make(chan *domain.CanonicalStreamEvent, 2)
	events <- &domain.CanonicalStreamEvent{
		Type:          "message_delta",
		UsageMetadata: map[string]any{"input_tokens": 100000, "output_tokens": 50000, "total_tokens": 150000},
	}
	events <- &domain.CanonicalStreamEvent{
		Type:  domain.StreamEventError,
		Error: &domain.CanonicalStreamError{Code: string(apperrors.CodeUnavailable), Message: "upstream interrupted"},
	}
	close(events)
	upstream.streamCh = events

	out, err := svc.ChatStream(context.Background(), "hash-xyz", "gpt-4", makeValidReq())
	require.NoError(t, err)
	for range out {
	}
	require.NotNil(t, usageLogs.last)
	require.Equal(t, domain.UsageStatusFailed, usageLogs.last.Status)
	assertSingleQuotaIncr(t, meter, "tpm:api_key:k-1:", 150000)
	assert.Equal(t, int64(125), meter.counters["cost:api_key:k-1:2026-10"],
		"100000 input + 50000 output tokens at the fixture price cost 1.25 USD = 125 cents")
}

func TestGatewayService_ChatStream_InterruptedStreamQuotaFailureDoesNotUndoUsageLedger(t *testing.T) {
	svc, _, upstream, usageLogs := makeService(t)
	meter := newMockQuotaMeter()
	meter.incrErr = errors.New("quota store unavailable")
	svc.Meter = meter
	events := make(chan *domain.CanonicalStreamEvent, 2)
	events <- &domain.CanonicalStreamEvent{
		Type:          "message_delta",
		UsageMetadata: map[string]any{"input_tokens": 100000, "output_tokens": 50000, "total_tokens": 150000},
	}
	events <- &domain.CanonicalStreamEvent{
		Type:  domain.StreamEventError,
		Error: &domain.CanonicalStreamError{Code: string(apperrors.CodeUnavailable), Message: "upstream interrupted"},
	}
	close(events)
	upstream.streamCh = events

	out, err := svc.ChatStream(context.Background(), "hash-xyz", "gpt-4", makeValidReq())
	require.NoError(t, err)
	for range out {
	}
	require.NotNil(t, usageLogs.last)
	require.Equal(t, domain.UsageStatusFailed, usageLogs.last.Status)
	assert.Equal(t, 100000, usageLogs.last.InputTokens)
	assert.Empty(t, meter.counters, "a failed Incr must not fabricate accounted quota")
}

func TestGatewayService_ChatStream_ClientCancelWithUsageIncrementsObservedQuota(t *testing.T) {
	svc, _, upstream, _ := makeService(t)
	meter := newMockQuotaMeter()
	svc.Meter = meter
	ctx, cancel := context.WithCancel(context.Background())
	events := make(chan *domain.CanonicalStreamEvent, 2)
	events <- &domain.CanonicalStreamEvent{
		Type:          "message_delta",
		UsageMetadata: map[string]any{"input_tokens": 100000, "output_tokens": 50000, "total_tokens": 150000},
	}
	close(events)
	upstream.streamCh = events

	out, err := svc.ChatStream(ctx, "hash-xyz", "gpt-4", makeValidReq())
	require.NoError(t, err)
	// Stop consuming and cancel before the tee reaches accounting. The tee must
	// still drain upstream and commit quota with an independent context.
	cancel()
	for range out {
	}

	assertSingleQuotaIncr(t, meter, "tpm:api_key:k-1:", 150000)
	month := svc.Clock.Now().Format("2006-01")
	assert.Equal(t, int64(125), meter.counters["cost:api_key:k-1:"+month])
}

func TestGatewayService_ChatStream_InterruptedStreamPreservesObservedUsage(t *testing.T) {
	svc, router, upstream, usageLogs := makeService(t)
	router.res.Provider.ID = "p-stream-interrupted"
	router.res.Model.ID = "m-stream-interrupted"
	events := make(chan *domain.CanonicalStreamEvent, 2)
	events <- &domain.CanonicalStreamEvent{
		Type:          "message_delta",
		UsageMetadata: map[string]any{"input_tokens": 10, "output_tokens": 5, "total_tokens": 15},
	}
	events <- &domain.CanonicalStreamEvent{
		Type:  domain.StreamEventError,
		Error: &domain.CanonicalStreamError{Code: string(apperrors.CodeUnavailable), Message: "upstream interrupted"},
	}
	close(events)
	upstream.streamCh = events

	out, err := svc.ChatStream(context.Background(), "hash-xyz", "gpt-4", makeValidReq())
	if err != nil {
		t.Fatalf("unexpected stream setup error: %v", err)
	}
	for range out {
	}

	if usageLogs.last == nil {
		t.Fatal("interrupted stream must persist its observed usage")
	}
	if usageLogs.last.Status != domain.UsageStatusFailed {
		t.Fatalf("status = %q, want %q", usageLogs.last.Status, domain.UsageStatusFailed)
	}
	if usageLogs.last.InputTokens != 10 || usageLogs.last.OutputTokens != 5 || usageLogs.last.TotalTokens != 15 {
		t.Fatalf("interrupted stream lost observed tokens: %+v", usageLogs.last)
	}
	if got := gatewayTokenCount(t, "p-stream-interrupted", "m-stream-interrupted", "input"); got != 10 {
		t.Fatalf("observed input tokens metric = %v, want 10", got)
	}
	if got := gatewayTokenCount(t, "p-stream-interrupted", "m-stream-interrupted", "output"); got != 5 {
		t.Fatalf("observed output tokens metric = %v, want 5", got)
	}
}

func TestGatewayService_ChatStream_FailedUsageLedgerExposesFailureMetric(t *testing.T) {
	svc, router, upstream, usageLogs := makeService(t)
	router.res.Provider.ID = "p-stream-ledger-metric"
	router.res.Model.ID = "m-stream-ledger-metric"
	usageLogs.err = errors.New("usage store unavailable")
	events := make(chan *domain.CanonicalStreamEvent, 1)
	events <- &domain.CanonicalStreamEvent{
		Type:  domain.StreamEventError,
		Error: &domain.CanonicalStreamError{Code: string(apperrors.CodeUnavailable), Message: "upstream interrupted"},
	}
	close(events)
	upstream.streamCh = events

	labels := []string{"org-1", domain.UsageStatusFailed, string(apperrors.CodeUnavailable)}
	before := usageLedgerFailureCount(t, labels...)
	out, err := svc.ChatStream(context.Background(), "hash-xyz", "gpt-4", makeValidReq())
	if err != nil {
		t.Fatalf("unexpected stream setup error: %v", err)
	}
	for range out {
	}
	if got := usageLedgerFailureCount(t, labels...) - before; got != 1 {
		t.Fatalf("failed stream usage ledger metric delta = %v, want 1", got)
	}
}

func gatewayTokenCount(t *testing.T, providerID, modelID, tokenType string) float64 {
	t.Helper()
	var metric dto.Metric
	counter := gatewayTokensTotal.WithLabelValues("org-1", providerID, modelID, "a-1", "openai", tokenType)
	if err := counter.Write(&metric); err != nil {
		t.Fatalf("read gateway token metric: %v", err)
	}
	return metric.GetCounter().GetValue()
}

func usageLedgerFailureCount(t *testing.T, labels ...string) float64 {
	t.Helper()
	var metric dto.Metric
	counter := gatewayUsageLedgerFailures.WithLabelValues(labels...)
	if err := counter.Write(&metric); err != nil {
		t.Fatalf("read usage ledger failure metric: %v", err)
	}
	return metric.GetCounter().GetValue()
}

func TestGatewayService_Chat_ClientCancellationDoesNotCancelUsageLedger(t *testing.T) {
	svc, _, upstream, usageLogs := makeService(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	upstream.onChat = func(context.Context) { cancel() }

	var ledgerErr error
	var hasDeadline bool
	var ledgerScope tenantctx.TenantScope
	svc.UoW.(*mockAIGatewayUoW).onCreate = func(ctx context.Context, _ *domain.UsageLog) error {
		ledgerErr = ctx.Err()
		_, hasDeadline = ctx.Deadline()
		ledgerScope = tenantctx.TenantScopeFromContext(ctx)
		return ctx.Err()
	}

	resp, err := svc.Chat(ctx, "hash-xyz", "gpt-4", makeValidReq())
	if err != nil {
		t.Fatalf("client cancellation after upstream completion must not cancel the usage ledger: %v", err)
	}
	if resp == nil || usageLogs.last == nil {
		t.Fatal("usage ledger must commit after upstream completion")
	}
	if ledgerErr != nil {
		t.Fatalf("usage ledger context was canceled: %v", ledgerErr)
	}
	if !hasDeadline {
		t.Fatal("usage ledger context must have an independent deadline")
	}
	if ledgerScope.Mode != tenantctx.TenantFilterStrict || ledgerScope.OrganizationID != "org-1" {
		t.Fatalf("usage ledger lost trusted tenant scope: mode=%q org=%q", ledgerScope.Mode, ledgerScope.OrganizationID)
	}
}

func gatewayCallCount(t *testing.T, providerID, modelID, status, callType string) float64 {
	t.Helper()
	var metric dto.Metric
	counter := gatewayCallsTotal.WithLabelValues("org-1", providerID, modelID, "a-1", "openai", status, callType)
	if err := counter.Write(&metric); err != nil {
		t.Fatalf("read gateway call metric: %v", err)
	}
	return metric.GetCounter().GetValue()
}

func TestGatewayService_Chat_RejectsCrossOrganizationResolution(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*domain.RouteResolution)
	}{
		{
			name: "route",
			mutate: func(res *domain.RouteResolution) {
				res.Route.OrganizationID = "org-other"
			},
		},
		{
			name: "model",
			mutate: func(res *domain.RouteResolution) {
				res.Model.OrganizationID = "org-other"
			},
		},
		{
			name: "provider",
			mutate: func(res *domain.RouteResolution) {
				res.Provider.OrganizationID = "org-other"
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, router, upstream, _ := makeService(t)
			tc.mutate(router.res)

			if _, err := svc.Chat(context.Background(), "hash-xyz", "gpt-4", makeValidReq()); err == nil {
				t.Fatal("cross-organization route resolution must be rejected before upstream call")
			}
			if upstream.chatCalls != 0 {
				t.Fatal("cross-organization resolution reached upstream")
			}
		})
	}
}
