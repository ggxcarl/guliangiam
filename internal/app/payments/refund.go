package payments

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/payments"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/uuid"
)

// ChargeOrchestrator 编排创建支付流程：
// 1. 校验 payment 可用（state = created/processing）
// 2. 从 registry 取 channel adapter
// 3. 调 Charge → 写 pay_attempts + 更新 payment.channel_order_no
// 4. 返回 PayURL / ChannelOrderNo 给调用方
// ChannelConfigResolver resolves the active channel configuration that a
// charge is allowed to use. Implementations live in the infra layer; the app
// layer only depends on this narrow port so the activation rule stays testable
// (AC-PAY-006: charge with a draft config must answer payment_channel_not_activated).
type ChannelConfigResolver interface {
	ResolveActive(ctx context.Context, organizationID, channel string) (*domain.PayChannelConfig, error)
}

// ChargeAuditEvent 是 charge 路径交给事务适配器的审计载荷；审计与 payment
// 状态更新必须同事务提交（design/commerce/payment.md §…「审计: records 同事务写」）。
type ChargeAuditEvent struct {
	OrganizationID string
	ActorID        string
	Action         string
	ResourceType   string
	ResourceID     string
	AggregateType  string
	EventType      string
	Payload        map[string]any
}

// ChargeTx 是一次事务内的支付仓储 + 审计能力。
type ChargeTx interface {
	PaymentRepo() domain.Repository
	EmbedAudit(ctx context.Context, event ChargeAuditEvent) error
}

// ChargeRunner 负责开启事务并把 Tx 交给编排；网络调用必须在事务之外完成。
type ChargeRunner interface {
	WithinTransaction(ctx context.Context, fn func(ctx context.Context, tx ChargeTx) error) error
}

type ChargeOrchestrator struct {
	Clock    clock.Clock
	UUID     uuid.Generator
	Payments domain.Repository
	Registry *GatewayRegistry
	Configs  ChannelConfigResolver
	Runner   ChargeRunner
}

func NewChargeOrchestrator(ck clock.Clock, u uuid.Generator, paymentsRepo domain.Repository, reg *GatewayRegistry, configs ChannelConfigResolver, runner ChargeRunner) *ChargeOrchestrator {
	return &ChargeOrchestrator{Clock: ck, UUID: u, Payments: paymentsRepo, Registry: reg, Configs: configs, Runner: runner}
}

