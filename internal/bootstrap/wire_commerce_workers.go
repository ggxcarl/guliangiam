// wire_commerce_workers.go — Commerce domain background workers + history repos + ldapSync.
// 从 runtime.go NewRuntime L565-616 抽离，保持 bootstrap 包级 private function。
// 包含: meteringAggregateWorker, paymentsQueryWorker, paymentsReconWorker (均已 Start),
//
//	paymentsReconService, paymentsChannelConfigService, 3 个 history repo, ldapSyncService.
package bootstrap

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	appb2b "github.com/guliangiam/guliangiam/internal/app/b2b"
	appcron "github.com/guliangiam/guliangiam/internal/app/cron"
	appldapsync "github.com/guliangiam/guliangiam/internal/app/ldapsync"
	appmetering "github.com/guliangiam/guliangiam/internal/app/metering"
	apppayments "github.com/guliangiam/guliangiam/internal/app/payments"
	appproviders "github.com/guliangiam/guliangiam/internal/app/providers"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	aiuow "github.com/guliangiam/guliangiam/internal/app/uow/ai"

	domainldaps "github.com/guliangiam/guliangiam/internal/domain/ldaps"
	domainpayments "github.com/guliangiam/guliangiam/internal/domain/payments"
	mysqlpayments "github.com/guliangiam/guliangiam/internal/infra/mysql/payments"
	infrapg "github.com/guliangiam/guliangiam/internal/infra/postgres"
	infraldapsync "github.com/guliangiam/guliangiam/internal/infra/postgres/ldapsync"
	infrapgpayments "github.com/guliangiam/guliangiam/internal/infra/postgres/payments"
	infrapgproviders "github.com/guliangiam/guliangiam/internal/infra/postgres/providers"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	platformcrypto "github.com/guliangiam/guliangiam/internal/platform/crypto"
	"github.com/guliangiam/guliangiam/internal/platform/recover"
	platformuuid "github.com/guliangiam/guliangiam/internal/platform/uuid"
)

// commerceWorkers 聚合 Commerce 域后台 Worker 与配套 repo/service。
type commerceWorkers struct {
	MeteringAggregate        *appmetering.AggregateWorker
	PaymentsRecon            apppayments.ReconService
	PaymentsChannelConfig    apppayments.ChannelConfigService
	PaymentsAttempts         domainpayments.AttemptsRepo
	PaymentsRefunds          domainpayments.RefundsRepo
	PaymentsCallbackReceipts domainpayments.CallbackReceiptsRepo
	PaymentsRepo             domainpayments.Repository
	PaymentsChannelConfigs   domainpayments.ChannelConfigsRepo
	PaymentGatewayRegistry   *apppayments.GatewayRegistry
	RefundRecovery           *apppayments.RefundRecoveryWorker
	LDAPSync                 *appldapsync.Service
	ProviderConsistency      *appproviders.ConsistencyWorker
}

type paymentRepositories struct {
	payments      domainpayments.Repository
	attempts      domainpayments.AttemptsRepo
	refunds       domainpayments.RefundsRepo
	callback      domainpayments.CallbackReceiptsRepo
	recon         domainpayments.ReconRepo
	channelConfig domainpayments.ChannelConfigsRepo
}

