package users

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	roledomain "github.com/guliangiam/guliangiam/internal/domain/roles"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformoutbox "github.com/guliangiam/guliangiam/internal/platform/outbox"
)

type recordedRoleSync struct {
	orgID    string
	orgSlug  string
	username string
	roles    []string
}

type recordedRoleCleanup struct {
	orgID    string
	roleID   string
	roleName string
}

type recordedGraphSync struct {
	orgID         string
	orgSlug       string
	edges         [][2]string
	legacyRoleIDs []string
}

type recordingRolePolicyManager struct {
	calls        []recordedRoleSync
	cleanupCalls []recordedRoleCleanup
	graphCalls   []recordedGraphSync
	err          error
}

type countingPermissionCacheInvalidator struct{ calls int }

func (c *countingPermissionCacheInvalidator) InvalidateAllPermissionCaches() { c.calls++ }

func (m *recordingRolePolicyManager) SyncUserRoles(_ context.Context, orgID, orgSlug, username string, roleNames []string) error {
	m.calls = append(m.calls, recordedRoleSync{orgID: orgID, orgSlug: orgSlug, username: username, roles: append([]string(nil), roleNames...)})
	return m.err
}

func (m *recordingRolePolicyManager) SyncRoleInheritance(_ context.Context, orgID, orgSlug string, edges [][2]string, legacyRoleIDs []string) error {
	m.graphCalls = append(m.graphCalls, recordedGraphSync{
		orgID: orgID, orgSlug: orgSlug,
		edges: append([][2]string(nil), edges...), legacyRoleIDs: append([]string(nil), legacyRoleIDs...),
	})
	return m.err
}

func (m *recordingRolePolicyManager) CleanupDeletedRole(_ context.Context, orgID, roleID, roleName string, includeRoleName bool) error {
	if !includeRoleName {
		roleName = ""
	}
	m.cleanupCalls = append(m.cleanupCalls, recordedRoleCleanup{orgID: orgID, roleID: roleID, roleName: roleName})
	return m.err
}

func roleSyncFixture(t *testing.T, manager RolePolicyManager) Service {
	t.Helper()
	userRepo := &svcMockUserRepo{
		getByIDFn: func(context.Context, string) (*userdomain.User, error) {
			return &userdomain.User{
				ID: "user-1", OrganizationID: "org-1", Username: "approver",
				RoleBindings: []userdomain.UserRoleBinding{{UserID: "user-1", RoleID: "role-1"}, {UserID: "user-1", RoleID: "role-jit"}},
			}, nil
		},
		listRoleNamesFn: func(context.Context, string) ([]string, error) {
			return []string{"built-in-editor"}, nil
		},
		jitRoleIDs: []string{"role-jit"},
	}
	userRepo.listRoleBindingsFn = func(context.Context, string) ([]userdomain.UserRoleBinding, error) {
		loaded, err := userRepo.GetByID(context.Background(), "user-1")
		if err != nil {
			return nil, err
		}
		return loaded.RoleBindings, nil
	}
	orgRepo := &svcMockOrgRepo{
		getByIDFn: func(context.Context, string) (*orgdomain.Organization, error) {
			return &orgdomain.Organization{ID: "org-1", Slug: "built-in"}, nil
		},
	}
	return Service{
		Clock:        svcFakeClock{fixedTime: time.Now()},
		UUID:         svcFakeUUID{fixedID: "event-1"},
		UOW:          &svcTestUnitOfWork{users: userRepo, organizations: orgRepo, roles: svcAnyRoleRepo{}},
		RolePolicies: manager,
	}
}

func roleSyncOutbox(svc *Service) *captureOutbox {
	outbox := &captureOutbox{}
	svc.UOW.(*svcTestUnitOfWork).outbox = outbox
	return outbox
}

func requireSingleRoleProjection(t *testing.T, outbox *captureOutbox, deleted bool) *domainoutbox.OutboxEvent {
	t.Helper()
	var events []*domainoutbox.OutboxEvent
	for _, event := range outbox.events {
		if event.AggregateType == RoleProjectionAggregateType {
			events = append(events, event)
		}
	}
	if len(events) != 1 {
		t.Fatalf("role projection events = %d, want 1 (all outbox events: %d)", len(events), len(outbox.events))
	}
	event := events[0]
	if event.EventType != roleProjectionEventType || event.AggregateID != "user-1" {
		t.Fatalf("unexpected projection event: %+v", event)
	}
	var payload roleProjectionPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if payload.Deleted != deleted {
		t.Fatalf("deleted = %v, want %v", payload.Deleted, deleted)
	}
	return event
}

