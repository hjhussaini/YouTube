package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/SaaS/YouTube/web/internal/app"
	"github.com/SaaS/YouTube/web/internal/domain/entity"
)

type fakeGateway struct{ resp entity.Response }
func (f *fakeGateway) Handle(context.Context, entity.Request) (entity.Response, error) { return f.resp, nil }
type fakeSessions struct{ sess entity.Session; ok bool; id string }
func (f *fakeSessions) Create(context.Context, entity.Session) (string, error) { f.id="sid"; f.ok=true; return "sid", nil }
func (f *fakeSessions) Get(context.Context, string) (entity.Session, error) { if !f.ok { return entity.Session{}, entity.ErrUnauthorized }; return f.sess, nil }
func (f *fakeSessions) Save(context.Context, string, entity.Session) error { return nil }
func (f *fakeSessions) Delete(context.Context, string) error { f.ok=false; return nil }

func TestLoginSetsCookieAndNoTokens(t *testing.T) {
	gw := &fakeGateway{resp: entity.Response{Status: entity.StatusCompleted, AccessToken: "secret", RefreshToken: "r", User: entity.User{ID: "u1", Username: "alice"}}}
	srv := New(app.New(gw, &fakeSessions{}), t.TempDir(), false, nil)
	body := bytes.NewBufferString(`{"username":"alice","password":"pw"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", body)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 200 { t.Fatalf("code=%d body=%s", w.Code, w.Body.String()) }
	if len(w.Result().Cookies()) == 0 { t.Fatal("expected cookie") }
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil { t.Fatal(err) }
	if _, ok := resp["access_token"]; ok { t.Fatal("token leaked") }
	if _, ok := resp["refresh_token"]; ok { t.Fatal("refresh leaked") }
}

func TestStatusUnauthorized(t *testing.T) {
	srv := New(app.New(&fakeGateway{}, &fakeSessions{}), t.TempDir(), false, nil)
	req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 401 { t.Fatalf("code=%d", w.Code) }
}
