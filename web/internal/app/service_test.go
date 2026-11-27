package app

import (
	"context"
	"testing"

	"github.com/SaaS/YouTube/web/internal/domain/entity"
)

type fakeGateway struct{ resp entity.Response; err error; last entity.Request }

func (f *fakeGateway) Handle(_ context.Context, req entity.Request) (entity.Response, error) { f.last=req; return f.resp, f.err }

type fakeSessions struct{ store map[string]entity.Session; next string }

func (f *fakeSessions) Create(_ context.Context, s entity.Session) (string, error) { if f.store==nil { f.store=map[string]entity.Session{} }; id:=f.next; if id=="" { id="sess-1" }; f.store[id]=s; return id,nil }
func (f *fakeSessions) Get(_ context.Context, id string) (entity.Session, error) { s,ok:=f.store[id]; if !ok { return entity.Session{}, entity.ErrUnauthorized }; return s,nil }
func (f *fakeSessions) Save(_ context.Context, id string, s entity.Session) error { if f.store==nil { f.store=map[string]entity.Session{} }; f.store[id]=s; return nil }
func (f *fakeSessions) Delete(_ context.Context, id string) error { delete(f.store,id); return nil }

func TestLoginSuccessCreatesSession(t *testing.T) {
	gw := &fakeGateway{resp: entity.Response{Status: entity.StatusCompleted, AccessToken: "a", RefreshToken: "r", UserID: "u1", User: entity.User{ID: "u1", Username: "alice"}}}
	sessions := &fakeSessions{}
	svc := New(gw, sessions)
	resp, sid, err := svc.Login(context.Background(), "alice", "pw")
	if err != nil || sid == "" { t.Fatalf("login err=%v sid=%q", err, sid) }
	if resp.Status != entity.StatusCompleted { t.Fatalf("status=%s", resp.Status) }
	if resp.AccessToken != "" || resp.RefreshToken != "" { t.Fatalf("tokens leaked: %+v", resp) }
	if sessions.store[sid].AccessToken != "a" { t.Fatalf("session not stored") }
}

func TestLoginFailureGeneric(t *testing.T) {
	gw := &fakeGateway{resp: entity.Response{Status: entity.StatusError, Error: "bad"}}
	svc := New(gw, &fakeSessions{})
	resp, sid, _ := svc.Login(context.Background(), "alice", "bad")
	if sid != "" || resp.Status != entity.StatusAuthRequired { t.Fatalf("resp=%+v sid=%q", resp, sid) }
	if resp.Message != "Unable to sign in. Check your credentials and try again." { t.Fatalf("message=%q", resp.Message) }
}

func TestChatRequiresSession(t *testing.T) {
	svc := New(&fakeGateway{}, &fakeSessions{})
	resp, _ := svc.Chat(context.Background(), "missing", "hello", nil)
	if resp.Status != entity.StatusAuthRequired { t.Fatalf("status=%s", resp.Status) }
}
