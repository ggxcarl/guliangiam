package users

import (
	"context"
	"errors"
	"testing"
	"time"

	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func selfProfileErrorCode(err error) apperrors.Code {
	var appErr *apperrors.Error
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return ""
}

// selfProfileTestUser is the stored aggregate the merge tests overlay onto.
// Contact values are synthetic; their verified flags must survive every edit.
func selfProfileTestUser() *userdomain.User {
	return &userdomain.User{
		ID:             "user-1",
		OrganizationID: "org-1",
		Username:       "member",
		Revision:       3,
		Profile: userdomain.UserProfile{
			UserID:        "user-1",
			DisplayName:   "Old Name",
			FirstName:     "Old",
			LastName:      "Name",
			Bio:           "keep me",
			Location:      "Keep City",
			Email:         "member@example.com",
			EmailVerified: true,
			Phone:         "+8613800000000",
			PhoneVerified: true,
			Affiliation:   "Old Org",
			Properties: map[string]any{
				"affiliation": "Old Org",
				"homepage":    "https://old.example.com",
				"education":   "bachelor",
				"language":    "zh-CN",
				"idCardFront": "https://cdn.example.com/front.png",
				"custom":      "keep",
			},
		},
	}
}

func strPtr(value string) *string { return &value }

// selfProfileHarness wires the service with capture fakes for the profile
// write, the user write and the audit/outbox pair.
type selfProfileHarness struct {
	svc          Service
	savedUser    *userdomain.User
	savedProfile *userdomain.UserProfile
	records      *fakeRecordsRepo
	outbox       *captureOutbox
}

func newSelfProfileHarness(user *userdomain.User, getErr error) *selfProfileHarness {
	h := &selfProfileHarness{records: &fakeRecordsRepo{}, outbox: &captureOutbox{}}
	userRepo := &svcMockUserRepo{
		getByIDForOrganizationFn: func(_ context.Context, id, organizationID string) (*userdomain.User, error) {
			if getErr != nil {
				return nil, getErr
			}
			if id != user.ID || organizationID != user.OrganizationID {
				return nil, apperrors.NewNotFound("user not found")
			}
			return user, nil
		},
		updateForOrganizationFn: func(_ context.Context, saved *userdomain.User, _ string) error {
			h.savedUser = saved
			return nil
		},
		updateProfileFn: func(_ context.Context, profile *userdomain.UserProfile) error {
			h.savedProfile = profile
			return nil
		},
	}
	h.svc = Service{
		Clock: svcFakeClock{fixedTime: time.Date(2026, 11, 9, 10, 0, 0, 0, time.UTC)},
		UOW: &customAttributeTestUnitOfWork{
			svcTestUnitOfWork: &svcTestUnitOfWork{users: userRepo, records: h.records},
			outbox:            h.outbox,
		},
	}
	return h
}

// TestUpdateSelfProfile_MergesOnlySuppliedFields: nil pointers keep the stored
// values; email/phone and their verified flags are never touched.
func TestUpdateSelfProfile_MergesOnlySuppliedFields(t *testing.T) {
	h := newSelfProfileHarness(selfProfileTestUser(), nil)

	err := h.svc.UpdateSelfProfile(context.Background(), UpdateSelfProfileCommand{
		OrganizationID: "org-1",
		UserID:         "user-1",
		DisplayName:    strPtr("New Name"),
		Bio:            strPtr("new bio"),
	})
	if err != nil {
		t.Fatalf("UpdateSelfProfile() error = %v", err)
	}
	if h.savedProfile == nil {
		t.Fatal("UpdateProfile was not called")
	}
	p := h.savedProfile
	if p.DisplayName != "New Name" || p.Bio != "new bio" {
		t.Fatalf("supplied fields not applied: %+v", p)
	}
	if p.FirstName != "Old" || p.LastName != "Name" || p.Location != "Keep City" {
		t.Fatalf("untouched fields were wiped: %+v", p)
	}
	if p.Email != "member@example.com" || !p.EmailVerified {
		t.Fatalf("email/verification must stay untouched: %+v", p)
	}
	if p.Phone != "+8613800000000" || !p.PhoneVerified {
		t.Fatalf("phone/verification must stay untouched: %+v", p)
	}
	if p.Properties["homepage"] != "https://old.example.com" || p.Properties["custom"] != "keep" {
		t.Fatalf("stored properties were wiped: %+v", p.Properties)
	}
	if p.Affiliation != "Old Org" {
		t.Fatalf("affiliation must survive an unrelated edit: %q", p.Affiliation)
	}
}

func TestUpdateSelfProfile_PreservesLegacyCountryCodeOnlyWhenOmitted(t *testing.T) {
	newLegacyHarness := func() *selfProfileHarness {
		user := selfProfileTestUser()
		user.Profile.CountryCode = "+86"
		return newSelfProfileHarness(user, nil)
	}

	t.Run("omitted country code does not block other edits", func(t *testing.T) {
		h := newLegacyHarness()
		err := h.svc.UpdateSelfProfile(context.Background(), UpdateSelfProfileCommand{
			OrganizationID: "org-1", UserID: "user-1", DisplayName: strPtr("New Name"),
		})
		if err != nil {
			t.Fatalf("unrelated edit rejected by legacy country code: %v", err)
		}
		if h.savedProfile == nil || h.savedProfile.CountryCode != "+86" {
			t.Fatalf("legacy country code was not preserved: %+v", h.savedProfile)
		}
	})

	t.Run("explicit empty country code is still validated", func(t *testing.T) {
		h := newLegacyHarness()
		err := h.svc.UpdateSelfProfile(context.Background(), UpdateSelfProfileCommand{
			OrganizationID: "org-1", UserID: "user-1", CountryCode: strPtr(""),
		})
		// Empty is the documented clear value and must pass; invalid non-empty
		// values remain rejected below.
		if err != nil {
			t.Fatalf("explicit empty country code should clear: %v", err)
		}
		if h.savedProfile == nil || h.savedProfile.CountryCode != "" {
			t.Fatalf("explicit empty was not applied: %+v", h.savedProfile)
		}
	})

	t.Run("explicit invalid country code is rejected", func(t *testing.T) {
		h := newLegacyHarness()
		err := h.svc.UpdateSelfProfile(context.Background(), UpdateSelfProfileCommand{
			OrganizationID: "org-1", UserID: "user-1", CountryCode: strPtr("+86"),
		})
		if err == nil {
			t.Fatal("explicit invalid country code must remain rejected")
		}
		if h.savedProfile != nil {
			t.Fatal("validation failure must not write profile")
		}
	})
}

// TestUpdateSelfProfile_PropertiesMergeAndDelete: overlay keys win, explicit
// empty string / null delete the key, folded fields follow pointer semantics.
func TestUpdateSelfProfile_PropertiesMergeAndDelete(t *testing.T) {
	h := newSelfProfileHarness(selfProfileTestUser(), nil)

	err := h.svc.UpdateSelfProfile(context.Background(), UpdateSelfProfileCommand{
		OrganizationID: "org-1",
		UserID:         "user-1",
		Title:          strPtr("Engineer"),
		Language:       strPtr(""), // explicit empty deletes the stored language
		IDCardFront:    strPtr(""), // explicit empty deletes the stored image key
		Affiliation:    strPtr("New Org"),
		Properties: map[string]any{
			"homepage":  "",       // delete
			"custom":    nil,      // null deletes
			"extra":     "kept",   // new key
			"education": "master", // overlay wins
		},
	})
	if err != nil {
		t.Fatalf("UpdateSelfProfile() error = %v", err)
	}
	props := h.savedProfile.Properties
	for _, deleted := range []string{"homepage", "language", "idCardFront", "custom"} {
		if _, ok := props[deleted]; ok {
			t.Fatalf("key %q must be deleted, got %+v", deleted, props)
		}
	}
	if props["extra"] != "kept" || props["education"] != "master" || props["title"] != "Engineer" {
		t.Fatalf("merged properties wrong: %+v", props)
	}
	if props["affiliation"] != "New Org" || h.savedProfile.Affiliation != "New Org" {
		t.Fatalf("affiliation column must follow the merged key: %+v", props)
	}
}

// TestUpdateSelfProfile_AffiliationDeleteClearsColumn: deleting the folded key
// also clears the derived column (与管理员 PUT 同口径).
func TestUpdateSelfProfile_AffiliationDeleteClearsColumn(t *testing.T) {
	h := newSelfProfileHarness(selfProfileTestUser(), nil)

	err := h.svc.UpdateSelfProfile(context.Background(), UpdateSelfProfileCommand{
		OrganizationID: "org-1",
		UserID:         "user-1",
		Affiliation:    strPtr(""),
	})
	if err != nil {
		t.Fatalf("UpdateSelfProfile() error = %v", err)
	}
	if _, ok := h.savedProfile.Properties["affiliation"]; ok {
		t.Fatalf("affiliation key must be deleted: %+v", h.savedProfile.Properties)
	}
	if h.savedProfile.Affiliation != "" {
		t.Fatalf("affiliation column must be cleared, got %q", h.savedProfile.Affiliation)
	}
}

// TestUpdateSelfProfile_CrossTenantRejected: the scoped lookup fails and no
// write happens.
func TestUpdateSelfProfile_CrossTenantRejected(t *testing.T) {
	h := newSelfProfileHarness(selfProfileTestUser(), nil)

	err := h.svc.UpdateSelfProfile(context.Background(), UpdateSelfProfileCommand{
		OrganizationID: "org-foreign",
		UserID:         "user-1",
		DisplayName:    strPtr("x"),
	})
	if selfProfileErrorCode(err) != apperrors.CodeNotFound {
		t.Fatalf("expected NotFound, got %v", err)
	}
	if h.savedProfile != nil || h.savedUser != nil {
		t.Fatal("cross-tenant request must not write")
	}
	if len(h.records.created) != 0 {
		t.Fatal("cross-tenant request must not audit a write")
	}
}

// TestUpdateSelfProfile_RevisionAndTimestamp: revision increments and
// UpdatedAt comes from the injected clock.
func TestUpdateSelfProfile_RevisionAndTimestamp(t *testing.T) {
	h := newSelfProfileHarness(selfProfileTestUser(), nil)

	err := h.svc.UpdateSelfProfile(context.Background(), UpdateSelfProfileCommand{
		OrganizationID: "org-1",
		UserID:         "user-1",
		DisplayName:    strPtr("New Name"),
	})
	if err != nil {
		t.Fatalf("UpdateSelfProfile() error = %v", err)
	}
	if h.savedUser == nil {
		t.Fatal("UpdateForOrganization was not called")
	}
	if h.savedUser.Revision != 4 {
		t.Fatalf("revision = %d, want 4", h.savedUser.Revision)
	}
	if !h.savedUser.UpdatedAt.Equal(time.Date(2026, 11, 9, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("UpdatedAt = %v, want the injected clock value", h.savedUser.UpdatedAt)
	}
}

// TestUpdateSelfProfile_AuditSelfServiceMarker: one user.updated audit whose
// outbox payload carries only the selfService marker — never PII plaintext.
func TestUpdateSelfProfile_AuditSelfServiceMarker(t *testing.T) {
	h := newSelfProfileHarness(selfProfileTestUser(), nil)

	err := h.svc.UpdateSelfProfile(context.Background(), UpdateSelfProfileCommand{
		OrganizationID: "org-1",
		UserID:         "user-1",
		RealName:       strPtr("Synthetic Test Name"),
		IDCard:         strPtr("TEST-DOC-0001"),
	})
	if err != nil {
		t.Fatalf("UpdateSelfProfile() error = %v", err)
	}
	if len(h.records.created) != 1 {
		t.Fatalf("audit rows = %d, want 1", len(h.records.created))
	}
	record := h.records.created[0]
	if record.Action != "user.updated" || record.ResourceID != "user-1" || record.ActorID != "user-1" {
		t.Fatalf("audit record wrong: %+v", record)
	}
	if len(h.outbox.events) != 1 {
		t.Fatalf("outbox events = %d, want 1", len(h.outbox.events))
	}
	event := h.outbox.events[0]
	if event.EventType != "user.updated" {
		t.Fatalf("outbox event type = %q, want user.updated", event.EventType)
	}
	payload := decodePayload(t, event)
	if payload["selfService"] != true {
		t.Fatalf("audit payload must mark selfService: %v", payload)
	}
	for _, forbidden := range []string{"realName", "idCard", "email", "phone", "properties", "displayName"} {
		if _, ok := payload[forbidden]; ok {
			t.Fatalf("audit payload must not contain PII key %q: %v", forbidden, payload)
		}
	}
}

// TestUpdateSelfProfile_ValidationNotRelaxed: the merged profile is validated
// with the admin command's strictness (homepage must be an absolute URL).
func TestUpdateSelfProfile_ValidationNotRelaxed(t *testing.T) {
	h := newSelfProfileHarness(selfProfileTestUser(), nil)

	err := h.svc.UpdateSelfProfile(context.Background(), UpdateSelfProfileCommand{
		OrganizationID: "org-1",
		UserID:         "user-1",
		Homepage:       strPtr("not-a-url"),
	})
	if err == nil {
		t.Fatal("invalid homepage must be rejected")
	}
	if h.savedProfile != nil {
		t.Fatal("invalid merge must not write")
	}
}

// TestUpdateSelfProfile_RequiresOrganization: an empty tenant fails fast before
// any repository work.
func TestUpdateSelfProfile_RequiresOrganization(t *testing.T) {
	h := newSelfProfileHarness(selfProfileTestUser(), nil)

	err := h.svc.UpdateSelfProfile(context.Background(), UpdateSelfProfileCommand{
		UserID:      "user-1",
		DisplayName: strPtr("x"),
	})
	if selfProfileErrorCode(err) != apperrors.CodeInvalidArgument {
		t.Fatalf("expected InvalidArgument, got %v", err)
	}
	if h.savedProfile != nil {
		t.Fatal("missing tenant must not write")
	}
}

// setAccountItems overrides the organization fake returned inside the self
// profile transaction so tests can exercise server-side accountItems policy.
func (h *selfProfileHarness) setAccountItems(t *testing.T, items ...orgdomain.AccountItem) {
	t.Helper()
	uow, ok := h.svc.UOW.(*customAttributeTestUnitOfWork)
	if !ok {
		t.Fatalf("test UOW is %T, want *customAttributeTestUnitOfWork", h.svc.UOW)
	}
	uow.svcTestUnitOfWork.organizations = &svcMockOrgRepo{
		getByIDFn: func(_ context.Context, id string) (*orgdomain.Organization, error) {
			return &orgdomain.Organization{
				ID:       id,
				Settings: orgdomain.OrganizationSettings{AccountItems: items},
			}, nil
		},
	}
}

func selfProfileErrorMeta(t *testing.T, err error) map[string]any {
	t.Helper()
	var appErr *apperrors.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("error is not *apperrors.Error: %v", err)
	}
	return appErr.Meta
}

// TestUpdateSelfProfile_AccountItemImmutableBlocksChange: ModifyRule=Immutable
// must be enforced on the server, not only by disabling the browser input.
func TestUpdateSelfProfile_AccountItemImmutableBlocksChange(t *testing.T) {
	h := newSelfProfileHarness(selfProfileTestUser(), nil)
	h.setAccountItems(t, orgdomain.AccountItem{Name: "Education", ModifyRule: "Immutable"})

	err := h.svc.UpdateSelfProfile(context.Background(), UpdateSelfProfileCommand{
		OrganizationID: "org-1", UserID: "user-1", Education: strPtr("graduate"),
	})
	if selfProfileErrorCode(err) != apperrors.CodeForbidden {
		t.Fatalf("expected Forbidden for Immutable change, got %v", err)
	}
	if h.savedProfile != nil {
		t.Fatal("Immutable field change must not write")
	}
}

// TestUpdateSelfProfile_AccountItemAdminBlocksSelf: the self-service endpoint
// always acts as viewerRole=self, so ModifyRule=Admin rejects effective edits.
func TestUpdateSelfProfile_AccountItemAdminBlocksSelf(t *testing.T) {
	h := newSelfProfileHarness(selfProfileTestUser(), nil)
	h.setAccountItems(t, orgdomain.AccountItem{Name: "Display name", ModifyRule: "Admin"})

	err := h.svc.UpdateSelfProfile(context.Background(), UpdateSelfProfileCommand{
		OrganizationID: "org-1", UserID: "user-1", DisplayName: strPtr("Hijacked Name"),
	})
	if selfProfileErrorCode(err) != apperrors.CodeForbidden {
		t.Fatalf("expected Forbidden for Admin-only change by self, got %v", err)
	}
	if h.savedProfile != nil {
		t.Fatal("Admin-only field change must not write")
	}
}

// TestUpdateSelfProfile_AccountItemUnchangedEchoAllowed: the account form echoes
// disabled fields with their stored values on every save. An unchanged echo is
// not a modification and must stay allowed (no false 403 / form lockout).
func TestUpdateSelfProfile_AccountItemUnchangedEchoAllowed(t *testing.T) {
	h := newSelfProfileHarness(selfProfileTestUser(), nil)
	h.setAccountItems(t, orgdomain.AccountItem{Name: "Education", ModifyRule: "Immutable"})

	err := h.svc.UpdateSelfProfile(context.Background(), UpdateSelfProfileCommand{
		OrganizationID: "org-1", UserID: "user-1", Education: strPtr("bachelor"),
	})
	if err != nil {
		t.Fatalf("unchanged echo of an Immutable field must be allowed: %v", err)
	}
	if h.savedProfile == nil || h.savedProfile.Properties["education"] != "bachelor" {
		t.Fatalf("stored value must survive unchanged echo: %+v", h.savedProfile)
	}
}

// TestUpdateSelfProfile_AccountItemRegexEnforced: organization regex must
// validate changed values server-side for both folded properties and columns.
func TestUpdateSelfProfile_AccountItemRegexEnforced(t *testing.T) {
	t.Run("folded property rejects non-matching value", func(t *testing.T) {
		h := newSelfProfileHarness(selfProfileTestUser(), nil)
		h.setAccountItems(t, orgdomain.AccountItem{
			Name: "Education", ModifyRule: "Self", Regex: `^[A-Z0-9]{2,12}$`,
		})
		err := h.svc.UpdateSelfProfile(context.Background(), UpdateSelfProfileCommand{
			OrganizationID: "org-1", UserID: "user-1", Education: strPtr("lowercase-bad"),
		})
		if selfProfileErrorCode(err) != apperrors.CodeUnprocessableEntity {
			t.Fatalf("expected UnprocessableEntity, got %v", err)
		}
		if meta := selfProfileErrorMeta(t, err); meta["field"] != "education" {
			t.Fatalf("error meta.field = %v, want education (meta=%v)", meta["field"], meta)
		}
		if h.savedProfile != nil {
			t.Fatal("regex violation must not write")
		}
	})

	t.Run("column rejects non-matching value", func(t *testing.T) {
		h := newSelfProfileHarness(selfProfileTestUser(), nil)
		h.setAccountItems(t, orgdomain.AccountItem{
			Name: "Display name", ModifyRule: "Self", Regex: `^[A-Z ]{2,20}$`,
		})
		err := h.svc.UpdateSelfProfile(context.Background(), UpdateSelfProfileCommand{
			OrganizationID: "org-1", UserID: "user-1", DisplayName: strPtr("has digits 1"),
		})
		if selfProfileErrorCode(err) != apperrors.CodeUnprocessableEntity {
			t.Fatalf("expected UnprocessableEntity, got %v", err)
		}
		if meta := selfProfileErrorMeta(t, err); meta["field"] != "displayName" {
			t.Fatalf("error meta.field = %v, want displayName", meta["field"])
		}
	})

	t.Run("matching value allowed", func(t *testing.T) {
		h := newSelfProfileHarness(selfProfileTestUser(), nil)
		h.setAccountItems(t, orgdomain.AccountItem{
			Name: "Education", ModifyRule: "Self", Regex: `^[A-Z0-9]{2,12}$`,
		})
		err := h.svc.UpdateSelfProfile(context.Background(), UpdateSelfProfileCommand{
			OrganizationID: "org-1", UserID: "user-1", Education: strPtr("UI010"),
		})
		if err != nil {
			t.Fatalf("matching value must be allowed: %v", err)
		}
		if h.savedProfile.Properties["education"] != "UI010" {
			t.Fatalf("education not persisted: %+v", h.savedProfile.Properties)
		}
	})

	t.Run("empty clear skips regex", func(t *testing.T) {
		h := newSelfProfileHarness(selfProfileTestUser(), nil)
		h.setAccountItems(t, orgdomain.AccountItem{
			Name: "Education", ModifyRule: "Self", Regex: `^[A-Z0-9]{2,12}$`,
		})
		err := h.svc.UpdateSelfProfile(context.Background(), UpdateSelfProfileCommand{
			OrganizationID: "org-1", UserID: "user-1", Education: strPtr(""),
		})
		if err != nil {
			t.Fatalf("explicit clear must bypass content regex: %v", err)
		}
		if _, ok := h.savedProfile.Properties["education"]; ok {
			t.Fatalf("empty value must delete the folded key: %+v", h.savedProfile.Properties)
		}
	})
}

// TestUpdateSelfProfile_AccountItemPropertiesMapCovered: folded fields can also
// arrive through the generic properties map; that alternate vector must obey
// the same modify/regex policy (no bypass via properties.education).
func TestUpdateSelfProfile_AccountItemPropertiesMapCovered(t *testing.T) {
	t.Run("immutable via properties map blocked", func(t *testing.T) {
		h := newSelfProfileHarness(selfProfileTestUser(), nil)
		h.setAccountItems(t, orgdomain.AccountItem{Name: "Education", ModifyRule: "Immutable"})

		err := h.svc.UpdateSelfProfile(context.Background(), UpdateSelfProfileCommand{
			OrganizationID: "org-1", UserID: "user-1",
			Properties: map[string]any{"education": "map-bypass"},
		})
		if selfProfileErrorCode(err) != apperrors.CodeForbidden {
			t.Fatalf("expected Forbidden for properties-map bypass, got %v", err)
		}
		if h.savedProfile != nil {
			t.Fatal("blocked properties-map change must not write")
		}
	})

	t.Run("regex via properties map enforced", func(t *testing.T) {
		h := newSelfProfileHarness(selfProfileTestUser(), nil)
		h.setAccountItems(t, orgdomain.AccountItem{
			Name: "Education", ModifyRule: "Self", Regex: `^[A-Z]+$`,
		})
		err := h.svc.UpdateSelfProfile(context.Background(), UpdateSelfProfileCommand{
			OrganizationID: "org-1", UserID: "user-1",
			Properties: map[string]any{"education": "lower"},
		})
		if selfProfileErrorCode(err) != apperrors.CodeUnprocessableEntity {
			t.Fatalf("expected UnprocessableEntity for properties-map regex bypass, got %v", err)
		}
	})
}

// TestUpdateSelfProfile_AccountItemLegacyAliasesAndUnknownRule: historical
// camelCase/lowercase item names still resolve, and an unrecognized non-empty
// modify rule fails closed for an effective change.
func TestUpdateSelfProfile_AccountItemLegacyAliasesAndUnknownRule(t *testing.T) {
	t.Run("lowercase legacy name resolves", func(t *testing.T) {
		h := newSelfProfileHarness(selfProfileTestUser(), nil)
		h.setAccountItems(t, orgdomain.AccountItem{Name: "education", ModifyRule: "Immutable"})

		err := h.svc.UpdateSelfProfile(context.Background(), UpdateSelfProfileCommand{
			OrganizationID: "org-1", UserID: "user-1", Education: strPtr("x"),
		})
		if selfProfileErrorCode(err) != apperrors.CodeForbidden {
			t.Fatalf("lowercase legacy item name must still enforce, got %v", err)
		}
	})

	t.Run("None rule fails closed on change", func(t *testing.T) {
		h := newSelfProfileHarness(selfProfileTestUser(), nil)
		h.setAccountItems(t, orgdomain.AccountItem{Name: "Education", ModifyRule: "None"})

		err := h.svc.UpdateSelfProfile(context.Background(), UpdateSelfProfileCommand{
			OrganizationID: "org-1", UserID: "user-1", Education: strPtr("x"),
		})
		if selfProfileErrorCode(err) != apperrors.CodeForbidden {
			t.Fatalf("unrecognized restrictive rule should fail closed, got %v", err)
		}

		// An unchanged echo remains a no-op even under fail-closed semantics.
		h2 := newSelfProfileHarness(selfProfileTestUser(), nil)
		h2.setAccountItems(t, orgdomain.AccountItem{Name: "Education", ModifyRule: "None"})
		if err := h2.svc.UpdateSelfProfile(context.Background(), UpdateSelfProfileCommand{
			OrganizationID: "org-1", UserID: "user-1", Education: strPtr("bachelor"),
		}); err != nil {
			t.Fatalf("unchanged echo should be allowed: %v", err)
		}
	})
}
