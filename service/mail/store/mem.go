package store

import (
	"context"
	"fmt"
	"sync"
	"time"
	"uuid"

	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/lib/run"
)

type memMailbox struct {
	mailbox  Mailbox
	messages map[uint32]*memMessage
}

type memMessage struct {
	message Message
	body    []byte
}

// Mem is an in-memory Store.
type Mem struct {
	mu      sync.RWMutex
	byID    map[uuid.UUID]*memMailbox
	byName  map[string]*memMailbox
	metrics metrics
}

func NewMem() *Mem {
	m := &Mem{
		byID:   map[uuid.UUID]*memMailbox{},
		byName: map[string]*memMailbox{},
	}
	m.metrics.initMetrics("mem")

	return m
}

func mailboxKey(owner, name string) string {
	return owner + "\x00" + CanonicalMailboxName(name)
}

func cloneMailbox(mailbox Mailbox) Mailbox {
	return mailbox
}

func cloneMessage(message Message) Message {
	message.Flags = append([]string(nil), message.Flags...)
	message.Digest = append([]byte(nil), message.Digest...)

	return message
}

func (m *Mem) GetMailbox(_ context.Context, owner, name string) (*Mailbox, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	box, ok := m.byName[mailboxKey(owner, name)]
	if !ok {
		return nil, ErrMailboxNotFound
	}

	mailbox := cloneMailbox(box.mailbox)

	return &mailbox, nil
}

func (m *Mem) CreateMailbox(_ context.Context, owner, name string) (*Mailbox, error) {
	name = CanonicalMailboxName(name)
	if !validMailboxName(name) {
		return nil, fmt.Errorf("%w: %q", ErrInvalidMailboxName, name)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	key := mailboxKey(owner, name)
	if _, ok := m.byName[key]; ok {
		return nil, ErrMailboxAlreadyExists
	}

	id := uuid.New()

	box := &memMailbox{
		mailbox: Mailbox{
			ID:          id,
			Owner:       owner,
			Name:        name,
			UIDValidity: randomUIDValidity(),
			UIDNext:     1,
			CreatedAt:   time.Now().UTC(),
		},
		messages: map[uint32]*memMessage{},
	}

	m.byID[id] = box
	m.byName[key] = box
	mailbox := cloneMailbox(box.mailbox)

	return &mailbox, nil
}

func (m *Mem) Append(
	_ context.Context,
	mailboxID uuid.UUID,
	data []byte,
	flags []string,
	internalDate time.Time,
) (*Message, error) {
	start := time.Now()

	m.mu.Lock()
	defer m.mu.Unlock()

	box, ok := m.byID[mailboxID]
	if !ok {
		m.metrics.observeAppend("error", time.Since(start))

		return nil, ErrMailboxNotFound
	}

	if internalDate.IsZero() {
		internalDate = time.Now().UTC()
	}

	uid := box.mailbox.UIDNext
	box.mailbox.UIDNext++

	digest := digestBytes(data)
	message := &memMessage{
		message: Message{
			MailboxID:    mailboxID,
			UID:          uid,
			Flags:        normalizeFlags(flags),
			InternalDate: internalDate.UTC(),
			Size:         int64(len(data)),
			Digest:       digest,
		},
		body: append([]byte(nil), data...),
	}
	box.messages[uid] = message
	result := cloneMessage(message.message)

	m.metrics.observeAppend("success", time.Since(start))

	return &result, nil
}

func (m *Mem) Run(step run.Step) error {
	step.Notify()
	<-step.Context().Done()

	return nil
}

var (
	_ Store                         = (*Mem)(nil)
	_ run.Runnable                  = (*Mem)(nil)
	_ observability.Metrics         = (*Mem)(nil)
	_ observability.ReadinessChecks = (*Mem)(nil)
)
