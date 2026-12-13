package auth

import (
	"context"
	"testing"
	"time"

	kerberosdomain "github.com/guliangiam/guliangiam/internal/domain/kerberostickets"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type kerberosValidationUOW struct {
	*casTestUnitOfWork
	tickets kerberosdomain.Repository
}

func (u *kerberosValidationUOW) KerberosTickets() kerberosdomain.Repository { return u.tickets }

type kerberosValidationRepo struct {
	ticket *kerberosdomain.Ticket
}

func (r *kerberosValidationRepo) GetByTicketID(context.Context, string) (*kerberosdomain.Ticket, error) {
	if r.ticket == nil {
		return nil, apperrors.NewNotFound("ticket not found")
	}
	return r.ticket, nil
}
func (r *kerberosValidationRepo) Create(context.Context, *kerberosdomain.Ticket) error { return nil }
func (r *kerberosValidationRepo) DeleteByTicketID(context.Context, string) error {
	r.ticket = nil
	return nil
}
func (r *kerberosValidationRepo) DeleteExpired(context.Context) (int64, error) { return 0, nil }

func TestValidateKerberosTicketRechecksUser(t *testing.T) {
	now := time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name   string
		user   *userdomain.User
		wantOK bool
	}{
		{name: "active", user: newTestUser(), wantOK: true},
		{name: "disabled", user: newTestUser(func(u *userdomain.User) { u.Status = "disabled" })},
		{name: "forbidden", user: newTestUser(func(u *userdomain.User) { u.IsForbidden = true })},
		{name: "deleted", user: newTestUser(func(u *userdomain.User) { u.IsDeleted = true })},
		{name: "missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base, _ := newCASAdmissionService(t, tc.user, nil)
			tickets := &kerberosValidationRepo{ticket: &kerberosdomain.Ticket{
				TicketID: "KRBT-1", UserID: testUserID, Username: testUsername,
				ExpiresAt: now.Add(time.Hour),
			}}
			svc := base
			svc.Clock = fakeClock{fixedTime: now}
			svc.UOW = &kerberosValidationUOW{casTestUnitOfWork: base.UOW.(*casTestUnitOfWork), tickets: tickets}
			ticket, err := svc.ValidateKerberosTicket(context.Background(), "KRBT-1")
			if tc.wantOK {
				require.NoError(t, err)
				assert.Equal(t, "KRBT-1", ticket.TicketID)
				return
			}
			require.Error(t, err)
			assert.Nil(t, ticket)
			assert.Equal(t, apperrors.CodeUnauthorized, apperrors.FromError(err).Code)
		})
	}
}
