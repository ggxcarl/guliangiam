package users

import (
	"context"
	"errors"
	"testing"

	platformaudit "github.com/guliangiam/guliangiam/internal/platform/auditdenial"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	authtransport "github.com/guliangiam/guliangiam/internal/transport/http/api/v1/auth"
)

type adminFlagPDPStub struct {
	allowed         bool
	resolveErr      error
	enforceErr      error
	enforcerID      string
	resolveOrgID    string
	model           string
	rvals           []interface{}
	privileged      bool
	lifecycleID     string
	enforceCalls    int
	privilegedCalls int
}

func (s *adminFlagPDPStub) ResolveEnforcerUUID(_ context.Context, organizationID string) (string, error) {
	s.resolveOrgID = organizationID
	if s.resolveErr != nil {
		return "", s.resolveErr
	}
	return "enforcer-1", nil
}

type adminFlagOrgStub struct {
	organization *AdminFlagOrganization
	err          error
	byIDCalls    int
	bySlugCalls  int
}

func (s *adminFlagOrgStub) GetByID(context.Context, string) (*AdminFlagOrganization, error) {
	s.byIDCalls++
	return s.organization, s.err
}

func (s *adminFlagOrgStub) GetBySlug(context.Context, string) (*AdminFlagOrganization, error) {
	s.bySlugCalls++
	return s.organization, s.err
}

func (s *adminFlagPDPStub) Enforce(_ context.Context, enforcerID, model string, rvals ...interface{}) (bool, error) {
	s.enforceCalls++
	s.enforcerID, s.model, s.rvals = enforcerID, model, rvals
	return s.allowed, s.enforceErr
}

func (s *adminFlagPDPStub) EnforcePrivileged(_ context.Context, enforcerID, model, lifecycleID string, rvals ...interface{}) (bool, error) {
	s.privilegedCalls++
	s.privileged = true
	s.enforcerID, s.model, s.lifecycleID, s.rvals = enforcerID, model, lifecycleID, rvals
	return s.allowed, s.enforceErr
}

func adminFlagSessionContext() context.Context {
	return authtransport.WithSessionContext(context.Background(), authtransport.SessionContext{
		UserID: "actor-1", Username: "operator", OrganizationID: "org-1", OrganizationSlug: "org-slug",
	})
}

func TestCreateUser_AdminFlagDeniedBeforeService(t *testing.T) {
	pdp := &adminFlagPDPStub{allowed: false}
	handler := Handler{Authorization: pdp} // nil Service proves no application write is reached
	_, err := handler.Create(adminFlagSessionContext(), CreateUserRequest{
		OrganizationID: "org-1", Username: "target", IsAdmin: true,
	})
	assertPEPErrorCode(t, err, apperrors.CodeForbidden)
	if pdp.enforceCalls != 1 || pdp.enforcerID != "enforcer-1" {
		t.Fatalf("enforce calls=%d enforcer=%q", pdp.enforceCalls, pdp.enforcerID)
	}
	want := []interface{}{"operator", "org-slug", "users", "admin"}
	if len(pdp.rvals) != len(want) {
		t.Fatalf("rvals=%#v", pdp.rvals)
	}
	for i := range want {
		if pdp.rvals[i] != want[i] {
			t.Fatalf("rvals=%#v, want %#v", pdp.rvals, want)
		}
	}
	if pdp.model != authtransport.RestrictedPrincipalModel("user") {
		t.Fatal("admin flag PEP did not select exact-grant model")
	}
}

func TestCreateUser_NonAdminDoesNotRequireAdminPermission(t *testing.T) {
	pdp := &adminFlagPDPStub{allowed: false}
	handler := Handler{Authorization: pdp}
	// The request reaches the zero Service after the PEP; recover only that
	// expected nil-pointer path and assert authorization was never consulted.
	func() {
		defer func() { _ = recover() }()
		_, _ = handler.Create(adminFlagSessionContext(), CreateUserRequest{OrganizationID: "org-1", IsAdmin: false})
	}()
	if pdp.enforceCalls != 0 {
		t.Fatalf("enforce calls=%d, want 0 for isAdmin=false", pdp.enforceCalls)
	}
}

func TestPatchUser_AdminFlagPEP(t *testing.T) {
	flag := true
	t.Run("denied before service", func(t *testing.T) {
		pdp := &adminFlagPDPStub{allowed: false}
		handler := Handler{Authorization: pdp}
		err := handler.Patch(adminFlagSessionContext(), "org-1", "user-1", PatchUserRequest{IsAdmin: &flag, Revision: 1})
		assertPEPErrorCode(t, err, apperrors.CodeForbidden)
	})

	t.Run("missing engine fails closed", func(t *testing.T) {
		handler := Handler{}
		err := handler.Patch(adminFlagSessionContext(), "org-1", "user-1", PatchUserRequest{IsAdmin: &flag, Revision: 1})
		assertPEPErrorCode(t, err, apperrors.CodeUnavailable)
	})

	t.Run("engine error fails closed", func(t *testing.T) {
		pdp := &adminFlagPDPStub{enforceErr: errors.New("store down")}
		handler := Handler{Authorization: pdp}
		err := handler.Patch(adminFlagSessionContext(), "org-1", "user-1", PatchUserRequest{IsAdmin: &flag, Revision: 1})
		assertPEPErrorCode(t, err, apperrors.CodeUnavailable)
	})

	t.Run("nil flag skips field PEP", func(t *testing.T) {
		pdp := &adminFlagPDPStub{allowed: true}
		handler := Handler{Authorization: pdp}
		// No service call should occur inside the PEP itself; invoke it directly
		// so the zero Service is irrelevant.
		if err := handler.authorizePatchAdminFlag(adminFlagSessionContext(), "org-1", "user-1", nil); err != nil {
			t.Fatal(err)
		}
		if pdp.enforceCalls != 0 {
			t.Fatalf("enforce calls=%d, want 0", pdp.enforceCalls)
		}
	})
}