func TestReplaceUserRoleBindings_ProjectsRolesIntoCasbin(t *testing.T) {
	manager := &recordingRolePolicyManager{}
	svc := roleSyncFixture(t, manager)
	outbox := roleSyncOutbox(&svc)

	if err := svc.ReplaceUserRoleBindings(context.Background(), "org-1", "user-1", []ReplaceUserRoleBindingCommand{{RoleID: "role-1"}}); err != nil {
		t.Fatalf("ReplaceUserRoleBindings() error = %v", err)
	}
	requireSingleRoleProjection(t, outbox, false)
	if len(manager.calls) != 1 {
		t.Fatalf("SyncUserRoles calls = %d, want 1", len(manager.calls))
	}
	call := manager.calls[0]
	if call.orgID != "org-1" || call.orgSlug != "built-in" || call.username != "approver" {
		t.Fatalf("unexpected sync scope: %+v", call)
	}
	if len(call.roles) != 1 || call.roles[0] != "built-in-editor" {
		t.Fatalf("roles = %v, want [built-in-editor]", call.roles)
	}
}

func TestDeleteUserRoleBinding_ProjectsRolesIntoCasbin(t *testing.T) {
	manager := &recordingRolePolicyManager{}
	svc := roleSyncFixture(t, manager)
	outbox := roleSyncOutbox(&svc)

	if err := svc.DeleteUserRoleBinding(context.Background(), "org-1", "user-1", "role-1"); err != nil {
		t.Fatalf("DeleteUserRoleBinding() error = %v", err)
	}
	requireSingleRoleProjection(t, outbox, false)
	if len(manager.calls) != 1 {
		t.Fatalf("SyncUserRoles calls = %d, want 1", len(manager.calls))
	}
}

func TestReplaceUserRoleBindings_PreservesJITRoleInMoverDiff(t *testing.T) {
	manager := &recordingRolePolicyManager{}
	svc := roleSyncFixture(t, manager)
	uow := svc.UOW.(*svcTestUnitOfWork)
	var persisted []userdomain.UserRoleBinding
	uow.users.replaceRoleBindingsFn = func(_ context.Context, _ string, bindings []userdomain.UserRoleBinding) error {
		persisted = append([]userdomain.UserRoleBinding(nil), bindings...)
		return nil
	}
	if err := svc.ReplaceUserRoleBindings(context.Background(), "org-1", "user-1", []ReplaceUserRoleBindingCommand{{RoleID: "role-1"}}); err != nil {
		t.Fatalf("ReplaceUserRoleBindings() error = %v", err)
	}
	require.Len(t, persisted, 2)
	require.ElementsMatch(t, []string{"role-1", "role-jit"}, []string{persisted[0].RoleID, persisted[1].RoleID})
}

func TestDeleteUserRoleBinding_JITGrantRequiresLifecycleRevocation(t *testing.T) {
	manager := &recordingRolePolicyManager{}
	svc := roleSyncFixture(t, manager)
	uow := svc.UOW.(*svcTestUnitOfWork)
	replaceCalls := 0
	uow.users.replaceRoleBindingsFn = func(context.Context, string, []userdomain.UserRoleBinding) error {
		replaceCalls++
		return nil
	}

	err := svc.DeleteUserRoleBinding(context.Background(), "org-1", "user-1", "role-jit")
	require.Error(t, err)
	require.Equal(t, apperrors.CodeConflict, apperrors.FromError(err).Code)
	require.Zero(t, replaceCalls)
	require.Empty(t, roleSyncOutbox(&svc).events)
	require.Zero(t, len(manager.calls))
}

func TestDeleteUserRoleBinding_MissingLinkRetryRepairsPolicy(t *testing.T) {
	manager := &recordingRolePolicyManager{}
	svc := roleSyncFixture(t, manager)
	// Simulate the retry after the binding and audit committed but the previous
	// post-commit Casbin projection failed.
	user := &userdomain.User{ID: "user-1", OrganizationID: "org-1", Username: "approver"}
	svc.UOW.(*svcTestUnitOfWork).users = &svcMockUserRepo{
		getByIDForOrganizationFn: func(context.Context, string, string) (*userdomain.User, error) {
			return user, nil
		},
		getByIDFn: func(context.Context, string) (*userdomain.User, error) {
			return user, nil
		},
		listRoleNamesFn: func(context.Context, string) ([]string, error) {
			return []string{"built-in-editor"}, nil
		},
	}

	err := svc.DeleteUserRoleBinding(context.Background(), "org-1", "user-1", "role-1")
	if code := apperrors.FromError(err).Code; code != apperrors.CodeNotFound {
		t.Fatalf("missing link must preserve 404, got %s", code)
	}
	if len(manager.calls) != 1 {
		t.Fatalf("SyncUserRoles calls = %d, want 1", len(manager.calls))
	}
}