func selectPaymentRepositories(pool *pgxpool.Pool, mysqlDB *sql.DB) paymentRepositories {
	if (pool == nil) == (mysqlDB == nil) {
		// Both handles set means driver wiring is ambiguous; both nil would
		// construct PostgreSQL repositories around a nil pool. Fail at the
		// composition root instead of surfacing a nil-pointer/500 on requests.
		panic("exactly one of PostgreSQL pool or MySQL DB must be configured for payment repositories")
	}
	if mysqlDB != nil {
		return paymentRepositories{
			payments:      mysqlpayments.NewRepository(mysqlDB),
			attempts:      mysqlpayments.NewAttemptsRepository(mysqlDB),
			refunds:       mysqlpayments.NewRefundsRepository(mysqlDB),
			callback:      mysqlpayments.NewCallbackReceiptsRepository(mysqlDB),
			recon:         mysqlpayments.NewReconRepository(mysqlDB),
			channelConfig: mysqlpayments.NewChannelConfigsRepository(mysqlDB),
		}
	}
	return paymentRepositories{
		payments:      infrapgpayments.NewRepository(pool),
		attempts:      infrapgpayments.NewAttemptsRepository(pool),
		refunds:       infrapgpayments.NewRefundsRepository(pool),
		callback:      infrapgpayments.NewCallbackReceiptsRepository(pool),
		recon:         infrapgpayments.NewReconRepository(pool),
		channelConfig: infrapgpayments.NewChannelConfigsRepository(pool),
	}
}

