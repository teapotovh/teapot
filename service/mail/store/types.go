package store

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"strings"
	"time"
	"uuid"
)

const (
	// DefaultDelimiter is the IMAP hierarchy delimiter.
	DefaultDelimiter = '/'

	// InboxName is the canonical name of the INBOX mailbox.
	InboxName = "INBOX"

	// ChannelMailChanges is the notification channel for mailbox changes.
	ChannelMailChanges = "mail_changes"
)

var (
	// ErrInvalidBackend is returned when the configured store type is unknown.
	ErrInvalidBackend = errors.New("invalid backend")

	// ErrNotFound is returned when an object does not exist.
	ErrNotFound = errors.New("not found")

	// ErrMailboxNotFound is returned when a mailbox does not exist.
	ErrMailboxNotFound = errors.New("mailbox not found")

	// ErrMailboxAlreadyExists is returned when a mailbox already exists.
	ErrMailboxAlreadyExists = errors.New("mailbox already exists")

	// ErrInvalidMailboxName is returned when a mailbox name is not valid.
	ErrInvalidMailboxName = errors.New("invalid mailbox name")

	// ErrInvalidMessage is returned when a message payload is not valid.
	ErrInvalidMessage = errors.New("invalid message")

	// ErrMissingETag is returned when S3 does not return an ETag.
	ErrMissingETag = errors.New("missing S3 ETag")

	// ErrPSQLPoolRequired is returned when no PostgreSQL pool is given.
	ErrPSQLPoolRequired = errors.New("psql pool is required")

	// ErrBlobRequired is returned when no blob store is given.
	ErrBlobRequired = errors.New("blob store is required")
)

// Mailbox describes a stored mailbox.
type Mailbox struct {
	ID          uuid.UUID
	Owner       string
	Name        string
	UIDValidity uint32
	UIDNext     uint32
	CreatedAt   time.Time
}

// Message describes a stored message.
type Message struct {
	MailboxID    uuid.UUID
	UID          uint32
	Flags        []string
	InternalDate time.Time
	Size         int64
	Digest       []byte
}

func CanonicalMailboxName(name string) string {
	name = strings.TrimSpace(name)
	if strings.EqualFold(name, InboxName) {
		return InboxName
	}

	return name
}

func validMailboxName(name string) bool {
	name = CanonicalMailboxName(name)
	if name == "" {
		return false
	}

	if strings.HasPrefix(name, string(DefaultDelimiter)) ||
		strings.HasSuffix(name, string(DefaultDelimiter)) {
		return false
	}

	return !strings.Contains(name, string(DefaultDelimiter)+string(DefaultDelimiter))
}

func normalizeFlags(flags []string) []string {
	seen := make(map[string]struct{}, len(flags))
	result := make([]string, 0, len(flags))

	for _, flag := range flags {
		flag = strings.TrimSpace(flag)
		if flag == "" || strings.EqualFold(flag, `\Recent`) {
			continue
		}

		key := strings.ToLower(flag)
		if _, ok := seen[key]; ok {
			continue
		}

		seen[key] = struct{}{}

		result = append(result, flag)
	}

	return result
}

func randomUIDValidity() uint32 {
	var buf [4]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return 1
	}

	value := binary.BigEndian.Uint32(buf[:])
	if value == 0 {
		return 1
	}

	return value
}