func TestDeleteUserRoleBinding_MissingUserDoesNotResyncAsSuccess(t *testing.T) {
	manager := &recordingRolePolicyManager{}
	svc := roleSyncFixture(t, manager)
	notFound := apperrors.NewNotFound("user not found")
	svc.UOW.(*svcTestUnitOfWork).users = &svcMockUserRepo{
		getByIDForOrganizationFn: func(context.Context, string, string) (*userdomain.User, error) {
			return nil, notFound
		},
		getByIDFn: func(context.Context, string) (*userdomain.User, error) {
			return nil, notFound
		},
	}

	err := svc.DeleteUserRoleBinding(context.Background(), "org-1", "user-1", "role-1")
	if code := apperrors.FromError(err).Code; code != apperrors.CodeNotFound {
		t.Fatalf("error code = %s, want not_found", code)
	}
	if len(manager.calls) != 0 {
		t.Fatalf("SyncUserRoles calls = %d, want 0", len(manager.calls))
	}
}

func TestReplaceUserRoleBindings_CommitsWhenPolicyProjectionFails(t *testing.T) {
	manager := &recordingRolePolicyManager{err: apperrors.NewInternal("policy store unavailable")}
	svc := roleSyncFixture(t, manager)
	cache := &countingPermissionCacheInvalidator{}
	svc.PermissionCacheInvalidator = cache
	outbox := roleSyncOutbox(&svc)

	err := svc.ReplaceUserRoleBindings(context.Background(), "org-1", "user-1", []ReplaceUserRoleBindingCommand{{RoleID: "role-1"}})
	if err != nil {
		t.Fatalf("committed binding must not report a post-commit projection failure: %v", err)
	}
	requireSingleRoleProjection(t, outbox, false)
	require.Zero(t, cache.calls, "failed projection must not clear cache as if authorization converged")

	manager.err = nil
	svc.projectUserRolesAfterCommit(context.Background(), "user-1")
	require.Equal(t, 1, cache.calls)
}

func TestResyncUserRoles_LocksUserBeforeReadingBindings(t *testing.T) {
	manager := &recordingRolePolicyManager{}
	svc := roleSyncFixture(t, manager)
	uow := svc.UOW.(*svcTestUnitOfWork)
	var sequence []string
	uow.users.lockByIDFn = func(context.Context, string) error {
		sequence = append(sequence, "lock")
		return nil
	}
	uow.users.listRoleNamesFn = func(context.Context, string) ([]string, error) {
		sequence = append(sequence, "roles")
		return []string{"built-in-editor"}, nil
	}
	if err := svc.resyncUserRoles(context.Background(), "user-1"); err != nil {
		t.Fatalf("resyncUserRoles() error = %v", err)
	}
	if len(sequence) != 2 || sequence[0] != "lock" || sequence[1] != "roles" {
		t.Fatalf("operation order = %v, want [lock roles]", sequence)
	}
}

func TestRoleProjectionOutboxHandler_EnableDisableRecomputesRoles(t *testing.T) {
	manager := &recordingRolePolicyManager{}
	svc := roleSyncFixture(t, manager)
	uow := svc.UOW.(*svcTestUnitOfWork)
	enabled := false
	uow.users.listRoleNamesFn = func(context.Context, string) ([]string, error) {
		if enabled {
			return []string{"editor"}, nil
		}
		return nil, nil
	}
	handler := NewRoleProjectionOutboxHandler(uow, manager)
	item := &platformoutbox.OutboxItem{Payload: []byte(`{"userId":"user-1"}`)}

	if err := handler.Handle(context.Background(), item); err != nil {
		t.Fatalf("disabled Handle() error = %v", err)
	}
	if got := manager.calls[0].roles; len(got) != 0 {
		t.Fatalf("disabled roles = %v, want none", got)
	}
	enabled = true
	if err := handler.Handle(context.Background(), item); err != nil {
		t.Fatalf("enabled Handle() error = %v", err)
	}
	if got := manager.calls[1].roles; len(got) != 1 || got[0] != "editor" {
		t.Fatalf("enabled roles = %v, want [editor]", got)
	}
}

