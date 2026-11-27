package token

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/SaaS/YouTube/auth-server/internal/domain/entity"
)

type Manager struct {
	privateKey *rsa.PrivateKey
	verifiers  map[string]*rsa.PublicKey
	keyID      string
	issuer     string
	audience   string
	ttl        time.Duration
	now        func() time.Time
}

func New(privatePEM, publicPEM, keyID, issuer, audience string, ttl time.Duration) (*Manager, error) {
	privateKey, err := parsePrivateKey(privatePEM)
	if err != nil {
		return nil, err
	}
	publicKey, err := parsePublicKey(publicPEM)
	if err != nil {
		if publicPEM != "" {
			return nil, err
		}
		publicKey = &privateKey.PublicKey
	}
	if keyID == "" {
		keyID = "auth-server-1"
	}
	if issuer == "" {
		issuer = entity.Issuer
	}
	if audience == "" {
		audience = entity.Audience
	}
	return &Manager{
		privateKey: privateKey,
		verifiers:  map[string]*rsa.PublicKey{keyID: publicKey},
		keyID:      keyID,
		issuer:     issuer,
		audience:   audience,
		ttl:        ttl,
		now:        time.Now,
	}, nil
}

func (m *Manager) AddVerificationKey(kid string, pemValue string) error {
	key, err := parsePublicKey(pemValue)
	if err != nil {
		return err
	}
	m.verifiers[strings.TrimSpace(kid)] = key
	return nil
}

func (m *Manager) IssueAccess(_ context.Context, user entity.User, jti string) (string, int64, error) {
	now := m.now()
	expiresAt := now.Add(m.ttl)
	header := map[string]string{"alg": "RS256", "typ": "JWT", "kid": m.keyID}
	claims := map[string]any{
		"sub":      user.ID,
		"username": user.Username,
		"role":     user.Role,
		"jti":      jti,
		"iss":      m.issuer,
		"aud":      m.audience,
		"iat":      now.Unix(),
		"exp":      expiresAt.Unix(),
	}
	encodedHeader, err := encodeSegment(header)
	if err != nil {
		return "", 0, err
	}
	encodedClaims, err := encodeSegment(claims)
	if err != nil {
		return "", 0, err
	}
	message := encodedHeader + "." + encodedClaims
	digest := sha256.Sum256([]byte(message))
	signature, err := rsa.SignPKCS1v15(rand.Reader, m.privateKey, crypto.SHA256, digest[:])
	if err != nil {
		return "", 0, err
	}
	return message + "." + base64.RawURLEncoding.EncodeToString(signature), int64(m.ttl / time.Second), nil
}

func (m *Manager) VerifyAccess(_ context.Context, tokenValue string) (entity.Claims, error) {
	parts := strings.Split(tokenValue, ".")
	if len(parts) != 3 {
		return entity.Claims{}, entity.ErrUnauthorized
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	headerJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || json.Unmarshal(headerJSON, &header) != nil {
		return entity.Claims{}, entity.ErrUnauthorized
	}
	if header.Alg != "RS256" {
		return entity.Claims{}, entity.ErrUnauthorized
	}
	key, ok := m.verifiers[header.Kid]
	if !ok {
		return entity.Claims{}, entity.ErrUnauthorized
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return entity.Claims{}, entity.ErrUnauthorized
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], signature); err != nil {
		return entity.Claims{}, entity.ErrUnauthorized
	}
	claimsJSON, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return entity.Claims{}, entity.ErrUnauthorized
	}
	var claims struct {
		Subject   string `json:"sub"`
		Username  string `json:"username"`
		Role      string `json:"role"`
		JTI       string `json:"jti"`
		Issuer    string `json:"iss"`
		Audience  string `json:"aud"`
		IssuedAt  int64  `json:"iat"`
		ExpiresAt int64  `json:"exp"`
	}
	if err := json.Unmarshal(claimsJSON, &claims); err != nil {
		return entity.Claims{}, entity.ErrUnauthorized
	}
	if claims.Issuer != m.issuer || claims.Audience != m.audience {
		return entity.Claims{}, entity.ErrUnauthorized
	}
	now := m.now()
	if claims.ExpiresAt <= now.Unix() || claims.IssuedAt > now.Unix()+60 {
		return entity.Claims{}, entity.ErrUnauthorized
	}
	return entity.Claims{
		Subject:   claims.Subject,
		Username:  claims.Username,
		Role:      claims.Role,
		JTI:       claims.JTI,
		Issuer:    claims.Issuer,
		Audience:  claims.Audience,
		IssuedAt:  time.Unix(claims.IssuedAt, 0),
		ExpiresAt: time.Unix(claims.ExpiresAt, 0),
	}, nil
}

func (m *Manager) NewRefresh(_ context.Context) (string, error) {
	buffer := make([]byte, 32)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
}

func (m *Manager) HashRefresh(tokenValue string) string {
	sum := sha256.Sum256([]byte(tokenValue))
	return hex.EncodeToString(sum[:])
}

func encodeSegment(value any) (string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
}

func parsePrivateKey(value string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(value))
	if block == nil {
		return nil, errors.New("invalid private key")
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse private key: %w", err)
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("private key is not RSA")
	}
	return key, nil
}

func parsePublicKey(value string) (*rsa.PublicKey, error) {
	block, _ := pem.Decode([]byte(value))
	if block == nil {
		return nil, errors.New("invalid public key")
	}
	if key, err := x509.ParsePKCS1PublicKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse public key: %w", err)
	}
	key, ok := parsed.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("public key is not RSA")
	}
	return key, nil
}
