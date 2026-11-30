package kontakte

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestParseSSHPublicKeys(t *testing.T) {
	t.Parallel()

	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	publicKey, err := ssh.NewPublicKey(privateKey.Public())
	if err != nil {
		t.Fatalf("new public key: %v", err)
	}

	key := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(publicKey)))

	keys, err := parseSSHPublicKeys([]string{key + " alice@one", key + " alice@two"})
	if err != nil {
		t.Fatalf("parseSSHPublicKeys: %v", err)
	}

	if len(keys) != 1 {
		t.Fatalf("parseSSHPublicKeys returned %d keys, want 1", len(keys))
	}

	if string(keys[0].Marshal()) != string(publicKey.Marshal()) {
		t.Errorf("parsed key does not match the input key")
	}
}

func TestParseSSHPublicKeysInvalid(t *testing.T) {
	t.Parallel()

	_, err := parseSSHPublicKeys([]string{"not a key"})
	if !errors.Is(err, ErrInvalidSSHPublicKey) {
		t.Fatalf("parseSSHPublicKeys error = %v, want %v", err, ErrInvalidSSHPublicKey)
	}
}