func TestRoleProjectionOutboxHandler_ReconcilesLatestRoles(t *testing.T) {
	manager := &recordingRolePolicyManager{}
	svc := roleSyncFixture(t, manager)
	handler := NewRoleProjectionOutboxHandler(svc.UOW.(appuow.UnitOfWork), manager)
	orgID := "org-1"
	item := &platformoutbox.OutboxItem{
		OrganizationID: &orgID,
		Payload:        []byte(`{"userId":"user-1"}`),
	}

	if err := handler.Handle(context.Background(), item); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if len(manager.calls) != 1 || manager.calls[0].username != "approver" {
		t.Fatalf("unexpected sync calls: %+v", manager.calls)
	}
}

func TestRoleProjectionOutboxHandler_DeletedUsesCommittedSubject(t *testing.T) {
	manager := &recordingRolePolicyManager{}
	svc := roleSyncFixture(t, manager)
	handler := NewRoleProjectionOutboxHandler(svc.UOW.(appuow.UnitOfWork), manager)
	orgID := "org-1"
	item := &platformoutbox.OutboxItem{
		OrganizationID: &orgID,
		Payload:        []byte(`{"userId":"user-1","deleted":true,"username":"approver","orgSlug":"built-in"}`),
	}

	if err := handler.Handle(context.Background(), item); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if len(manager.calls) != 1 {
		t.Fatalf("SyncUserRoles calls = %d, want 1", len(manager.calls))
	}
	call := manager.calls[0]
	if call.orgID != orgID || call.orgSlug != "built-in" || call.username != "approver" || call.roles != nil {
		t.Fatalf("unexpected deletion projection: %+v", call)
	}
}

func TestRoleProjectionOutboxHandler_DeletedRoleLifecycle(t *testing.T) {
	manager := &recordingRolePolicyManager{}
	svc := roleSyncFixture(t, manager)
	handler := NewRoleProjectionOutboxHandler(svc.UOW.(appuow.UnitOfWork), manager)
	orgID := "org-1"
	item := &platformoutbox.OutboxItem{
		AggregateType:  RoleLifecycleAggregateType,
		OrganizationID: &orgID,
		Payload:        []byte(`{"roleId":"role-1","roleName":"editor","action":"deleted"}`),
	}

	if err := handler.Handle(context.Background(), item); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	want := recordedRoleCleanup{orgID: orgID, roleID: "role-1", roleName: "editor"}
	if len(manager.cleanupCalls) != 1 || manager.cleanupCalls[0] != want {
		t.Fatalf("cleanup calls = %+v, want %+v", manager.cleanupCalls, want)
	}
}

func TestRoleLifecycleOutboxHandler_SkipsNameCleanupWhenReused(t *testing.T) {
	manager := &recordingRolePolicyManager{}
	svc := roleSyncFixture(t, manager)
	svc.UOW.(*svcTestUnitOfWork).roles = svcAnyRoleRepo{nameExists: true}
	handler := NewRoleProjectionOutboxHandler(svc.UOW.(appuow.UnitOfWork), manager)
	orgID := "org-1"
	item := &platformoutbox.OutboxItem{
		AggregateType:  RoleLifecycleAggregateType,
		OrganizationID: &orgID,
		Payload:        []byte(`{"roleId":"role-1","roleName":"editor","action":"deleted"}`),
	}
	if err := handler.Handle(context.Background(), item); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if len(manager.cleanupCalls) != 0 {
		t.Fatalf("cleanup calls = %+v, want 0 for reused name", manager.cleanupCalls)
	}
}

func TestRoleLifecycleOutboxHandler_CleanupFailureIsRetryable(t *testing.T) {
	manager := &recordingRolePolicyManager{err: apperrors.NewUnavailable("policy store unavailable")}
	svc := roleSyncFixture(t, manager)
	handler := NewRoleProjectionOutboxHandler(svc.UOW.(appuow.UnitOfWork), manager)
	orgID := "org-1"
	item := &platformoutbox.OutboxItem{
		AggregateType:  RoleLifecycleAggregateType,
		OrganizationID: &orgID,
		Payload:        []byte(`{"roleId":"role-1","roleName":"editor","action":"deleted"}`),
	}
	err := handler.Handle(context.Background(), item)
	if err == nil || platformoutbox.IsPermanent(err) {
		t.Fatalf("error = %v, want retryable failure", err)
	}
	manager.err = nil
	if err := handler.Handle(context.Background(), item); err != nil {
		t.Fatalf("retry Handle() error = %v", err)
	}
	if len(manager.cleanupCalls) != 2 {
		t.Fatalf("cleanup calls = %d, want failure + retry", len(manager.cleanupCalls))
	}
}

