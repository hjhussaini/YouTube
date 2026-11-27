package password_test

import (
	"context"
	"strings"
	"testing"

	"github.com/SaaS/YouTube/auth-server/internal/adapter/password"
)

func TestHashAndVerify(t *testing.T) {
	hasher := password.New(8192, 1, 1)
	hash, err := hasher.Hash(context.Background(), "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("unexpected hash format: %s", hash)
	}
	if err := hasher.Verify(context.Background(), hash, "correct horse battery staple"); err != nil {
		t.Fatalf("verify valid password: %v", err)
	}
	if err := hasher.Verify(context.Background(), hash, "wrong"); err == nil {
		t.Fatal("expected wrong password to fail")
	}
}