// Execute 发起支付。返回新的 payment 引用（已更新 ChannelOrderNo/State）。
func (c *ChargeOrchestrator) Execute(ctx context.Context, paymentID, organizationID string) (*domain.Payment, error) {
	payment, err := c.Payments.GetByID(ctx, paymentID)
	if err != nil {
		return nil, err
	}
	if payment.OrganizationID != organizationID {
		return nil, apperrors.NewForbidden("payment not belongs to this organization")
	}
	// 状态门禁：只有 created 可以发起 charge
	if err := validateChargeState(payment); err != nil {
		return nil, err
	}
	// AC-PAY-006：渠道未激活（draft/testing/disabled 或缺少配置）一律拒绝 Charge。
	if c.Configs == nil {
		return nil, apperrors.New(apperrors.CodePaymentChannelNotActivated, "channel config resolver is not wired")
	}
	cfg, cfgErr := c.Configs.ResolveActive(ctx, payment.OrganizationID, payment.Provider)
	if cfgErr != nil || cfg == nil || cfg.Status != domain.ChannelConfigStatusActive {
		status := ""
		if cfg != nil {
			status = cfg.Status
		}
		return nil, apperrors.NewWithMeta(
			apperrors.CodePaymentChannelNotActivated,
			"payment channel is not activated",
			map[string]any{"field": "channel", "value": payment.Provider, "status": status},
		)
	}

	gw, ok := c.Registry.Get(payment.Provider)
	if !ok {
		return nil, domain.ErrChannelUnavailable
	}

	// BE-C-10: claim the payment BEFORE any network charge. The CAS
	// created→processing is committed first, so of two concurrent Execute
	// calls exactly one reaches gw.Charge; the loser is rejected on the
	// state gate and never produces a second channel debit. `processing` is
	// the registry's in-flight state (§1.2) — there is no separate `charging`
	// state in the schema, and claiming it is what closes the double-charge
	// window that a post-charge recheck left open.
	claimed := payment
	if err := c.persistChargeOutcome(ctx, payment.ID, organizationID, func(current *domain.Payment) error {
		if err := validateChargeState(current); err != nil {
			return err
		}
		current.State = domain.StateProcessing
		current.AttemptCount++
		claimed = current
		return nil
	}, ChargeAuditEvent{
		Action:        "payment.updated",
		EventType:     "payment.updated",
		ResourceType:  "payment",
		AggregateType: "Payment",
		Payload:       map[string]any{"channel": payment.Provider, "phase": "charge_claimed"},
	}); err != nil {
		return nil, err
	}

	chargeReq := domain.ChargeRequest{
		PaymentID:      claimed.ID,
		OrganizationID: claimed.OrganizationID,
		OutTradeNo:     claimed.OutOrderId,
		Amount:         claimed.Price,
		Currency:       claimed.Currency,
		Subject:        claimed.Name,
		ReturnURL:      claimed.SuccessUrl,
	}
	res, chErr := gw.Charge(ctx, chargeReq)
	if chErr != nil {
		// A channel error does not always prove that no payment exists. Only an
		// explicit permanent rejection may terminate the local state. Timeouts,
		// 5xx, rate limits, auth/config failures and unclassified errors stay
		// recoverable in processing so QueryWorker and signed callbacks can
		// converge the payment instead of hitting a terminal state with no
		// outgoing transition.
		terminal := chErr.Category == domain.ErrorCategoryPermanent
		outcome := "unknown"
		if terminal {
			outcome = "rejected"
		}
		if err := c.persistChargeOutcome(ctx, payment.ID, organizationID, func(current *domain.Payment) error {
			if current.State != domain.StateProcessing {
				return apperrors.NewWithMeta(
					apperrors.CodePaymentInvalidTransition,
					"payment "+current.ID+" is in state "+current.State+", charge error cannot overwrite it",
					map[string]any{"field": "state", "value": current.State, "expected": domain.StateProcessing},
				)
			}
			if terminal {
				current.State = domain.StateFailed
			}
			current.LastErrorCode = chErr.Code
			current.LastErrorMessage = chErr.Message
			return nil
		}, ChargeAuditEvent{
			Action:        "payment.updated",
			EventType:     "payment.charge.failed",
			ResourceType:  "payment",
			AggregateType: "Payment",
			Payload: map[string]any{
				"channel": payment.Provider, "errorCode": chErr.Code,
				"errorMessage": chErr.Message, "category": chErr.Category.String(),
				"outcome": outcome, "recoverable": !terminal,
			},
		}); err != nil {
			slog.WarnContext(ctx, "charge: persist channel error outcome",
				"payment_id", payment.ID, "terminal", terminal, "error", err)
		}
		return nil, apperrors.NewUnavailablef("channel charge failed: %s", chErr.Message)
	}

	// 推进状态：状态更新 + 审计同事务。The claim already moved the row to
	// processing; this write only attaches the channel's trade references, and
	// re-asserts the claimed state so a concurrent cancel/failure is never
	// overwritten by a late charge result.
	updated := claimed
	err = c.persistChargeOutcome(ctx, payment.ID, organizationID, func(current *domain.Payment) error {
		if current.State != domain.StateProcessing {
			return apperrors.NewWithMeta(
				apperrors.CodePaymentInvalidTransition,
				"payment "+current.ID+" is in state "+current.State+", charge result cannot attach",
				map[string]any{"field": "state", "value": current.State, "expected": domain.StateProcessing},
			)
		}
		current.ChannelOrderNo = res.ChannelOrderNo
		current.PayUrl = res.PayURL
		updated = current
		return nil
	}, ChargeAuditEvent{
		Action:        "payment.captured",
		EventType:     "payment.captured",
		ResourceType:  "payment",
		AggregateType: "Payment",
		Payload:       map[string]any{"channel": payment.Provider, "channelOrderNo": res.ChannelOrderNo, "attemptCount": claimed.AttemptCount},
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// persistChargeOutcome 在事务内重读 payment、应用状态变更、提交更新并写审计。
func (c *ChargeOrchestrator) persistChargeOutcome(ctx context.Context, paymentID, organizationID string, mutate func(*domain.Payment) error, auditChargeEvent ChargeAuditEvent) error {
	if c.Runner == nil {
		return apperrors.NewUnimplemented("payment charge transaction runner is not wired")
	}
	return c.Runner.WithinTransaction(ctx, func(ctx context.Context, tx ChargeTx) error {
		repo := tx.PaymentRepo()
		if repo == nil {
			return apperrors.NewUnimplemented("payment repository is not bound to the transaction")
		}
		current, err := repo.GetByID(ctx, paymentID)
		if err != nil {
			return err
		}
		if current.OrganizationID != organizationID {
			return apperrors.NewForbidden("payment not belongs to this organization")
		}
		if err := mutate(current); err != nil {
			return err
		}
		current.UpdatedAt = c.Clock.Now()
		current.Revision++
		// The revision predicate is the actual mutual-exclusion boundary for
		// the pre-charge claim: a concurrent Charge/callback that committed
		// after this read makes the UPDATE affect zero rows and returns 412
		// instead of both callers reaching the channel.
		if err := repo.UpdateExpectedRevision(ctx, current); err != nil {
			// Preserve typed NotFound/412 (including the current revision) so
			// the HTTP layer can surface the lost claim instead of a generic
			// 500.
			if appErr := apperrors.FromError(err); appErr.Code != apperrors.CodeInternal || appErr.Cause != nil {
				return err
			}
			return apperrors.WrapInternalf(err, "update payment after charge")
		}
		auditChargeEvent.OrganizationID = current.OrganizationID
		auditChargeEvent.ResourceID = current.ID
		return tx.EmbedAudit(ctx, auditChargeEvent)
	})
}

// RefundExecutor 是 transport 层发起退款的 app 端口：实现方（bootstrap）负责
// 事务边界与 tx 绑定的仓储/锁注入，编排逻辑复用 RefundOrchestrator。
type RefundExecutor interface {
	ExecuteRefund(ctx context.Context, paymentID, organizationID string, amount float64, reason string) (*domain.Refund, error)
}

// RefundDetail 是退款读侧 DTO（transport 不直接暴露 domain 聚合）。
type RefundDetail struct {
	ID              string     `json:"id"`
	PaymentID       string     `json:"paymentId"`
	OutRefundNo     string     `json:"outRefundNo"`
	Channel         string     `json:"channel"`
	Amount          float64    `json:"amount"`
	Currency        string     `json:"currency"`
	State           string     `json:"state"`
	Reason          string     `json:"reason,omitempty"`
	ChannelRefundNo string     `json:"channelRefundNo,omitempty"`
	ErrorCode       *string    `json:"errorCode,omitempty"`
	ErrorMessage    *string    `json:"errorMessage,omitempty"`
	RequestedAt     time.Time  `json:"requestedAt"`
	CompletedAt     *time.Time `json:"completedAt,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

func NewRefundDetail(r *domain.Refund) *RefundDetail {
	return &RefundDetail{
		ID:              r.ID,
		PaymentID:       r.PaymentID,
		OutRefundNo:     r.OutRefundNo,
		Channel:         r.Channel,
		Amount:          r.Amount,
		Currency:        r.Currency,
		State:           r.State,
		Reason:          r.Reason,
		ChannelRefundNo: r.ChannelRefundNo,
		ErrorCode:       r.ErrorCode,
		ErrorMessage:    r.ErrorMessage,
		RequestedAt:     r.RequestedAt,
		CompletedAt:     r.CompletedAt,
		CreatedAt:       r.CreatedAt,
		UpdatedAt:       r.UpdatedAt,
	}
}

// ─── RefundOrchestrator ────────────────────────────────────────────────

// RefundOrchestrator 编排退款：
// 1. SELECT FOR UPDATE 锁住 payment
// 2. 计算 AvailableForRefund 确认额度
// 3. 写 pay_refunds 初始状态 (requested)
// 4. 调 Channel.Refund
// 5. 根据渠道结果推进 refund state
//
// UoW 边界由调用方控制 — 本 orchestrator 假设整个流程在一个事务里。
type RefundOrchestrator struct {
	Clock    clock.Clock
	UUID     uuid.Generator
	Payments domain.Repository
	Refunds  domain.RefundsRepo
	Registry *GatewayRegistry
	// LockPayment 是 SELECT FOR UPDATE 的注入点 — postgres/mysql 实现不同。
	LockPayment func(ctx context.Context, paymentID string) (*domain.LockedPayment, error)
	// IdempotencyKey is the caller's validated HTTP idempotency key. It fixes
	// out_refund_no before the channel call so a failed HTTP response can be
	// retried without creating a second provider refund intent.
	IdempotencyKey string
	// Transactions, when set, moves prepare and finalize into separate short
	// UoW transactions. The provider call always happens between them.
	Transactions RefundTransactionRunner
}

// PreparedRefund is the committed local intent returned by the short prepare
// transaction. The payment row lock is already released when ExecuteChannel runs.
type PreparedRefund struct {
	Refund *domain.Refund
	Locked *domain.LockedPayment
	Reused bool
}

// RefundTransactionRunner opens independent short transactions for the prepare
// and finalize phases. Implementations must not hold a transaction across the
// provider call.
type RefundTransactionRunner interface {
	PrepareRefund(ctx context.Context, paymentID, organizationID string, amount float64, reason, idempotencyKey string) (*PreparedRefund, error)
	// ClaimRefund atomically moves requested→processing. Only the winner may
	// call the provider refund API; processing retries may only query.
	ClaimRefund(ctx context.Context, organizationID string, refund *domain.Refund) (bool, *domain.Refund, error)
	FinalizeRefund(ctx context.Context, organizationID string, refund *domain.Refund, fromState string) (*FinalizeRefundOutcome, error)
	MarkRefundFailed(ctx context.Context, organizationID string, refund *domain.Refund, fromState, code, message string) error
}

// FinalizeRefundOutcome reports whether the expected-state CAS applied the
// provider result. Applied=false carries the concurrent current refund.
type FinalizeRefundOutcome struct {
	Refund  *domain.Refund
	Applied bool
}

// Execute 执行一次退款请求。
//
// amount > 0, reason 可选。
func (r *RefundOrchestrator) Execute(ctx context.Context, paymentID, organizationID string, amount float64, reason string) (*domain.Refund, error) {
	if err := validateRefundAmount(amount); err != nil {
		return nil, err
	}
	if strings.TrimSpace(r.IdempotencyKey) == "" {
		return nil, apperrors.NewPreconditionRequired("refund requires a validated idempotency key")
	}
	if r.Transactions != nil {
		return r.executeWithTransactions(ctx, paymentID, organizationID, amount, reason)
	}
	prepared, err := r.PrepareLocal(ctx, paymentID, organizationID, amount, reason, r.IdempotencyKey)
	if err != nil {
		return nil, err
	}
	if prepared.Reused && refundTerminal(prepared.Refund.State) {
		return prepared.Refund, nil
	}
	prepared.Refund.State = domain.RefundStateProcessing
	claimed, err := r.Refunds.TransitionStateFrom(ctx, prepared.Refund, domain.RefundStateRequested)
	if err != nil {
		var appErr *apperrors.Error
		if !errors.As(err, &appErr) {
			return nil, apperrors.WrapInternalf(err, "claim refund before channel call")
		}
		return nil, err
	}
	if !claimed {
		current, getErr := r.Refunds.GetByIDForOrganization(ctx, prepared.Refund.ID, prepared.Refund.OrganizationID)
		if getErr != nil {
			return nil, getErr
		}
		if refundTerminal(current.State) {
			return current, nil
		}
		prepared.Refund = current
		return r.queryExistingRefund(ctx, prepared, r.finalizeLocal)
	}
	return r.executeChannel(ctx, prepared, r.finalizeLocal, func(ctx context.Context, refund *domain.Refund, fromState, code, message string) {
		markRefundFailedFrom(ctx, r.Refunds, refund, fromState, code, message)
	})
}

// PrepareLocal validates and persists a refund intent using the repositories
// attached to the current context. Production calls it inside a short UoW;
// direct legacy tests supply an in-memory repository without a UoW.
func (r *RefundOrchestrator) PrepareLocal(ctx context.Context, paymentID, organizationID string, amount float64, reason, idempotencyKey string) (*PreparedRefund, error) {
	if strings.TrimSpace(idempotencyKey) == "" {
		return nil, apperrors.NewPreconditionRequired("refund requires a validated idempotency key")
	}
	locked, err := r.LockPayment(ctx, paymentID)
	if err != nil {
		return nil, err
	}
	payment, err := r.Payments.GetByID(ctx, paymentID)
	if err != nil {
		return nil, err
	}
	if payment.OrganizationID != organizationID {
		return nil, apperrors.NewForbidden("payment not belongs to this organization")
	}
	if err := validateRefundState(paymentID, locked.Status); err != nil {
		return nil, err
	}
	if idempotencyKey != "" {
		existing, lookupErr := r.Refunds.GetByOutRefundNoForOrganization(ctx, organizationID, locked.Provider, idempotencyKey)
		if lookupErr == nil && existing != nil {
			if existing.OrganizationID != organizationID || existing.PaymentID != paymentID ||
				!amountsEqual(existing.Amount, amount) || existing.Currency != locked.Currency || existing.Reason != reason {
				return nil, apperrors.NewConflict("idempotency key reused with a different refund request")
			}
			return &PreparedRefund{Refund: existing, Locked: locked, Reused: true}, nil
		}
		if lookupErr != nil && apperrors.FromError(lookupErr).Code != apperrors.CodeNotFound {
			return nil, lookupErr
		}
	}
	available, err := domain.SubtractAmounts(locked.Price, locked.RefundedAmount)
	if err != nil {
		return nil, err
	}
	available, err = domain.SubtractAmounts(available, locked.RefundingAmount)
	if err != nil {
		return nil, err
	}
	if err := validateRefundAvailable(amount, available); err != nil {
		return nil, err
	}
	if r.Registry == nil {
		return nil, domain.ErrChannelUnavailable
	}
	gw, ok := r.Registry.Get(locked.Provider)
	if !ok || !gw.Metadata().SupportsRefund {
		return nil, domain.ErrChannelUnavailable
	}
	now := r.Clock.Now()
	refundID, err := r.UUID.NewString()
	if err != nil {
		return nil, apperrors.WrapInternalf(err, "generate refund id")
	}
	outRefundNo := idempotencyKey
	refund := &domain.Refund{
		ID: refundID, OrganizationID: organizationID, PaymentID: paymentID,
		OutRefundNo: outRefundNo, Channel: locked.Provider, Amount: amount,
		Currency: locked.Currency, State: domain.RefundStateRequested, Reason: reason,
		RequestedAt: now, CreatedAt: now, UpdatedAt: now, Revision: 1,
	}
	if err := r.Refunds.Create(ctx, refund); err != nil {
		return nil, apperrors.WrapInternalf(err, "persist refund")
	}
	return &PreparedRefund{Refund: refund, Locked: locked}, nil
}

func (r *RefundOrchestrator) executeWithTransactions(ctx context.Context, paymentID, organizationID string, amount float64, reason string) (*domain.Refund, error) {
	prepared, err := r.Transactions.PrepareRefund(ctx, paymentID, organizationID, amount, reason, r.IdempotencyKey)
	if err != nil {
		return nil, err
	}
	if refundTerminal(prepared.Refund.State) {
		return prepared.Refund, nil
	}
	if prepared.Refund.State == domain.RefundStateProcessing {
		return r.queryExistingRefund(ctx, prepared, r.Transactions.FinalizeRefund)
	}
	claimed, current, err := r.Transactions.ClaimRefund(ctx, organizationID, prepared.Refund)
	if err != nil {
		return nil, err
	}
	if !claimed {
		if current == nil {
			return nil, apperrors.NewUnavailable("refund claim was lost; reload refund state before retrying")
		}
		if refundTerminal(current.State) {
			return current, nil
		}
		prepared.Refund = current
		return r.queryExistingRefund(ctx, prepared, r.Transactions.FinalizeRefund)
	}
	// Claim committed requested→processing; finalize the provider result from
	// the claimed processing state.
	prepared.Refund.State = domain.RefundStateProcessing
	return r.executeChannel(ctx, prepared, r.Transactions.FinalizeRefund, func(ctx context.Context, refund *domain.Refund, fromState, code, message string) {
		if err := r.Transactions.MarkRefundFailed(ctx, organizationID, refund, fromState, code, message); err != nil {
			slog.WarnContext(ctx, "refund: persist failed state in new transaction", "refund_id", refund.ID, "error", err)
		}
	})
}

func refundTerminal(state string) bool {
	return state == domain.RefundStateSucceeded || state == domain.RefundStateFailed || state == domain.RefundStateCancelled
}

func (r *RefundOrchestrator) queryExistingRefund(ctx context.Context, prepared *PreparedRefund, finalize refundFinalizeFunc) (*domain.Refund, error) {
	outcome, pending, err := r.queryExistingRefundOutcome(ctx, prepared, finalize)
	if err != nil {
		// Preserve the old manual retry contract: only an unresolved/invalid
		// provider query carries the current refund. Finalize/commit errors
		// previously returned nil and must not acquire a new return value.
		if pending && prepared != nil {
			return prepared.Refund, err
		}
		return nil, err
	}
	if outcome == nil || outcome.Refund == nil {
		return nil, apperrors.NewInternal("refund query finalize returned no current refund")
	}
	// Preserve the manual query/retry contract: a concurrent finalizer's
	// current state is returned successfully. Only the initial channel-call
	// path turns a lost late-result CAS into 412.
	return outcome.Refund, nil
}

// queryExistingRefundOutcome is shared by manual retries and the background
// recovery scanner. Applied=false is not an error here: the caller decides
// whether a lost CAS should become HTTP 412 or an idempotent skip.
func (r *RefundOrchestrator) queryExistingRefundOutcome(ctx context.Context, prepared *PreparedRefund, finalize refundFinalizeFunc) (*FinalizeRefundOutcome, bool, error) {
	if prepared == nil || prepared.Refund == nil || prepared.Locked == nil {
		return nil, true, apperrors.NewInternal("refund query requires the refund and payment projection")
	}
	refund, locked := prepared.Refund, prepared.Locked
	if r.Registry == nil {
		return nil, true, domain.ErrChannelUnavailable
	}
	gw, ok := r.Registry.Get(locked.Provider)
	if !ok {
		return nil, true, domain.ErrChannelUnavailable
	}
	result, chErr := gw.QueryRefund(ctx, domain.QueryRefundRequest{
		PaymentID: refund.PaymentID, OutTradeNo: locked.OutTradeNo, ChannelOrderNo: locked.ChannelOrderNo,
		OutRefundNo: refund.OutRefundNo, ChannelRefundNo: refund.ChannelRefundNo, Amount: refund.Amount,
	})
	if chErr != nil || result == nil {
		return nil, true, apperrors.NewUnavailable("refund is processing; query provider result before retrying")
	}
	if result.Amount == nil {
		return nil, true, apperrors.NewUnavailable("provider refund query did not report the refund amount")
	}
	if !amountsEqual(refund.Amount, *result.Amount) {
		return nil, true, apperrors.NewUnavailable("provider refund query amount does not match local refund")
	}
	if result.ChannelRefundNo != "" {
		refund.ChannelRefundNo = result.ChannelRefundNo
	}
	now := r.Clock.Now()
	switch result.State {
	case domain.AttemptStateSucceeded:
		refund.State = domain.RefundStateSucceeded
		refund.CompletedAt = &now
		refund.ErrorCode = nil
		refund.ErrorMessage = nil
	case domain.AttemptStateFailed, domain.AttemptStateRejected:
		refund.State = domain.RefundStateFailed
		refund.CompletedAt = &now
		setRefundError(refund, result.ErrorCode, "provider query reported failed refund")
	default:
		return nil, true, apperrors.NewUnavailable("refund is still processing at provider")
	}
	refund.UpdatedAt = now
	outcome, err := finalize(ctx, refund.OrganizationID, refund, domain.RefundStateProcessing)
	if err != nil {
		return nil, false, err
	}
	if outcome == nil || outcome.Refund == nil {
		return nil, false, apperrors.NewInternal("refund query finalize returned no current refund")
	}
	return outcome, false, nil
}

type refundFinalizeFunc func(ctx context.Context, organizationID string, refund *domain.Refund, fromState string) (*FinalizeRefundOutcome, error)
type refundFailureFunc func(context.Context, *domain.Refund, string, string, string)

func (r *RefundOrchestrator) executeChannel(ctx context.Context, prepared *PreparedRefund, finalize refundFinalizeFunc, markFailed refundFailureFunc) (*domain.Refund, error) {
	refund, locked := prepared.Refund, prepared.Locked
	fromState := refund.State
	gw, ok := r.Registry.Get(locked.Provider)
	if !ok || !gw.Metadata().SupportsRefund {
		return nil, domain.ErrChannelUnavailable
	}
	result, chErr := gw.Refund(ctx, domain.RefundRequest{
		PaymentID: refund.PaymentID, OutTradeNo: locked.OutTradeNo,
		OutRefundNo: refund.OutRefundNo, ChannelOrderNo: locked.ChannelOrderNo,
		Amount: refund.Amount, Reason: refund.Reason,
	})
	if chErr != nil {
		if chErr.Category == domain.ErrorCategoryPermanent || chErr.Category == domain.ErrorCategoryAuth ||
			chErr.Category == domain.ErrorCategoryConfig || chErr.Category == domain.ErrorCategoryChannelOrderNotFound {
			refund.State = domain.RefundStateFailed
			setRefundError(refund, chErr.Code, chErr.Message)
			markFailed(ctx, refund, fromState, chErr.Code, chErr.Message)
		} else {
			refund.State = domain.RefundStateProcessing
			setRefundError(refund, chErr.Code, chErr.Message)
			if _, err := finalize(ctx, refund.OrganizationID, refund, fromState); err != nil {
				return nil, err
			}
		}
		return nil, apperrors.NewUnavailablef("channel refund failed: %s", chErr.Message)
	}
	if result == nil {
		refund.State = domain.RefundStateProcessing
		setRefundError(refund, "EMPTY_CHANNEL_RESULT", "channel returned no refund result")
		if _, err := finalize(ctx, refund.OrganizationID, refund, fromState); err != nil {
			return nil, err
		}
		return nil, apperrors.NewInternal("channel refund returned no result")
	}
	refund.ChannelRefundNo = result.ChannelRefundNo
	switch result.State {
	case domain.AttemptStateSucceeded:
		refund.State = domain.RefundStateSucceeded
		completed := r.Clock.Now()
		refund.CompletedAt = &completed
	case domain.AttemptStateFailed, domain.AttemptStateRejected:
		refund.State = domain.RefundStateFailed
		completed := r.Clock.Now()
		refund.CompletedAt = &completed
		setRefundError(refund, result.ErrorCode, result.ErrorMessage)
	case domain.AttemptStatePending, domain.AttemptStateUnknown:
		refund.State = domain.RefundStateProcessing
	}
	refund.UpdatedAt = r.Clock.Now()
	outcome, err := finalize(ctx, refund.OrganizationID, refund, fromState)
	if err != nil {
		return nil, err
	}
	if !outcome.Applied {
		current := outcome.Refund
		meta := map[string]any{}
		if current != nil {
			meta["revision"] = current.Revision
			meta["state"] = current.State
		}
		return current, apperrors.NewWithMeta(
			apperrors.CodePreconditionFailed,
			"refund was already finalized; provider result was not applied", meta,
		)
	}
	return outcome.Refund, nil
}

func (r *RefundOrchestrator) finalizeLocal(ctx context.Context, _ string, refund *domain.Refund, fromState string) (*FinalizeRefundOutcome, error) {
	changed, err := r.Refunds.TransitionStateFrom(ctx, refund, fromState)
	if err != nil {
		var appErr *apperrors.Error
		if errors.As(err, &appErr) {
			return nil, err
		}
		return nil, apperrors.WrapInternalf(err, "update refund after channel call")
	}
	if !changed {
		current, getErr := r.Refunds.GetByIDForOrganization(ctx, refund.ID, refund.OrganizationID)
		if getErr != nil {
			return nil, getErr
		}
		return &FinalizeRefundOutcome{Refund: current, Applied: false}, nil
	}
	return &FinalizeRefundOutcome{Refund: refund, Applied: true}, nil
}

func amountsEqual(a, b float64) bool {
	da, errA := domain.ParseAmount(a)
	db, errB := domain.ParseAmount(b)
	return errA == nil && errB == nil && da == db
}

// markRefundFailed records a channel-side failure and persists it. A persistence
// failure is logged but does not mask the original channel error.
func markRefundFailed(ctx context.Context, repo domain.RefundsRepo, refund *domain.Refund, code, message string) {
	markRefundFailedFrom(ctx, repo, refund, domain.RefundStateRequested, code, message)
}

func markRefundFailedFrom(ctx context.Context, repo domain.RefundsRepo, refund *domain.Refund, fromState, code, message string) {
	refund.State = domain.RefundStateFailed
	completed := refund.RequestedAt
	refund.CompletedAt = &completed
	setRefundError(refund, code, message)
	refund.UpdatedAt = completed
	if _, err := repo.TransitionStateFrom(ctx, refund, fromState); err != nil {
		slog.WarnContext(ctx, "refund: persist failed state",
			"refund_id", refund.ID, "payment_id", refund.PaymentID, "error", err)
	}
}

func setRefundError(refund *domain.Refund, code, message string) {
	if code != "" {
		c := code
		refund.ErrorCode = &c
	}
	if message != "" {
		m := message
		refund.ErrorMessage = &m
	}
}

// ─── 辅助 ──────────────────────────────────────────────────────────────

// nowPtr 把 time.Time 转成 *time.Time 给 nullable 字段。
func nowPtr(t time.Time) *time.Time { return &t }