func TestRoleLifecycleOutboxHandler_GraphChangeRetriesAndReloadsCurrentGraph(t *testing.T) {
	manager := &recordingRolePolicyManager{err: apperrors.NewUnavailable("casbin unavailable")}
	svc := roleSyncFixture(t, manager)
	uow := svc.UOW.(*svcTestUnitOfWork)
	uow.roles = svcAnyRoleRepo{roles: []*roledomain.Role{
		{ID: "parent-id", OrganizationID: "org-1", Name: "parent", IsEnabled: true},
		{ID: "child-id", OrganizationID: "org-1", Name: "child", IsEnabled: true, RoleIDs: []string{"parent-id"}},
	}}
	handler := NewRoleProjectionOutboxHandler(uow, manager)
	orgID := "org-1"
	item := &platformoutbox.OutboxItem{
		AggregateType:  RoleLifecycleAggregateType,
		OrganizationID: &orgID,
		Payload:        []byte(`{"roleId":"child-id","action":"graph_changed"}`),
	}
	err := handler.Handle(context.Background(), item)
	require.Error(t, err)
	require.False(t, platformoutbox.IsPermanent(err))
	manager.err = nil
	require.NoError(t, handler.Handle(context.Background(), item))
	require.Len(t, manager.graphCalls, 2)
	call := manager.graphCalls[1]
	require.Equal(t, "built-in", call.orgSlug)
	require.Equal(t, [][2]string{{"child", "parent"}}, call.edges)
	require.ElementsMatch(t, []string{"parent-id", "child-id"}, call.legacyRoleIDs)
}

func TestRoleProjectionOutboxHandler_InvalidRoleLifecycleIsPermanent(t *testing.T) {
	manager := &recordingRolePolicyManager{}
	svc := roleSyncFixture(t, manager)
	handler := NewRoleProjectionOutboxHandler(svc.UOW.(appuow.UnitOfWork), manager)
	orgID := "org-1"
	item := &platformoutbox.OutboxItem{
		AggregateType:  RoleLifecycleAggregateType,
		OrganizationID: &orgID,
		Payload:        []byte(`{"roleId":"role-1","roleName":"editor","action":"disabled"}`),
	}

	err := handler.Handle(context.Background(), item)
	if !platformoutbox.IsPermanent(err) {
		t.Fatalf("error = %v, want permanent", err)
	}
	if len(manager.cleanupCalls) != 0 {
		t.Fatalf("cleanup calls = %d, want 0", len(manager.cleanupCalls))
	}
}

func TestRoleProjectionOutboxHandler_InvalidPayloadIsPermanent(t *testing.T) {
	manager := &recordingRolePolicyManager{}
	svc := roleSyncFixture(t, manager)
	handler := NewRoleProjectionOutboxHandler(svc.UOW.(appuow.UnitOfWork), manager)

	err := handler.Handle(context.Background(), &platformoutbox.OutboxItem{Payload: []byte(`{`)})
	if !platformoutbox.IsPermanent(err) {
		t.Fatalf("error = %v, want permanent", err)
	}
	if len(manager.calls) != 0 {
		t.Fatalf("SyncUserRoles calls = %d, want 0", len(manager.calls))
	}
}

func TestEnqueueRoleProjection_UUIDFailureRollsBackBinding(t *testing.T) {
	manager := &recordingRolePolicyManager{}
	svc := roleSyncFixture(t, manager)
	svc.UUID = svcFakeUUIDErr{}

	err := svc.ReplaceUserRoleBindings(context.Background(), "org-1", "user-1", []ReplaceUserRoleBindingCommand{{RoleID: "role-1"}})
	if code := apperrors.FromError(err).Code; code != apperrors.CodeInternal {
		t.Fatalf("error code = %s, want internal", code)
	}
}

func TestDeleteUser_EnqueuesDeletedRoleProjection(t *testing.T) {
	manager := &recordingRolePolicyManager{err: apperrors.NewInternal("policy store unavailable")}
	svc := roleSyncFixture(t, manager)
	uow := svc.UOW.(*svcTestUnitOfWork)
	outbox := roleSyncOutbox(&svc)
	uow.users.getByIDForOrganizationFn = func(context.Context, string, string) (*userdomain.User, error) {
		return &userdomain.User{ID: "user-1", OrganizationID: "org-1", Username: "approver"}, nil
	}

	if err := svc.DeleteUser(context.Background(), DeleteUserCommand{OrganizationID: "org-1", ID: "user-1"}); err != nil {
		t.Fatalf("DeleteUser() must succeed after commit despite projection failure: %v", err)
	}
	event := requireSingleRoleProjection(t, outbox, true)
	var payload roleProjectionPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if payload.Username != "approver" || payload.OrgSlug != "built-in" {
		t.Fatalf("deletion subject = %+v", payload)
	}
}
