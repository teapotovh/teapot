package store

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMemCreateAndGetMailbox(t *testing.T) {
	t.Parallel()

	store := NewMem()

	inbox, err := store.CreateMailbox(t.Context(), "alice", "inbox")
	require.NoError(t, err)
	assert.Equal(t, InboxName, inbox.Name)
	assert.Equal(t, "alice", inbox.Owner)
	assert.NotEqual(t, uuid.Nil(), inbox.ID)
	assert.NotZero(t, inbox.UIDValidity)
	assert.EqualValues(t, 1, inbox.UIDNext)

	got, err := store.GetMailbox(t.Context(), "alice", InboxName)
	require.NoError(t, err)
	assert.Equal(t, *inbox, *got)

	_, err = store.CreateMailbox(t.Context(), "alice", InboxName)
	require.ErrorIs(t, err, ErrMailboxAlreadyExists)
}

func TestMemGetMailboxNotFound(t *testing.T) {
	t.Parallel()

	store := NewMem()

	_, err := store.GetMailbox(t.Context(), "alice", InboxName)
	require.ErrorIs(t, err, ErrMailboxNotFound)
}

func TestMemAppend(t *testing.T) {
	t.Parallel()

	store := NewMem()
	inbox, err := store.CreateMailbox(t.Context(), "alice", InboxName)
	require.NoError(t, err)

	first, err := store.Append(t.Context(), inbox.ID, []byte("first"), []string{`\Seen`}, time.Time{})
	require.NoError(t, err)
	assert.EqualValues(t, 1, first.UID)
	assert.Equal(t, []string{`\Seen`}, first.Flags)

	second, err := store.Append(t.Context(), inbox.ID, []byte("second"), nil, time.Time{})
	require.NoError(t, err)
	assert.EqualValues(t, 2, second.UID)

	box, ok := store.byID[inbox.ID]
	require.True(t, ok)
	assert.EqualValues(t, 3, box.mailbox.UIDNext)
	require.Len(t, box.messages, 2)
	assert.Equal(t, []byte("first"), box.messages[1].body)
}

func TestMemAppendMissingMailbox(t *testing.T) {
	t.Parallel()

	store := NewMem()

	_, err := store.Append(context.Background(), uuid.New(), []byte("message"), nil, time.Time{})
	require.ErrorIs(t, err, ErrMailboxNotFound)
}

func TestMemAppendNormalizesFlags(t *testing.T) {
	t.Parallel()

	store := NewMem()
	inbox, err := store.CreateMailbox(t.Context(), "alice", InboxName)
	require.NoError(t, err)

	message, err := store.Append(
		t.Context(),
		inbox.ID,
		[]byte("message"),
		[]string{`\Seen`, `\Recent`, `\Seen`, ""},
		time.Time{},
	)
	require.NoError(t, err)
	assert.Equal(t, []string{`\Seen`}, message.Flags)
}