// wireCommerceWorkers 构造并启动 Commerce 域后台 Worker + 配套 repo/service。
// 副作用: meteringAggregateWorker 以 goroutine 启动（workersCtx），
// paymentsQueryWorker / paymentsReconWorker / providerConsistencyWorker 内部 Start()，ldapSyncService.StartScheduler().
func wireCommerceWorkers(
	pool *pgxpool.Pool,
	mysqlDB *sql.DB,
	unitOfWork appuow.UnitOfWork,
	clockProvider clock.Clock,
	uuidGenerator platformuuid.Generator,
	workersCtx context.Context,
	paymentGatewayRegistry *apppayments.GatewayRegistry,
) commerceWorkers {
	// ── metering AggregateWorker ──────────────────────────────────────────
	// 周期性扫 metering_events → 幂等 RefreshAggregate 入 metering_aggregates。
	// 与 outbox worker 独立 goroutine，metering_events 追加型 + RefreshAggregate 幂等 SUM → 安全并发。
	aiAccessors, ok := unitOfWork.(aiuow.AIAccessors)
	if !ok {
		panic("unit of work does not implement AIAccessors")
	}
	meteringAggregateWorker := appmetering.NewAggregateWorker(aiAccessors.Metering(), slog.Default(), 5*time.Minute)
	recover.SafeGo("metering-aggregate", func() {
		if err := meteringAggregateWorker.Start(workersCtx); err != nil {
			slog.Warn("metering aggregate worker returned", "err", err)
		}
	})

	// Select the repository matching the active storage driver. In particular,
	// MySQL HTTP handlers must not retain PostgreSQL repositories backed by a
	// nil pool. Background query/reconcile scheduling remains PostgreSQL-only
	// until the MySQL worker lease and concurrent channel paths are verified.
	paymentRepos := selectPaymentRepositories(pool, mysqlDB)
	paymentsRepo := paymentRepos.payments
	paymentsAttemptsRepo := paymentRepos.attempts
	paymentsRefundsRepo := paymentRepos.refunds
	paymentsCallbackRepo := paymentRepos.callback
	paymentsReconRepo := paymentRepos.recon
	paymentsChannelConfigRepo := paymentRepos.channelConfig

	// ── payments Query/Reconcile + provider consistency ─────────────────
	// PostgreSQL workers start below. MySQL keeps its request paths wired but
	// does not start these schedulers until real lease/concurrency evidence.
	paymentsQueryRegistry := apppayments.NewGatewayRegistry()
	paymentsQueryWorker := apppayments.NewQueryWorker(
		paymentsRepo,
		paymentsAttemptsRepo,
		clockProvider, uuidGenerator,
		paymentsQueryRegistry,
		60*time.Second, 50,
	)
	paymentsReconRegistry := apppayments.NewGatewayRegistry()
	paymentsReconWorker := apppayments.NewReconcileWorker(
		paymentsRepo,
		paymentsReconRepo,
		clockProvider, uuidGenerator,
		paymentsReconRegistry,
		5*time.Minute, 10,
	)
	var providerConsistencyWorker *appproviders.ConsistencyWorker
	var refundRecoveryWorker *apppayments.RefundRecoveryWorker
	if pool != nil {
		paymentsQueryWorker.Start(workersCtx)
		paymentsReconWorker.Start(workersCtx)

		refundExecutor := refundExecutor{uow: unitOfWork, registry: paymentGatewayRegistry}
		refundRecoveryWorker = apppayments.NewRefundRecoveryWorker(
			nil, paymentsRepo, paymentGatewayRegistry, refundExecutor, clockProvider, 50,
		).WithUoW(refundRecoveryUoW{uow: unitOfWork})
		refundRecoveryWorker.Start(workersCtx)

		providerConsistencyWorker = appproviders.NewConsistencyWorker(
			infrapgproviders.NewRepository(infrapg.NewInstrumentedDBTX(pool)),
			unitOfWork, clockProvider, uuidGenerator, 24*time.Hour, slog.Default(),
		)
		providerConsistencyWorker.Start(workersCtx)
	} else {
		slog.Warn("PostgreSQL-only commerce background workers disabled under MySQL driver",
			"workers", "payments-query,payments-reconcile,provider-consistency")
	}

	// ── B2B 域名自动续验 Worker ───────────────────────────────────────────
	// 2min ticker 原子认领到期 pending 域名（租约 5min）→ DNS TXT → verified/retry/failed。
	// worker.run 内部注入 tenantctx.System，ClaimPending 在事务内读写跨租户行。
	b2bVerifyWorker := appcron.NewB2BVerifyWorker(
		appb2b.NewService(clockProvider, uuidGenerator, unitOfWork),
		appcron.WithLogger(slog.Default()),
	)
	b2bVerifyWorker.Start(workersCtx)

	paymentsReconService := apppayments.NewReconService(
		paymentsReconRepo,
		paymentsReconWorker,
		uuidGenerator,
		unitOfWork,
	)

	paymentsChannelConfigService := apppayments.NewChannelConfigService(
		paymentsChannelConfigRepo,
		clockProvider,
		// Reuse the process-wide field encryptor published by applyFieldEncryption.
		// It implements the app-layer ChannelConfigCipher port; no second
		// encryption abstraction is introduced.
		platformcrypto.GlobalFieldEncryptor(),
		uuidGenerator,
	)

	// ── LDAP Sync scheduler ────────────────────────────────────────────────
	// MySQL 分支 pool=nil：LDAP Sync 仓储只有 PostgreSQL 实现。注入「能力不可用」
	// 实现并跳过 scheduler，避免 nil pool 在后台 goroutine 里 panic 导致进程退出；
	// 请求侧得到 503 + unavailable（OPEN-API-36）。
	var ldapSyncRepo domainldaps.SyncRepository
	if pool == nil {
		ldapSyncRepo = unavailableLDAPSyncRepository{}
	} else {
		ldapSyncRepo = infraldapsync.NewRepository(pool)
	}
	ldapSyncService := appldapsync.NewService(ldapSyncRepo, unitOfWork.Ldaps(), unitOfWork.Users())
	if pool != nil {
		ldapSyncService.WithLockProvider(infrapg.NewAdvisoryLockProvider(pool))
		ldapSyncService.StartScheduler()
	}

	return commerceWorkers{
		MeteringAggregate:        meteringAggregateWorker,
		PaymentsRecon:            paymentsReconService,
		PaymentsChannelConfig:    paymentsChannelConfigService,
		PaymentsAttempts:         paymentsAttemptsRepo,
		PaymentsRefunds:          paymentsRefundsRepo,
		PaymentsCallbackReceipts: paymentsCallbackRepo,
		PaymentsRepo:             paymentsRepo,
		PaymentsChannelConfigs:   paymentsChannelConfigRepo,
		PaymentGatewayRegistry:   paymentGatewayRegistry,
		RefundRecovery:           refundRecoveryWorker,
		LDAPSync:                 ldapSyncService,
		ProviderConsistency:      providerConsistencyWorker,
	}
}
