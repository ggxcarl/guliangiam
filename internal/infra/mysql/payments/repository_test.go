package payments

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	domain "github.com/guliangiam/guliangiam/internal/domain/payments"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var fixedReceiptTime = time.Date(2026, 10, 27, 10, 0, 0, 0, time.UTC)

func TestRefundsRepository_GetByOutRefundNoForOrganizationBindsTenant(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	columns := []string{"id", "organization_id", "payment_id", "out_refund_no", "channel", "amount", "currency", "reason", "state", "channel_refund_no", "error_code", "error_message", "requested_at", "completed_at", "created_at", "updated_at", "revision"}
	mock.ExpectQuery(regexp.QuoteMeta(refundGetByOutRefundNoForOrganization)).
		WithArgs("org-1", "stripe", "idem-1").
		WillReturnRows(sqlmock.NewRows(columns))
	_, err = NewRefundsRepository(db).GetByOutRefundNoForOrganization(t.Context(), "org-1", "stripe", "idem-1")
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeNotFound, apperrors.FromError(err).Code)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestCallbackReceiptsRepository_OrganizationLookupAndCAS(t *testing.T) {
	t.Run("organization lookup binds trusted tenant", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()
		mock.ExpectQuery(regexp.QuoteMeta(receiptGetByPayloadSHA256ForOrganization)).
			WithArgs("org-1", "alipay", "sha-256").
			WillReturnRows(sqlmock.NewRows([]string{"id"}))
		repo := NewCallbackReceiptsRepository(db)
		_, err = repo.GetByPayloadHashForOrganization(t.Context(), "org-1", "alipay", "sha-256")
		require.Error(t, err)
		assert.Equal(t, apperrors.CodeNotFound, apperrors.FromError(err).Code)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	for _, tc := range []struct {
		name        string
		rows        int64
		wantChanged bool
	}{
		{name: "revision matches", rows: 1, wantChanged: true},
		{name: "concurrent writer won", rows: 0, wantChanged: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			mock.ExpectExec(regexp.QuoteMeta(receiptUpdateExpectedRevision)).
				WithArgs(domain.ReceiptStateAccepted, sql.NullString{}, sql.NullString{}, sql.NullString{}, sql.NullString{}, fixedReceiptTime, "receipt-1", "org-1", int64(3)).
				WillReturnResult(sqlmock.NewResult(0, tc.rows))
			repo := NewCallbackReceiptsRepository(db)
			rec := &domain.CallbackReceipt{
				ID: "receipt-1", OrganizationID: "org-1", ProcessState: domain.ReceiptStateAccepted,
				UpdatedAt: fixedReceiptTime, Revision: 3,
			}
			changed, err := repo.UpdateExpectedRevision(t.Context(), rec)
			require.NoError(t, err)
			assert.Equal(t, tc.wantChanged, changed)
			wantRevision := int64(3)
			if tc.wantChanged {
				wantRevision = 4
			}
			assert.Equal(t, wantRevision, rec.Revision)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestRefundsRepository_LockPaymentForRefundScansChannelOrderNo(t *testing.T) {
	for _, tc := range []struct {
		name           string
		channelOrderNo any
		want           string
	}{
		{name: "provider order number", channelOrderNo: "pi_1", want: "pi_1"},
		{name: "null provider order number", channelOrderNo: nil, want: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newMockDB(t)
			defer db.Close()
			mock.ExpectQuery(regexp.QuoteMeta(refundLockPayment)).
				WithArgs("pay-1").
				WillReturnRows(sqlmock.NewRows([]string{
					"refunded_amount", "refunding_amount", "price", "status",
					"provider", "out_order_id", "channel_order_no", "currency",
				}).AddRow("0.10", "0.20", "100.0000", domain.StateSucceeded, "stripe", "order-1", tc.channelOrderNo, "USD"))
			locked, err := NewRefundsRepository(db).LockPaymentForRefund(context.Background(), "pay-1")
			require.NoError(t, err)
			assert.Equal(t, 0.1, locked.RefundedAmount)
			assert.Equal(t, 0.2, locked.RefundingAmount)
			assert.Equal(t, 100.0, locked.Price)
			assert.Equal(t, "order-1", locked.OutTradeNo)
			assert.Equal(t, tc.want, locked.ChannelOrderNo)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestRefundsRepository_TransitionStateFrom_ZeroRowsClassification(t *testing.T) {
	columns := []string{"id", "organization_id", "payment_id", "out_refund_no", "channel", "amount", "currency", "reason", "state", "channel_refund_no", "error_code", "error_message", "requested_at", "completed_at", "created_at", "updated_at", "revision"}
	now := time.Now()
	for _, tc := range []struct {
		name     string
		state    string
		revision int64
		want412  bool
	}{
		{name: "advanced state is idempotent noop", state: domain.RefundStateSucceeded, revision: 7},
		{name: "same state indicates stale revision", state: domain.RefundStateRequested, revision: 6, want412: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newMockDB(t)
			defer db.Close()
			mock.ExpectExec(regexp.QuoteMeta(refundTransitionStateFrom)).
				WithArgs(sqlmock.AnyArg(), domain.RefundStateFailed, sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), "refund-1", "org-1", domain.RefundStateRequested).
				WillReturnResult(sqlmock.NewResult(0, 0))
			mock.ExpectQuery(regexp.QuoteMeta(refundGetByIDForOrganization)).
				WithArgs("refund-1", "org-1").
				WillReturnRows(sqlmock.NewRows(columns).AddRow(
					"refund-1", "org-1", "pay-1", "out-1", "stripe", "12.50", "USD", "",
					tc.state, "ch-1", nil, nil, now, nil, now, now, tc.revision,
				))
			repo := NewRefundsRepository(db)
			changed, err := repo.TransitionStateFrom(context.Background(), &domain.Refund{
				ID: "refund-1", OrganizationID: "org-1", State: domain.RefundStateFailed,
			}, domain.RefundStateRequested)
			if tc.want412 {
				var appErr *apperrors.Error
				require.ErrorAs(t, err, &appErr)
				assert.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
				assert.Equal(t, tc.revision, appErr.Meta["revision"])
			} else {
				require.NoError(t, err)
				assert.False(t, changed)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// ── 基础设施 ────────────────────────────────────────────────────

var (
	fixedNow6  = time.Date(2026, 9, 24, 10, 0, 0, 0, time.UTC)
	testOrgID6 = "00000000-0000-0000-0000-000000000001"
	testPayID  = "00000000-0000-0000-0000-000000000002"
	testUserID = "00000000-0000-0000-0000-000000000003"
)

func newMockDB(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	assert.NoError(t, err)
	return db, mock
}

// payCols: 32 列
func payCols() []string {
	return []string{
		"id", "organization_id", "name", "display_name", "provider", "type",
		"products", "product_name", "product_display_name", "detail",
		"currency", "price", "user_id", "person_name", "person_id_card",
		"person_email", "person_phone", "invoice_type", "invoice_title",
		"invoice_tax_id", "invoice_remark", "invoice_url", "order_id",
		"out_order_id", "pay_url", "success_url", "status", "message",
		"idempotency_key", "created_at", "updated_at", "revision",
	}
}

func newPayRow() []driver.Value {
	productsJSON, _ := json.Marshal([]string{"plan-pro", "addon-storage"})
	return []driver.Value{
		testPayID, testOrgID6, "my-pay", "My Payment", "stripe", "subscription",
		string(productsJSON), "Pro Plan", "Pro Plan Display", "Monthly subscription",
		"USD", 29.99, testUserID, "张三", "ID123456",
		"zhangsan@example.com", "+8613800138000", "personal", "张三",
		"TAX001", "no remark", "", "order-abc",
		"out-xyz", "https://pay.example.com", "https://success.example.com",
		"created", "", "idem-key-001", fixedNow6, fixedNow6, int64(1),
	}
}

// payExtendedCols matches the single-row projection used by GetByID and the
// organization-scoped read; list queries continue to use payCols/newPayRow.
func payExtendedCols() []string {
	return append(append([]string{}, payCols()[:29]...),
		"channel_order_no", "attempt_count", "refunded_amount", "refunding_amount",
		"last_error_code", "last_error_message", "created_at", "updated_at", "revision")
}

func withExtendedPayColumns(base []driver.Value) []driver.Value {
	row := append([]driver.Value{}, base[:29]...)
	return append(row, "ch-order-1", int64(2), 0.0, 0.0, "", "", base[29], base[30], base[31])
}

// newPayRowNoIdem 没有 idempotency_key 的行
func newPayRowNoIdem() []driver.Value {
	productsJSON, _ := json.Marshal([]string{"plan-pro"})
	return []driver.Value{
		testPayID, testOrgID6, "my-pay", "My Payment", "stripe", "subscription",
		string(productsJSON), "Pro Plan", "Pro Plan Display", "",
		"USD", 29.99, testUserID, "张三", "",
		"", "", "", "",
		"", "", "", "order-abc",
		"", "", "", "created", "",
		sql.NullString{Valid: false}, fixedNow6, fixedNow6, int64(1),
	}
}

// ── GetByID ───────────────────────────────────────────────────────

func TestRepository_GetByID_Found(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(queryGetPaymentByID)).
		WithArgs(testPayID).
		WillReturnRows(sqlmock.NewRows(payExtendedCols()).AddRow(withExtendedPayColumns(newPayRow())...))

	r := NewRepository(db)
	p, err := r.GetByID(context.Background(), testPayID)
	assert.NoError(t, err)
	assert.NotNil(t, p)
	assert.Equal(t, testPayID, p.ID)
	assert.Equal(t, "stripe", p.Provider)
	assert.Equal(t, []string{"plan-pro", "addon-storage"}, p.Products)
	assert.Equal(t, "idem-key-001", p.IdempotencyKey)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestRepository_GetByID_FoundNoIdem(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(queryGetPaymentByID)).
		WithArgs(testPayID).
		WillReturnRows(sqlmock.NewRows(payExtendedCols()).AddRow(withExtendedPayColumns(newPayRowNoIdem())...))

	r := NewRepository(db)
	p, err := r.GetByID(context.Background(), testPayID)
	assert.NoError(t, err)
	assert.NotNil(t, p)
	assert.Empty(t, p.IdempotencyKey)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestRepository_GetByID_NotFound(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(queryGetPaymentByID)).
		WithArgs("bad").
		WillReturnRows(sqlmock.NewRows(payExtendedCols()))

	r := NewRepository(db)
	p, err := r.GetByID(context.Background(), "bad")
	assert.Error(t, err)
	assert.Nil(t, p)
}

// ── List ──────────────────────────────────────────────────────────

// countArgs: org_id×2 + keyword×3 + user_id×2 + state×2 = 9
// listArgs: 9 + limit + offset = 11
func TestRepository_List_AllFilters(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	state := "created"
	countArgs := []driver.Value{testOrgID6, testOrgID6, "kw", "kw", "kw", testUserID, testUserID, state, state}
	mock.ExpectQuery(regexp.QuoteMeta(queryCountPayments)).WithArgs(countArgs...).
		WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(int64(1)))

	listArgs := append(append([]driver.Value{}, countArgs...), 20, 0)
	mock.ExpectQuery(regexp.QuoteMeta(queryListPayments)).WithArgs(listArgs...).
		WillReturnRows(sqlmock.NewRows(payCols()).AddRow(newPayRow()...))

	r := NewRepository(db)
	items, total, err := r.List(context.Background(), domain.ListQuery{
		OrganizationID: testOrgID6,
		Keyword:        "kw",
		User:           testUserID,
		State:          &state,
		Page:           1,
		PageSize:       20,
	})
	assert.NoError(t, err)
	assert.Len(t, items, 1)
	assert.Equal(t, int64(1), total)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestRepository_List_EmptyFilters(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	countArgs := []driver.Value{"", "", "", "", "", "", "", nil, nil}
	mock.ExpectQuery(regexp.QuoteMeta(queryCountPayments)).WithArgs(countArgs...).
		WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(int64(0)))

	listArgs := append(append([]driver.Value{}, countArgs...), 20, 0)
	mock.ExpectQuery(regexp.QuoteMeta(queryListPayments)).WithArgs(listArgs...).
		WillReturnRows(sqlmock.NewRows(payCols()))

	r := NewRepository(db)
	items, total, err := r.List(context.Background(), domain.ListQuery{Page: 1, PageSize: 20})
	assert.NoError(t, err)
	assert.Len(t, items, 0)
	assert.Equal(t, int64(0), total)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestRepository_List_NullableOptionalColumns(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	countArgs := []driver.Value{"", "", "", "", "", "", "", nil, nil}
	mock.ExpectQuery(regexp.QuoteMeta(queryCountPayments)).WithArgs(countArgs...).
		WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(int64(1)))
	listArgs := append(append([]driver.Value{}, countArgs...), 20, 0)
	row := newPayRow()
	for i := 4; i <= 28; i++ {
		if i != 11 && i != 26 { // price and status are NOT NULL
			row[i] = nil
		}
	}
	mock.ExpectQuery(regexp.QuoteMeta(queryListPayments)).WithArgs(listArgs...).
		WillReturnRows(sqlmock.NewRows(payCols()).AddRow(row...))

	r := NewRepository(db)
	items, _, err := r.List(context.Background(), domain.ListQuery{Page: 1, PageSize: 20})
	assert.NoError(t, err)
	if assert.Len(t, items, 1) {
		assert.Empty(t, items[0].Provider)
		assert.Equal(t, "created", items[0].State)
		assert.Empty(t, items[0].Products)
	}
	assert.NoError(t, mock.ExpectationsWereMet())
}

// ── Create ────────────────────────────────────────────────────────

func TestRepository_Create(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	productsJSON, _ := json.Marshal([]string{"plan-pro"})

	mock.ExpectExec(regexp.QuoteMeta(queryInsertPayment)).
		WithArgs(
			testPayID, testOrgID6, "my-pay", "My Payment", "stripe", "subscription",
			string(productsJSON), "Pro Plan", "Pro Plan Display", "Monthly subscription",
			"USD", "29.9900", testUserID, "张三", "ID123456",
			"zhangsan@example.com", "+8613800138000", "personal", "张三",
			"TAX001", "no remark", "", "order-abc",
			"out-xyz", "https://pay.example.com", "https://success.example.com",
			"created", "", sql.NullString{String: "idem-key-001", Valid: true},
			fixedNow6, fixedNow6, int64(1),
		).
		WillReturnResult(sqlmock.NewResult(1, 1))

	r := NewRepository(db)
	err := r.Create(context.Background(), &domain.Payment{
		ID:                 testPayID,
		OrganizationID:     testOrgID6,
		Name:               "my-pay",
		DisplayName:        "My Payment",
		Provider:           "stripe",
		Type:               "subscription",
		Products:           []string{"plan-pro"},
		ProductName:        "Pro Plan",
		ProductDisplayName: "Pro Plan Display",
		Detail:             "Monthly subscription",
		Currency:           "USD",
		Price:              29.99,
		User:               testUserID,
		PersonName:         "张三",
		PersonIdCard:       "ID123456",
		PersonEmail:        "zhangsan@example.com",
		PersonPhone:        "+8613800138000",
		InvoiceType:        "personal",
		InvoiceTitle:       "张三",
		InvoiceTaxId:       "TAX001",
		InvoiceRemark:      "no remark",
		Order:              "order-abc",
		OutOrderId:         "out-xyz",
		PayUrl:             "https://pay.example.com",
		SuccessUrl:         "https://success.example.com",
		State:              "created",
		IdempotencyKey:     "idem-key-001",
		CreatedAt:          fixedNow6,
		UpdatedAt:          fixedNow6,
		Revision:           int64(1),
	})
	assert.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestRepository_Create_NoIdem(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	productsJSON, _ := json.Marshal([]string{"plan-pro"})

	mock.ExpectExec(regexp.QuoteMeta(queryInsertPayment)).
		WithArgs(
			testPayID, testOrgID6, "my-pay", "My Payment", "stripe", "subscription",
			string(productsJSON), "Pro Plan", "", "",
			"USD", "29.9900", testUserID, "张三", "",
			"", "", "", "",
			"", "", "", "order-abc",
			"", "", "", "created", "",
			sql.NullString{Valid: false}, fixedNow6, fixedNow6, int64(1),
		).
		WillReturnResult(sqlmock.NewResult(1, 1))

	r := NewRepository(db)
	err := r.Create(context.Background(), &domain.Payment{
		ID:             testPayID,
		OrganizationID: testOrgID6,
		Name:           "my-pay",
		DisplayName:    "My Payment",
		Provider:       "stripe",
		Type:           "subscription",
		Products:       []string{"plan-pro"},
		ProductName:    "Pro Plan",
		Currency:       "USD",
		Price:          29.99,
		User:           testUserID,
		PersonName:     "张三",
		Order:          "order-abc",
		State:          "created",
		CreatedAt:      fixedNow6,
		UpdatedAt:      fixedNow6,
		Revision:       int64(1),
	})
	assert.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// ── Update ────────────────────────────────────────────────────────

func TestRepository_Update(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(queryUpdatePayment)).
		WithArgs(
			"Updated", "alipay", "one-time", "succeeded", "ok",
			"https://new-pay.example.com", "https://new-success.example.com",
			"new-out-xyz", "", sql.NullString{String: "new-idem", Valid: true},
			fixedNow6, int64(2), "", 0, "", "", testPayID, testOrgID6,
		).
		WillReturnResult(sqlmock.NewResult(1, 1))

	r := NewRepository(db)
	err := r.Update(context.Background(), &domain.Payment{
		ID:             testPayID,
		OrganizationID: testOrgID6,
		DisplayName:    "Updated",
		Provider:       "alipay",
		Type:           "one-time",
		State:          "succeeded",
		Message:        "ok",
		PayUrl:         "https://new-pay.example.com",
		SuccessUrl:     "https://new-success.example.com",
		OutOrderId:     "new-out-xyz",
		IdempotencyKey: "new-idem",
		UpdatedAt:      fixedNow6,
		Revision:       int64(2),
	})
	assert.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestRepository_UpdateExpectedRevisionStaleReturnsCurrentRevision(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(queryUpdatePaymentExpectedRevision)).
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), int64(2),
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			testPayID, testOrgID6, int64(1)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(regexp.QuoteMeta(querySelectPaymentRevision)).
		WithArgs(testPayID, testOrgID6).
		WillReturnRows(sqlmock.NewRows([]string{"revision"}).AddRow(int64(6)))

	r := NewRepository(db)
	err := r.UpdateExpectedRevision(context.Background(), &domain.Payment{
		ID: testPayID, OrganizationID: testOrgID6, Revision: 2,
	})
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
	assert.EqualValues(t, 6, appErr.Meta["revision"])
	assert.NoError(t, mock.ExpectationsWereMet())
}

// ── Delete ────────────────────────────────────────────────────────

func TestRepository_Delete(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(queryDeletePayment)).
		WithArgs(testPayID, testOrgID6).
		WillReturnResult(sqlmock.NewResult(1, 1))

	r := NewRepository(db)
	err := r.Delete(context.Background(), testPayID, testOrgID6)
	assert.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestRepository_Delete_ForeignOrganizationNotFound(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(queryDeletePayment)).
		WithArgs(testPayID, "foreign-org").
		WillReturnResult(sqlmock.NewResult(0, 0))

	r := NewRepository(db)
	err := r.Delete(context.Background(), testPayID, "foreign-org")
	var appErr *apperrors.Error
	assert.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodeNotFound, appErr.Code)
}

func TestRepository_GetByIDForOrganization(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(queryGetPaymentByIDForOrganization)).
		WithArgs(testPayID, testOrgID6).
		WillReturnRows(sqlmock.NewRows(payExtendedCols()).AddRow(withExtendedPayColumns(newPayRow())...))

	r := NewRepository(db)
	p, err := r.GetByIDForOrganization(context.Background(), testPayID, testOrgID6)
	assert.NoError(t, err)
	assert.NotNil(t, p)
	assert.Equal(t, testPayID, p.ID)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestRepository_GetByIDForOrganization_ForeignTenantNotFound(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(queryGetPaymentByIDForOrganization)).
		WithArgs(testPayID, "foreign-org").
		WillReturnRows(sqlmock.NewRows(payExtendedCols()))

	r := NewRepository(db)
	p, err := r.GetByIDForOrganization(context.Background(), testPayID, "foreign-org")
	assert.Error(t, err)
	assert.Nil(t, p)
}

func TestRepository_ByIDQueriesCarryTenantPredicate(t *testing.T) {
	assert.Contains(t, queryGetPaymentByIDForOrganization, "WHERE id = ? AND organization_id = ?")
	assert.Contains(t, queryUpdatePayment, "WHERE id=? AND organization_id=?")
	assert.Contains(t, queryDeletePayment, "WHERE id = ? AND organization_id = ?")
}

// ── Channel Configs ─────────────────────────────────────────────

func TestChannelConfigsRepository_CreateIncludesProviderID(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(queryChannelConfigInsert)).
		WithArgs(
			testPayID, testOrgID6, testPayID, "alipay", "production",
			"sealed", "fingerprint", nil, 1, "draft",
			nil, nil, nil, fixedNow6, fixedNow6, nil, int64(1),
		).
		WillReturnResult(sqlmock.NewResult(1, 1))

	r := NewChannelConfigsRepository(db)
	err := r.Create(context.Background(), &domain.PayChannelConfig{
		ID: testPayID, OrganizationID: testOrgID6, ProviderID: testPayID,
		Channel: "alipay", Environment: "production", ConfigSealed: "sealed",
		ConfigFingerprint: "fingerprint", VersionNo: 1, Status: "draft",
		CreatedAt: fixedNow6, UpdatedAt: fixedNow6, Revision: 1,
	})
	assert.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestChannelConfigsRepository_GetByIDReadsProviderID(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	columns := []string{
		"id", "organization_id", "provider_id", "channel", "environment",
		"config_sealed", "config_fingerprint", "config_set", "version_no", "status",
		"test_passed_at", "activated_at", "disabled_at", "created_at", "updated_at", "deleted_at", "revision",
	}
	mock.ExpectQuery(regexp.QuoteMeta(queryChannelConfigGetByID)).
		WithArgs(testPayID).
		WillReturnRows(sqlmock.NewRows(columns).AddRow(
			testPayID, testOrgID6, testPayID, "alipay", "production",
			"sealed", "fingerprint", nil, 1, "draft",
			nil, nil, nil, fixedNow6, fixedNow6, nil, int64(1),
		))

	r := NewChannelConfigsRepository(db)
	config, err := r.GetByID(context.Background(), testPayID)
	assert.NoError(t, err)
	assert.Equal(t, testPayID, config.ProviderID)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// 编译期接口断言
var _ domain.Repository = Repository{}
