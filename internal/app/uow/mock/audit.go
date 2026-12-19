package mock

import (
	"context"
	"reflect"
	"sync"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	domainrecords "github.com/guliangiam/guliangiam/internal/domain/records"
	"go.uber.org/mock/gomock"
)

type auditSink struct {
	mu      sync.Mutex
	created []any
	err     error
}

func (s *auditSink) append(value any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.created = append(s.created, value)
	return s.err
}

func (s *auditSink) snapshot() []any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]any(nil), s.created...)
}

func (s *auditSink) setError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.err = err
}

// SetErrorForTest makes subsequent writes fail. It is intended for fixtures
// that exercise audit/outbox failure propagation.
func (s *auditSink) SetErrorForTest(err error) { s.setError(err) }

type RecordingRecords struct {
	auditSink
	domainrecords.Repository
}

func (r *RecordingRecords) Create(_ context.Context, record *domainrecords.Record) error {
	return r.append(record)
}

func (r *RecordingRecords) Search(context.Context, domainrecords.SearchCriteria) ([]*domainrecords.Record, int64, error) {
	return nil, 0, nil
}

type RecordingOutbox struct {
	auditSink
	domainoutbox.Repository
}

func (r *RecordingOutbox) Enqueue(_ context.Context, event *domainoutbox.OutboxEvent) error {
	return r.append(event)
}

func (r *RecordingOutbox) EnqueueBatch(_ context.Context, events []*domainoutbox.OutboxEvent) error {
	for _, event := range events {
		if err := r.append(event); err != nil {
			return err
		}
	}
	return nil
}

// AuditUOW owns stable audit repositories for one test fixture. Its zero value
// is ready for use; callers must retain the owner by pointer once it is used.
// 不加锁：本类型被夹具值内嵌，sync.Mutex 会让每个访问器触发 copylocks；
// 惰性初始化只在单一所有者上使用，跨副本使用不受支持。
type AuditUOW struct {
	appuow.UnitOfWork
	records *RecordingRecords
	outbox  *RecordingOutbox
}

func (u *AuditUOW) Records() domainrecords.Repository { return u.RecordsOrNoop(nil) }
func (u *AuditUOW) Outbox() domainoutbox.Repository   { return u.OutboxOrNoop(nil) }

func (u *AuditUOW) RecordsOrNoop(repo domainrecords.Repository) domainrecords.Repository {
	if !nilRepository(repo) {
		return repo
	}
	return u.recordsFallback()
}

func (u *AuditUOW) OutboxOrNoop(repo domainoutbox.Repository) domainoutbox.Repository {
	if !nilRepository(repo) {
		return repo
	}
	return u.outboxFallback()
}

func (u *AuditUOW) recordsFallback() *RecordingRecords {
	if u.records == nil {
		u.records = &RecordingRecords{}
	}
	return u.records
}

func (u *AuditUOW) outboxFallback() *RecordingOutbox {
	if u.outbox == nil {
		u.outbox = &RecordingOutbox{}
	}
	return u.outbox
}

func (u *AuditUOW) AuditRecords() []*domainrecords.Record {
	values := u.recordsFallback().snapshot()
	records := make([]*domainrecords.Record, 0, len(values))
	for _, value := range values {
		records = append(records, value.(*domainrecords.Record))
	}
	return records
}
func (u *AuditUOW) AuditEvents() []*domainoutbox.OutboxEvent {
	values := u.outboxFallback().snapshot()
	events := make([]*domainoutbox.OutboxEvent, 0, len(values))
	for _, value := range values {
		events = append(events, value.(*domainoutbox.OutboxEvent))
	}
	return events
}
func (u *AuditUOW) SetAuditRecordsError(err error) { u.recordsFallback().setError(err) }
func (u *AuditUOW) SetAuditOutboxError(err error)  { u.outboxFallback().setError(err) }

type AuditUnitOfWork struct {
	*MockUnitOfWork
	AuditUOW
}

func (u *AuditUnitOfWork) Records() domainrecords.Repository { return u.AuditUOW.Records() }
func (u *AuditUnitOfWork) Outbox() domainoutbox.Repository   { return u.AuditUOW.Outbox() }

type AuditAuthUnitOfWork struct {
	*MockAuthUoW
	AuditUOW
}

func (u *AuditAuthUnitOfWork) Records() domainrecords.Repository { return u.AuditUOW.Records() }
func (u *AuditAuthUnitOfWork) Outbox() domainoutbox.Repository   { return u.AuditUOW.Outbox() }

func nilRepository(repo any) bool {
	if repo == nil {
		return true
	}
	value := reflect.ValueOf(repo)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}

func NewAuditUnitOfWork(ctrl *gomock.Controller) *AuditUnitOfWork {
	return &AuditUnitOfWork{
		MockUnitOfWork: NewMockUnitOfWork(ctrl),
	}
}

func NewAuditAuthUnitOfWork(ctrl *gomock.Controller) *AuditAuthUnitOfWork {
	return &AuditAuthUnitOfWork{
		MockAuthUoW: NewMockAuthUoW(ctrl),
	}
}
