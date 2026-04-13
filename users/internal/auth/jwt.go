package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	TokenTypeAccess  = "access"
	TokenTypeRefresh = "refresh"
)

type Claims struct {
	TokenType       string   `json:"tokenType"`
	UserID          string   `json:"userId"`
	Email           string   `json:"email"`
	Role            string   `json:"role"`
	PermissionCodes []string `json:"permissionCodes"`
	jwt.RegisteredClaims
}

func GenerateAccessToken(secret, issuer, audience string, minutes int, userID, email, role string, permissions []string) (string, error) {
	return generateToken(secret, issuer, audience, minutes, TokenTypeAccess, userID, email, role, permissions)
}

func GenerateRefreshToken(secret, issuer, audience string, minutes int, userID, email, role string, permissions []string) (string, error) {
	return generateToken(secret, issuer, audience, minutes, TokenTypeRefresh, userID, email, role, permissions)
}

func generateToken(secret, issuer, audience string, minutes int, tokenType, userID, email, role string, permissions []string) (string, error) {
	now := time.Now()
	claims := Claims{
		TokenType:       tokenType,
		UserID:          userID,
		Email:           email,
		Role:            role,
		PermissionCodes: permissions,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Audience:  jwt.ClaimStrings{audience},
			Subject:   userID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Duration(minutes) * time.Minute)),
			ID:        buildTokenID(tokenType, userID, now),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

func ValidateAccessToken(secret, issuer, audience string, tokenStr string) (*Claims, error) {
	return validateToken(secret, issuer, audience, tokenStr, TokenTypeAccess)
}

func ValidateRefreshToken(secret, issuer, audience string, tokenStr string) (*Claims, error) {
	return validateToken(secret, issuer, audience, tokenStr, TokenTypeRefresh)
}

func validateToken(secret, issuer, audience string, tokenStr string, expectedType string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, errors.New("metodo de firma invalido")
		}
		return []byte(secret), nil
	}, jwt.WithIssuer(issuer), jwt.WithAudience(audience))
	if err != nil {
		return nil, err
	}
	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, errors.New("token invalido")
	}
	if claims.TokenType != expectedType {
		return nil, errors.New("tipo de token invalido")
	}
	if claims.ID == "" {
		return nil, errors.New("jti invalido")
	}
	if claims.Subject == "" {
		return nil, errors.New("sub invalido")
	}
	return claims, nil
}

func buildTokenID(tokenType, userID string, now time.Time) string {
	return tokenType + ":" + userID + ":" + now.UTC().Format(time.RFC3339Nano)
}
