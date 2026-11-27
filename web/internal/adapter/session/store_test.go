package session

import (
	"context"
	"testing"
	"time"

	"github.com/SaaS/YouTube/web/internal/domain/entity"
)

func TestStoreRoundTrip(t *testing.T) {
	s, err := New("test-key", time.Hour)
	if err != nil { t.Fatal(err) }
	id, err := s.Create(context.Background(), entity.Session{AccessToken: "a", User: entity.User{ID: "u1"}})
	if err != nil { t.Fatal(err) }
	got, err := s.Get(context.Background(), id)
	if err != nil { t.Fatal(err) }
	if got.AccessToken != "a" || got.User.ID != "u1" { t.Fatalf("got=%+v", got) }
}

func TestStoreExpired(t *testing.T) {
	s, err := New("test-key", time.Millisecond)
	if err != nil { t.Fatal(err) }
	id, err := s.Create(context.Background(), entity.Session{AccessToken: "a"})
	if err != nil { t.Fatal(err) }
	time.Sleep(2 * time.Millisecond)
	if _, err := s.Get(context.Background(), id); err == nil { t.Fatal("expected error") }
}
