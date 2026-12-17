package orders

import (
	"context"
	"errors"
	"testing"
	"time"

	commerceuow "github.com/guliangiam/guliangiam/internal/app/uow/commerce"
	domain "github.com/guliangiam/guliangiam/internal/domain/orders"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

type fakeCallbackReceiptStore struct {
	receipts         map[string]*CallbackReceipt
	createErr        error
	updateErr        error
	lookupErr        error
	createCalls      int
	updateCalls      int
	lookupCalls      int
	lookupSequence   []error
	lookupResults    []*CallbackReceipt
	uuidErr          error
	lastOrganization string
	updateChanged    bool
	failAcceptOnce   bool
	conflictCurrent  *CallbackReceipt
}

func callbackReceiptKey(channel, sha string) string { return channel + ":" + sha }

func (f *fakeCallbackReceiptStore) GetByPayloadHashForOrganization(ctx context.Context, organizationID, channel, sha string) (*CallbackReceipt, error) {
	f.lookupCalls++
	f.lastOrganization = organizationID
	if scope := tenantctx.TenantScopeFromContext(ctx); scope.Mode == tenantctx.TenantFilterStrict && scope.OrganizationID != organizationID {
		return nil, apperrors.NewForbidden("tenant scope mismatch")
	}
	if len(f.lookupSequence) > 0 {
		err := f.lookupSequence[0]
		f.lookupSequence = f.lookupSequence[1:]
		if err != nil {
			return nil, err
		}
	}
	if len(f.lookupResults) > 0 {
		receipt := f.lookupResults[0]
		f.lookupResults = f.lookupResults[1:]
		copy := *receipt
		return &copy, nil
	}
	if f.lookupErr != nil && len(f.lookupResults) == 0 {
		return nil, f.lookupErr
	}
	if receipt := f.receipts[callbackReceiptKey(channel, sha)]; receipt != nil {
		copy := *receipt
		return &copy, nil
	}
	return nil, apperrors.NewNotFound("receipt not found")
}

func (f *fakeCallbackReceiptStore) Create(ctx context.Context, receipt *CallbackReceipt) error {
	f.createCalls++
	f.lastOrganization = receipt.OrganizationID
	if f.createErr != nil {
		return f.createErr
	}
	if f.receipts == nil {
		f.receipts = map[string]*CallbackReceipt{}
	}
	copy := *receipt
	f.receipts[callbackReceiptKey(receipt.Channel, receipt.PayloadSHA256)] = &copy
	return nil
}

func (f *fakeCallbackReceiptStore) UpdateExpectedRevision(ctx context.Context, receipt *CallbackReceipt) (bool, error) {
	f.updateCalls++
	f.lastOrganization = receipt.OrganizationID
	if f.updateErr != nil {
		return false, f.updateErr
	}
	if f.failAcceptOnce && receipt.ProcessState == callbackReceiptAccepted {
		f.failAcceptOnce = false
		return false, errors.New("accept result lost")
	}
	key := callbackReceiptKey(receipt.Channel, receipt.PayloadSHA256)
	current := f.receipts[key]
	if f.updateChanged || (current != nil && current.Revision != receipt.Revision) {
		if f.conflictCurrent != nil {
			copy := *f.conflictCurrent
			if f.receipts == nil {
				f.receipts = map[string]*CallbackReceipt{}
			}
			f.receipts[key] = &copy
		}
		return false, nil
	}
	copy := *receipt
	copy.Revision++
	receipt.Revision++
	f.receipts[key] = &copy
	return true, nil
}

func verifiedCallback() PaymentCallback {
	return PaymentCallback{
		Channel: "alipay", Payload: []byte("verified-body"), PayloadSHA256: "sha-256",
		Headers: map[string][]string{
			"Stripe-Signature": {"sig"}, "Authorization": {"Bearer must-not-persist"},
			"Cookie": {"session=must-not-persist"}, "X-Request-ID": {"req-1"},
		},
	}
}

func testCallbackOrder() *domain.Order {
	return &domain.Order{
		ID: "order-callback-1", OrganizationID: "org-callback", TradeNo: "trade-callback-1",
		State: domain.StatePaymentPending, Price: 10, Currency: "USD", Revision: 1,
	}
}

func newVerifiedCallbackService(t *testing.T, store CallbackReceiptStore, order *domain.Order) (Service, *mockOrderRepo, *testUnitOfWork) {
	t.Helper()
	repo := &mockOrderRepo{orders: []*domain.Order{order}}
	uow := &testUnitOfWork{orderRepo: repo, rollbackOnError: true}
	return Service{
		Clock:            fakeClock{fixedTime: time.Unix(100, 0)},
		UUID:             &fakeUUIDGenerator{fixedID: "receipt-1"},
		UOW:              commerceuow.NewUnitOfWork(uow),
		CallbackReceipts: store,
	}, repo, uow
}

type callbackUUIDErrorGenerator struct{ err error }

func (g callbackUUIDErrorGenerator) NewString() (string, error) { return "", g.err }

func TestPreparePaymentCallbackReceipt_ConfigurationAndValidationErrors(t *testing.T) {
	o := testCallbackOrder()
	if _, err := (Service{}).preparePaymentCallbackReceipt(context.Background(), o, verifiedCallback()); err == nil {
		t.Fatal("missing store must fail closed")
	}
	svc := Service{CallbackReceipts: &fakeCallbackReceiptStore{}}
	invalid := verifiedCallback()
	invalid.PayloadSHA256 = ""
	if _, err := svc.preparePaymentCallbackReceipt(context.Background(), o, invalid); err == nil {
		t.Fatal("missing payload hash must be rejected")
	}
	svc.CallbackReceipts = &fakeCallbackReceiptStore{lookupErr: errors.New("db down")}
	if _, err := svc.preparePaymentCallbackReceipt(context.Background(), o, verifiedCallback()); err == nil {
		t.Fatal("lookup failure must propagate")
	}
	svc.CallbackReceipts = &fakeCallbackReceiptStore{lookupErr: apperrors.NewNotFound("missing")}
	if _, err := svc.preparePaymentCallbackReceipt(context.Background(), o, verifiedCallback()); err == nil {
		t.Fatal("missing UUID generator must fail closed")
	}
	svc.UUID = callbackUUIDErrorGenerator{err: errors.New("uuid unavailable")}
	if _, err := svc.preparePaymentCallbackReceipt(context.Background(), o, verifiedCallback()); err == nil {
		t.Fatal("UUID generation failure must propagate")
	}
}

func TestPreparePaymentCallbackReceipt_ForeignOrganizationRecordRejected(t *testing.T) {
	store := &fakeCallbackReceiptStore{lookupResults: []*CallbackReceipt{{
		ID: "receipt-foreign", OrganizationID: "other-org", ProcessState: callbackReceiptNormalized,
	}}}
	svc := Service{CallbackReceipts: store}
	_, err := svc.preparePaymentCallbackReceipt(context.Background(), testCallbackOrder(), verifiedCallback())
	if code := apperrors.FromError(err).Code; code != apperrors.CodeForbidden {
		t.Fatalf("code = %s, want forbidden", code)
	}
}

func TestPreparePaymentCallbackReceipt_RecoveryContentionBranches(t *testing.T) {
	t.Run("update error", func(t *testing.T) {
		store := &fakeCallbackReceiptStore{
			receipts:  map[string]*CallbackReceipt{"alipay:sha-256": {OrganizationID: "org-callback", ProcessState: callbackReceiptReceived, Revision: 1}},
			updateErr: errors.New("update unavailable"),
		}
		_, err := (Service{Clock: fakeClock{}, CallbackReceipts: store}).preparePaymentCallbackReceipt(context.Background(), testCallbackOrder(), verifiedCallback())
		if err == nil {
			t.Fatal("update error must propagate")
		}
	})
	t.Run("reload error", func(t *testing.T) {
		store := &fakeCallbackReceiptStore{
			receipts:       map[string]*CallbackReceipt{"alipay:sha-256": {OrganizationID: "org-callback", ProcessState: callbackReceiptReceived, Revision: 1}},
			updateChanged:  true,
			lookupSequence: []error{nil, errors.New("reload unavailable")},
		}
		_, err := (Service{Clock: fakeClock{}, CallbackReceipts: store}).preparePaymentCallbackReceipt(context.Background(), testCallbackOrder(), verifiedCallback())
		if err == nil {
			t.Fatal("reload error must propagate")
		}
	})
	t.Run("other terminal state conflict", func(t *testing.T) {
		store := &fakeCallbackReceiptStore{
			receipts:        map[string]*CallbackReceipt{"alipay:sha-256": {OrganizationID: "org-callback", ProcessState: callbackReceiptReceived, Revision: 1}},
			updateChanged:   true,
			conflictCurrent: &CallbackReceipt{OrganizationID: "org-callback", ProcessState: "rejected", Revision: 2},
		}
		_, err := (Service{Clock: fakeClock{}, CallbackReceipts: store}).preparePaymentCallbackReceipt(context.Background(), testCallbackOrder(), verifiedCallback())
		if code := apperrors.FromError(err).Code; code != apperrors.CodePreconditionFailed {
			t.Fatalf("code = %s, want precondition failed", code)
		}
	})
}

func TestAcceptPaymentCallbackReceipt_ReloadFailureAndRevisionConflict(t *testing.T) {
	newReceipt := func() *CallbackReceipt {
		return &CallbackReceipt{OrganizationID: "org-callback", Channel: "alipay", PayloadSHA256: "sha-256", Revision: 1}
	}
	t.Run("reload error", func(t *testing.T) {
		store := &fakeCallbackReceiptStore{updateChanged: true, lookupErr: errors.New("reload unavailable")}
		err := (Service{Clock: fakeClock{}, CallbackReceipts: store}).acceptPaymentCallbackReceipt(context.Background(), newReceipt())
		if err == nil {
			t.Fatal("reload error must propagate")
		}
	})
	t.Run("nonterminal current revision", func(t *testing.T) {
		store := &fakeCallbackReceiptStore{
			updateChanged: true,
			lookupResults: []*CallbackReceipt{{ProcessState: callbackReceiptNormalized, Revision: 2}},
		}
		err := (Service{Clock: fakeClock{}, CallbackReceipts: store}).acceptPaymentCallbackReceipt(context.Background(), newReceipt())
		if code := apperrors.FromError(err).Code; code != apperrors.CodePreconditionFailed {
			t.Fatalf("code = %s, want precondition failed", code)
		}
	})
}

func TestPreparePaymentCallbackReceipt_CreateStoresClientAndEventIdentity(t *testing.T) {
	store := &fakeCallbackReceiptStore{lookupErr: apperrors.NewNotFound("missing")}
	svc := Service{Clock: fakeClock{fixedTime: time.Unix(100, 0)}, UUID: &fakeUUIDGenerator{fixedID: "receipt-1"}, CallbackReceipts: store}
	callback := verifiedCallback()
	callback.ClientIP = "192.0.2.10"
	callback.EventKey = "evt-1"
	receipt, err := svc.preparePaymentCallbackReceipt(context.Background(), testCallbackOrder(), callback)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.ClientIP == nil || *receipt.ClientIP != "192.0.2.10" || receipt.EventKey == nil || *receipt.EventKey != "evt-1" {
		t.Fatalf("callback identity not persisted: %+v", receipt)
	}
}

func TestPreparePaymentCallbackReceipt_CreateFailureIsReturned(t *testing.T) {
	store := &fakeCallbackReceiptStore{createErr: errors.New("rls denied")}
	svc := Service{
		Clock:            fakeClock{fixedTime: time.Unix(100, 0)},
		UUID:             &fakeUUIDGenerator{fixedID: "receipt-1"},
		CallbackReceipts: store,
	}
	o := testCallbackOrder()
	_, err := svc.preparePaymentCallbackReceipt(context.Background(), o, verifiedCallback())
	if err == nil {
		t.Fatal("create failure must not be swallowed")
	}
	if code := apperrors.FromError(err).Code; code != apperrors.CodePaymentReceiptStorageFailed {
		t.Fatalf("error code = %s, want payment_receipt_storage_failed", code)
	}
	if store.lastOrganization != "org-callback" {
		t.Fatalf("receipt organization = %q, want trusted order org", store.lastOrganization)
	}
}

func TestPreparePaymentCallbackReceipt_RecoversReceivedRecordWithCAS(t *testing.T) {
	store := &fakeCallbackReceiptStore{receipts: map[string]*CallbackReceipt{
		"alipay:sha-256": {
			ID: "receipt-existing", OrganizationID: "org-callback", Channel: "alipay",
			PayloadSHA256: "sha-256", ProcessState: callbackReceiptReceived, Revision: 3,
		},
	}}
	svc := Service{Clock: fakeClock{fixedTime: time.Unix(100, 0)}, CallbackReceipts: store}
	o := testCallbackOrder()
	receipt, err := svc.preparePaymentCallbackReceipt(context.Background(), o, verifiedCallback())
	if err != nil {
		t.Fatal(err)
	}
	if receipt.ID != "receipt-existing" || receipt.ProcessState != callbackReceiptNormalized || receipt.Revision != 4 {
		t.Fatalf("recovered receipt = %+v", receipt)
	}
	if store.createCalls != 0 || store.updateCalls != 1 || store.lastOrganization != "org-callback" {
		t.Fatalf("create/update/org = %d/%d/%q, want 0/1/org-callback", store.createCalls, store.updateCalls, store.lastOrganization)
	}
}

func TestPreparePaymentCallbackReceipt_NormalizedRecordDoesNotBumpRevision(t *testing.T) {
	store := &fakeCallbackReceiptStore{receipts: map[string]*CallbackReceipt{
		"alipay:sha-256": {
			ID: "receipt-existing", OrganizationID: "org-callback", Channel: "alipay",
			PayloadSHA256: "sha-256", ProcessState: callbackReceiptNormalized, Revision: 4,
		},
	}}
	svc := Service{Clock: fakeClock{fixedTime: time.Unix(100, 0)}, CallbackReceipts: store}
	receipt, err := svc.preparePaymentCallbackReceipt(context.Background(), testCallbackOrder(), verifiedCallback())
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Revision != 4 || store.updateCalls != 0 {
		t.Fatalf("normalized receipt revision=%d updates=%d, want 4/0", receipt.Revision, store.updateCalls)
	}
}

func TestNotifyVerifiedPayment_IgnoresBrowserTenantFallbackButLegacyPathChecksIt(t *testing.T) {
	callerCtx := tenantctx.WithTenantScope(context.Background(), "built-in", "built-in", tenantctx.TenantFilterOptional)
	store := &fakeCallbackReceiptStore{}
	svc, repo, _ := newVerifiedCallbackService(t, store, testCallbackOrder())
	err := svc.NotifyVerifiedPayment(callerCtx, "trade-callback-1", "alipay", "TRADE_SUCCESS", 10, "USD", verifiedCallback())
	if err != nil {
		t.Fatalf("anonymous built-in fallback must not constrain order org: %v", err)
	}
	if repo.tradeNoScopes[0].Mode != tenantctx.TenantFilterSystem {
		t.Fatalf("verified lookup scope = %s, want system", repo.tradeNoScopes[0].Mode)
	}

	legacyRepo := &mockOrderRepo{orders: []*domain.Order{testCallbackOrder()}}
	legacySvc := Service{Clock: fakeClock{fixedTime: time.Unix(100, 0)}, UOW: commerceuow.NewUnitOfWork(&testUnitOfWork{orderRepo: legacyRepo})}
	strictCtx := tenantctx.WithTenantScope(context.Background(), "other-org", "", tenantctx.TenantFilterStrict)
	if err := legacySvc.NotifyOrderPayment(strictCtx, "trade-callback-1", "alipay", "TRADE_SUCCESS", 10, "USD"); err == nil {
		t.Fatal("legacy explicit strict caller must still be checked against order organization")
	}
}

func TestNotifyVerifiedPayment_StripeOrderIDFallbackRequiresMatchingTradeNo(t *testing.T) {
	order := testCallbackOrder()
	order.ID = "7a6f6362-3133-3437-9f50-434200000001"
	order.TradeNo = "pi_test_123"
	store := &fakeCallbackReceiptStore{}
	svc, _, _ := newVerifiedCallbackService(t, store, order)
	callback := verifiedCallback()
	callback.OrderID = order.ID
	err := svc.NotifyVerifiedPayment(context.Background(), "pi_test_123", "stripe", "PAID", 10, "USD", callback)
	if err != nil {
		t.Fatalf("matching metadata order id and payment intent should resolve: %v", err)
	}

	other := testCallbackOrder()
	other.ID = "7a6f6362-3133-3437-9f50-434200000002"
	other.TradeNo = "pi_other"
	otherStore := &fakeCallbackReceiptStore{}
	otherSvc, _, _ := newVerifiedCallbackService(t, otherStore, other)
	callback.OrderID = other.ID
	err = otherSvc.NotifyVerifiedPayment(context.Background(), "pi_attacker_controlled", "stripe", "PAID", 10, "USD", callback)
	if err == nil {
		t.Fatal("metadata order reference with a different trade no must not update the order")
	}
}

func TestNotifyVerifiedPayment_AcceptedShortCircuitsBeforeBindingAndWrites(t *testing.T) {
	store := &fakeCallbackReceiptStore{receipts: map[string]*CallbackReceipt{
		"alipay:sha-256": {
			ID: "receipt-done", OrganizationID: "org-callback", Channel: "alipay",
			PayloadSHA256: "sha-256", ProcessState: callbackReceiptAccepted, Revision: 2,
		},
	}}
	svc, repo, uow := newVerifiedCallbackService(t, store, testCallbackOrder())
	// A repeated accepted event must not fail on a changed/missing amount;
	// the verified receipt is the idempotency boundary for this delivery.
	err := svc.NotifyVerifiedPayment(context.Background(), "trade-callback-1", "alipay", "TRADE_SUCCESS", 0, "", verifiedCallback())
	if err != nil {
		t.Fatal(err)
	}
	if repo.orders[0].State != domain.StatePaymentPending || repo.orders[0].Revision != 1 {
		t.Fatalf("accepted replay changed order: %+v", repo.orders[0])
	}
	if len(uow.AuditRecords()) != 0 || len(uow.AuditEvents()) != 0 {
		t.Fatalf("accepted replay wrote audit/outbox: %d/%d", len(uow.AuditRecords()), len(uow.AuditEvents()))
	}
	if store.updateCalls != 0 {
		t.Fatalf("terminal receipt writes = %d, want 0", store.updateCalls)
	}
}

func TestNotifyVerifiedPayment_OrderCommittedThenAcceptFails_RetryConverges(t *testing.T) {
	store := &fakeCallbackReceiptStore{failAcceptOnce: true}
	svc, repo, uow := newVerifiedCallbackService(t, store, testCallbackOrder())
	callback := verifiedCallback()
	err := svc.NotifyVerifiedPayment(context.Background(), "trade-callback-1", "alipay", "TRADE_SUCCESS", 10, "USD", callback)
	if err == nil {
		t.Fatal("lost accept result must be returned so the gateway retries")
	}
	if repo.orders[0].State != domain.StatePaid || repo.orders[0].Revision != 2 {
		t.Fatalf("order must remain committed after receipt ACK failure: %+v", repo.orders[0])
	}
	beforeRecords, beforeEvents := len(uow.AuditRecords()), len(uow.AuditEvents())
	if err := svc.NotifyVerifiedPayment(context.Background(), "trade-callback-1", "alipay", "TRADE_SUCCESS", 10, "USD", callback); err != nil {
		t.Fatal(err)
	}
	if repo.orders[0].State != domain.StatePaid || repo.orders[0].Revision != 2 {
		t.Fatalf("retry changed order again: state=%s revision=%d", repo.orders[0].State, repo.orders[0].Revision)
	}
	if len(uow.AuditRecords()) != beforeRecords || len(uow.AuditEvents()) != beforeEvents {
		t.Fatalf("retry duplicated audit/outbox: records %d→%d events %d→%d", beforeRecords, len(uow.AuditRecords()), beforeEvents, len(uow.AuditEvents()))
	}
	if got := store.receipts["alipay:sha-256"].ProcessState; got != callbackReceiptAccepted {
		t.Fatalf("receipt state = %s, want accepted", got)
	}
}

func TestNotifyVerifiedPayment_AcceptUpdateFailureReturnsError(t *testing.T) {
	store := &fakeCallbackReceiptStore{updateErr: errors.New("db unavailable")}
	svc, _, _ := newVerifiedCallbackService(t, store, testCallbackOrder())
	err := svc.NotifyVerifiedPayment(context.Background(), "trade-callback-1", "alipay", "TRADE_SUCCESS", 10, "USD", verifiedCallback())
	if err == nil {
		t.Fatal("accept update failure must trigger gateway retry")
	}
}

func TestAcceptPaymentCallbackReceipt_ContendedAcceptedConverges(t *testing.T) {
	store := &fakeCallbackReceiptStore{
		updateChanged: true,
		conflictCurrent: &CallbackReceipt{
			ID: "receipt-1", OrganizationID: "org-callback", Channel: "alipay", PayloadSHA256: "sha-256",
			ProcessState: callbackReceiptAccepted, Revision: 9,
		},
	}
	svc := Service{Clock: fakeClock{fixedTime: time.Unix(100, 0)}, CallbackReceipts: store}
	receipt := &CallbackReceipt{
		ID: "receipt-1", OrganizationID: "org-callback", Channel: "alipay", PayloadSHA256: "sha-256",
		ProcessState: callbackReceiptNormalized, Revision: 1,
	}
	if err := svc.acceptPaymentCallbackReceipt(context.Background(), receipt); err != nil {
		t.Fatalf("concurrent accepted state must be idempotent: %v", err)
	}
}

func TestPreparePaymentCallbackReceipt_ForeignOrganizationLookupUsesTrustedOrder(t *testing.T) {
	store := &fakeCallbackReceiptStore{lookupErr: apperrors.NewNotFound("not found")}
	svc := Service{Clock: fakeClock{fixedTime: time.Unix(100, 0)}, UUID: &fakeUUIDGenerator{fixedID: "receipt-1"}, CallbackReceipts: store}
	ctx := tenantctx.WithTenantScope(context.Background(), "org-callback", "", tenantctx.TenantFilterStrict)
	if _, err := svc.preparePaymentCallbackReceipt(ctx, testCallbackOrder(), verifiedCallback()); err != nil {
		t.Fatal(err)
	}
	if store.lastOrganization != "org-callback" {
		t.Fatalf("lookup organization = %q, want trusted order org", store.lastOrganization)
	}
}

func TestPreparePaymentCallbackReceipt_RejectsTerminalRejectedRecord(t *testing.T) {
	store := &fakeCallbackReceiptStore{receipts: map[string]*CallbackReceipt{
		"alipay:sha-256": {
			ID: "receipt-rejected", OrganizationID: "org-callback", Channel: "alipay",
			PayloadSHA256: "sha-256", ProcessState: "rejected", Revision: 2,
		},
	}}
	svc := Service{CallbackReceipts: store}
	_, err := svc.preparePaymentCallbackReceipt(context.Background(), testCallbackOrder(), verifiedCallback())
	if code := apperrors.FromError(err).Code; code != apperrors.CodePaymentInvalidTransition {
		t.Fatalf("code = %s, want payment_invalid_transition", code)
	}
}

func TestCallbackAuditHeaders_FiltersCredentials(t *testing.T) {
	headers := CallbackAuditHeaders(verifiedCallback().Headers)
	if _, ok := headers["Authorization"]; ok {
		t.Fatal("authorization header must not be persisted")
	}
	if _, ok := headers["Cookie"]; ok {
		t.Fatal("cookie header must not be persisted")
	}
	if headers["Stripe-Signature"] != "sig" || headers["X-Request-ID"] != "req-1" {
		t.Fatalf("protocol headers not retained: %+v", headers)
	}
}
