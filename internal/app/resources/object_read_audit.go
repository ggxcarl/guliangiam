package resources

import (
	"context"
	"strings"

	domainrecords "github.com/guliangiam/guliangiam/internal/domain/records"
	domain "github.com/guliangiam/guliangiam/internal/domain/resources"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// ResourceSensitiveReadAction is registered in contracts/registries/events.yaml.
const ResourceSensitiveReadAction = "resources.sensitive_read"

// ObjectReadAudit contains trusted request context supplied by transport. It
// deliberately has no field for object bytes, URL query or client-selected
// organization: the target organization and resource come from the authorized
// descriptor, while actor/request metadata come from the session and middleware.
type ObjectReadAudit struct {
	ActorID     string
	IP          string
	UserAgent   string
	Surface     string
	RequestID   string
	TraceID     string
	Method      string
	Grant       string
	CrossTenant bool
}

// RecordSensitiveObjectRead writes an append-only audit record before object
// bytes are returned. It returns nil without writing for non-sensitive tags.
// Audit failure fails closed so a sensitive read cannot silently lack its trail.
func (s Service) RecordSensitiveObjectRead(ctx context.Context, descriptor *ObjectDescriptor, audit ObjectReadAudit) error {
	if descriptor == nil || descriptor.Resource == nil || !domain.IsSensitiveReadTag(descriptor.Resource.Tag) {
		return nil
	}
	records := s.AuditRecords
	if records == nil {
		return apperrors.NewInternal("resource audit repository is not configured")
	}
	if s.UUID == nil || s.Clock == nil {
		return apperrors.NewInternal("resource audit identity/time dependencies are not configured")
	}
	id, err := s.UUID.NewString()
	if err != nil {
		return apperrors.WrapInternal(err, "generate resource read audit id")
	}
	now := s.Clock.Now().UTC()
	record := &domainrecords.Record{
		ID:             id,
		OrganizationID: descriptor.Resource.OrganizationID,
		ActorID:        strings.TrimSpace(audit.ActorID),
		Action:         ResourceSensitiveReadAction,
		ResourceType:   "resource",
		ResourceID:     descriptor.Resource.ID,
		IP:             audit.IP,
		UserAgent:      audit.UserAgent,
		Surface:        domainrecords.NormalizeSurface(audit.Surface),
		RequestID:      audit.RequestID,
		TraceID:        audit.TraceID,
		Metadata: map[string]any{
			"tag":         descriptor.Resource.Tag,
			"grant":       audit.Grant,
			"method":      strings.ToUpper(audit.Method),
			"crossTenant": audit.CrossTenant,
		},
		CreatedAt: now,
	}
	if err := records.Create(ctx, record); err != nil {
		return apperrors.WrapInternal(err, "record sensitive object read")
	}
	return nil
}
