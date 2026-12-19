package bootstrap

import (
	"database/sql"
	"reflect"
	"testing"

	mysqlpayments "github.com/guliangiam/guliangiam/internal/infra/mysql/payments"
	infrapgpayments "github.com/guliangiam/guliangiam/internal/infra/postgres/payments"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSelectPaymentRepositoriesUsesMySQLWhenMySQLPoolPresent(t *testing.T) {
	repos := selectPaymentRepositories(nil, &sql.DB{})
	require.NotNil(t, repos.payments)
	assert.IsType(t, mysqlpayments.Repository{}, repos.payments)
	assert.IsType(t, mysqlpayments.AttemptsRepository{}, repos.attempts)
	assert.IsType(t, mysqlpayments.RefundsRepository{}, repos.refunds)
	assert.IsType(t, mysqlpayments.CallbackReceiptsRepository{}, repos.callback)
	assert.IsType(t, mysqlpayments.ReconRepository{}, repos.recon)
	assert.IsType(t, mysqlpayments.ChannelConfigsRepository{}, repos.channelConfig)
}

func TestSelectPaymentRepositoriesDefaultsToPostgres(t *testing.T) {
	repos := selectPaymentRepositories(&pgxpool.Pool{}, nil)
	require.NotNil(t, repos.payments)
	assert.IsType(t, infrapgpayments.Repository{}, repos.payments)
	assert.IsType(t, infrapgpayments.AttemptsRepository{}, repos.attempts)
	assert.IsType(t, infrapgpayments.RefundsRepository{}, repos.refunds)
	assert.IsType(t, infrapgpayments.CallbackReceiptsRepository{}, repos.callback)
	assert.IsType(t, infrapgpayments.ReconRepository{}, repos.recon)
	assert.IsType(t, infrapgpayments.ChannelConfigsRepository{}, repos.channelConfig)
}

func TestPaymentRepositorySelectionDoesNotReturnTypedNilInterfaces(t *testing.T) {
	repos := selectPaymentRepositories(nil, &sql.DB{})
	value := reflect.ValueOf(repos.payments)
	assert.False(t, value.Kind() == reflect.Ptr && value.IsNil())
}

func TestSelectPaymentRepositoriesRejectsAmbiguousOrMissingPool(t *testing.T) {
	assert.PanicsWithValue(t,
		"exactly one of PostgreSQL pool or MySQL DB must be configured for payment repositories",
		func() { selectPaymentRepositories(nil, nil) })
	assert.PanicsWithValue(t,
		"exactly one of PostgreSQL pool or MySQL DB must be configured for payment repositories",
		func() { selectPaymentRepositories(&pgxpool.Pool{}, &sql.DB{}) })
}