func TestAdminFlagPEP_PrivilegedSession(t *testing.T) {
	pdp := &adminFlagPDPStub{allowed: true}
	handler := Handler{Authorization: pdp}
	ctx := authtransport.WithSessionContext(context.Background(), authtransport.SessionContext{
		Username: "operator", OrganizationID: "org-1", OrganizationSlug: "org-slug",
		IsPrivileged: true, LifecycleID: "lifecycle-1",
	})
	if err := handler.authorizeAdminFlag(ctx, "org-1"); err != nil {
		t.Fatal(err)
	}
	if pdp.privilegedCalls != 1 || pdp.enforceCalls != 0 || pdp.lifecycleID != "lifecycle-1" {
		t.Fatalf("privileged=%d normal=%d lifecycle=%q", pdp.privilegedCalls, pdp.enforceCalls, pdp.lifecycleID)
	}
}

type adminFlagAuditRecorder struct{ events []platformaudit.Event }

func (r *adminFlagAuditRecorder) Record(_ context.Context, event platformaudit.Event) {
	r.events = append(r.events, event)
}

func TestAdminFlagPEP_DenialRecordsSafeAuditEvent(t *testing.T) {
	pdp := &adminFlagPDPStub{allowed: false}
	recorder := &adminFlagAuditRecorder{}
	ctx := platformaudit.WithRecorder(adminFlagSessionContext(), recorder)
	handler := Handler{Authorization: pdp}
	err := handler.authorizeAdminFlag(ctx, "org-1", "target-user")
	assertPEPErrorCode(t, err, apperrors.CodeForbidden)
	if len(recorder.events) != 1 {
		t.Fatalf("audit events=%d, want 1", len(recorder.events))
	}
	event := recorder.events[0]
	if event.Action != "authz.users_admin_denied" || event.ResourceID != "target-user" ||
		event.OrganizationID != "org-1" || event.TargetTenant != "org-1" || event.Reason != "missing_users_admin" {
		t.Fatalf("unexpected audit event: %#v", event)
	}
	if event.Metadata["field"] != "isAdmin" || len(event.Metadata) != 1 {
		t.Fatalf("audit metadata must identify only the changed field: %#v", event.Metadata)
	}
}

func TestAdminFlagPEP_CrossTenantUsesTargetOrganizationDomain(t *testing.T) {
	for _, tc := range []struct {
		name            string
		target          string
		wantByIDCalls   int
		wantBySlugCalls int
	}{
		{name: "uuid", target: "01900000-0000-7000-8000-000000000099", wantByIDCalls: 1},
		{name: "slug", target: "target-org", wantBySlugCalls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pdp := &adminFlagPDPStub{allowed: true}
			orgs := &adminFlagOrgStub{organization: &AdminFlagOrganization{ID: "target-id", Slug: "target-slug"}}
			handler := Handler{Authorization: pdp, AdminFlagOrganizations: orgs}
			err := handler.authorizeAdminFlag(adminFlagSessionContext(), tc.target)
			if err != nil {
				t.Fatal(err)
			}
			if orgs.byIDCalls != tc.wantByIDCalls || orgs.bySlugCalls != tc.wantBySlugCalls {
				t.Fatalf("GetByID=%d GetBySlug=%d", orgs.byIDCalls, orgs.bySlugCalls)
			}
			if pdp.resolveOrgID != "target-id" {
				t.Fatalf("resolved enforcer org=%q, want canonical target-id", pdp.resolveOrgID)
			}
			want := []interface{}{"operator", "target-slug", "users", "admin"}
			if len(pdp.rvals) != len(want) {
				t.Fatalf("rvals=%#v", pdp.rvals)
			}
			for i := range want {
				if pdp.rvals[i] != want[i] {
					t.Fatalf("rvals=%#v, want %#v", pdp.rvals, want)
				}
			}
		})
	}
}

func TestAdminFlagPEP_CrossTenantDirectoryFailureFailsClosed(t *testing.T) {
	pdp := &adminFlagPDPStub{allowed: true}
	handler := Handler{Authorization: pdp}
	err := handler.authorizeAdminFlag(adminFlagSessionContext(), "target-org")
	assertPEPErrorCode(t, err, apperrors.CodeUnavailable)
	if pdp.enforceCalls != 0 {
		t.Fatalf("enforce calls=%d, want 0", pdp.enforceCalls)
	}
}

func assertPEPErrorCode(t *testing.T, err error, code apperrors.Code) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected %s error, got nil", code)
	}
	var appErr *apperrors.Error
	if !errors.As(err, &appErr) || appErr.Code != code {
		t.Fatalf("error=%v, want code %s", err, code)
	}
}
