package token_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"strings"
	"testing"
	"time"

	"github.com/SaaS/YouTube/auth-server/internal/adapter/token"
	"github.com/SaaS/YouTube/auth-server/internal/domain/entity"
)

func TestIssueVerifyAndRejectTamperedToken(t *testing.T) {
	privatePEM, publicPEM := keyPair(t)
	manager, err := token.New(privatePEM, publicPEM, "kid-1", entity.Issuer, entity.Audience, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	user := entity.User{ID: "user-1", Username: "alice", Role: entity.RoleUser}
	access, expiresIn, err := manager.IssueAccess(context.Background(), user, "jti-1")
	if err != nil {
		t.Fatal(err)
	}
	if access == "" || expiresIn <= 0 {
		t.Fatal("token was not issued")
	}
	claims, err := manager.VerifyAccess(context.Background(), access)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != user.ID || claims.JTI != "jti-1" || claims.Issuer != entity.Issuer {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	parts := strings.Split(access, ".")
	parts[1] = strings.Repeat("A", len(parts[1]))
	if _, err := manager.VerifyAccess(context.Background(), strings.Join(parts, ".")); err == nil {
		t.Fatal("expected tampered token to fail verification")
	}
}

func TestRefreshTokensAreRandomAndHashed(t *testing.T) {
	privatePEM, _ := keyPair(t)
	manager, err := token.New(privatePEM, "", "kid-1", entity.Issuer, entity.Audience, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	first, err := manager.NewRefresh(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	second, err := manager.NewRefresh(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("refresh tokens must be unique")
	}
	if manager.HashRefresh(first) == first || manager.HashRefresh(first) == manager.HashRefresh(second) {
		t.Fatal("refresh hashes must be one-way and unique")
	}
}

func keyPair(t *testing.T) (string, string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	privatePEM := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	publicDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	publicPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER}))
	return privatePEM, publicPEM
}
