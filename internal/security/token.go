package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Erreurs de vérification de jeton.
var (
	ErrInvalidToken = errors.New("jeton invalide")
	ErrExpiredToken = errors.New("jeton expiré")
)

// Claims est le contenu signé d'un jeton de session.
type Claims struct {
	UserID    int64  `json:"uid"`
	Role      string `json:"role"`
	ExpiresAt int64  `json:"exp"` // timestamp Unix (secondes)
}

// TokenSigner signe et vérifie des jetons de session sans état côté serveur.
//
// Format : base64url(JSON des claims) + "." + base64url(HMAC-SHA256(payload)).
// Toute modification du payload invalide la signature ; seul le serveur, qui
// connaît le secret, peut produire un jeton valide.
type TokenSigner struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

// NewTokenSigner crée un signataire. Le secret doit faire au moins 16 octets.
func NewTokenSigner(secret string, ttl time.Duration) (*TokenSigner, error) {
	if len(secret) < 16 {
		return nil, errors.New("security: le secret des jetons doit faire au moins 16 caractères")
	}
	return &TokenSigner{secret: []byte(secret), ttl: ttl, now: time.Now}, nil
}

var b64 = base64.RawURLEncoding

// Sign produit un jeton pour un utilisateur et renvoie sa date d'expiration.
func (s *TokenSigner) Sign(userID int64, role string) (string, time.Time, error) {
	exp := s.now().Add(s.ttl)
	payload, err := json.Marshal(Claims{UserID: userID, Role: role, ExpiresAt: exp.Unix()})
	if err != nil {
		return "", time.Time{}, fmt.Errorf("security: encodage du jeton impossible: %w", err)
	}
	p := b64.EncodeToString(payload)
	return p + "." + b64.EncodeToString(s.mac(p)), exp, nil
}

// Verify vérifie la signature puis l'expiration et renvoie les claims.
func (s *TokenSigner) Verify(token string) (Claims, error) {
	p, sig, ok := strings.Cut(token, ".")
	if !ok || p == "" || sig == "" {
		return Claims{}, ErrInvalidToken
	}
	got, err := b64.DecodeString(sig)
	if err != nil || !hmac.Equal(got, s.mac(p)) { // comparaison en temps constant
		return Claims{}, ErrInvalidToken
	}
	raw, err := b64.DecodeString(p)
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	var c Claims
	if err := json.Unmarshal(raw, &c); err != nil || c.UserID <= 0 {
		return Claims{}, ErrInvalidToken
	}
	if s.now().Unix() >= c.ExpiresAt {
		return Claims{}, ErrExpiredToken
	}
	return c, nil
}

func (s *TokenSigner) mac(payload string) []byte {
	h := hmac.New(sha256.New, s.secret)
	h.Write([]byte(payload))
	return h.Sum(nil)
}
