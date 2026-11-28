// Package auth : hachage des mots de passe, jetons JWT (HS256) et jetons de rafraîchissement.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// Rôles applicatifs
const (
	RoleAdmin          = "ADMIN"
	RoleDirection      = "DIRECTION"
	RoleMagasinier     = "MAGASINIER"
	RoleChefProduction = "CHEF_PRODUCTION"
	RoleTransit        = "TRANSIT"
)

var AllRoles = []string{RoleAdmin, RoleDirection, RoleMagasinier, RoleChefProduction, RoleTransit}

func ValidRole(r string) bool {
	for _, x := range AllRoles {
		if x == r {
			return true
		}
	}
	return false
}

const MinPasswordLen = 8

func HashPassword(pw string) (string, error) {
	if len(pw) < MinPasswordLen {
		return "", fmt.Errorf("le mot de passe doit contenir au moins %d caractères", MinPasswordLen)
	}
	b, err := bcrypt.GenerateFromPassword([]byte(pw), 12)
	return string(b), err
}

func CheckPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// Claims portées par le jeton d'accès.
type Claims struct {
	Role     string `json:"role"`
	Username string `json:"username"`
	jwt.RegisteredClaims
}

type Issuer struct {
	Secret []byte
	TTL    time.Duration
}

func (i Issuer) Issue(userID int64, username, role string) (string, time.Time, error) {
	exp := time.Now().Add(i.TTL)
	c := Claims{
		Role:     role,
		Username: username,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(userID, 10),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(exp),
			Issuer:    "textile-erp",
		},
	}
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(i.Secret)
	return s, exp, err
}

func (i Issuer) Parse(token string) (int64, *Claims, error) {
	c := &Claims{}
	_, err := jwt.ParseWithClaims(token, c, func(t *jwt.Token) (any, error) {
		return i.Secret, nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("textile-erp"))
	if err != nil {
		return 0, nil, err
	}
	id, err := strconv.ParseInt(c.Subject, 10, 64)
	if err != nil {
		return 0, nil, errors.New("sujet invalide")
	}
	return id, c, nil
}

// NewRefreshToken renvoie un jeton opaque et son empreinte SHA-256 (seule l'empreinte est stockée).
func NewRefreshToken() (token, hash string, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	hash = HashToken(token)
	return
}

func HashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}
