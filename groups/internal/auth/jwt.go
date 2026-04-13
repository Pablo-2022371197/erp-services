package auth

import (
	"errors"
	"fmt"
	"strings"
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

func GenerateAccessToken(secret, issuer string, minutes int, userID, email, role string, permissions []string) (string, error) {
	return generateToken(secret, issuer, minutes, TokenTypeAccess, userID, email, role, permissions)
}

func GenerateRefreshToken(secret, issuer string, minutes int, userID, email, role string, permissions []string) (string, error) {
	return generateToken(secret, issuer, minutes, TokenTypeRefresh, userID, email, role, permissions)
}

func generateToken(secret, issuer string, minutes int, tokenType, userID, email, role string, permissions []string) (string, error) {
	now := time.Now()
	claims := Claims{
		TokenType:       tokenType,
		UserID:          userID,
		Email:           email,
		Role:            role,
		PermissionCodes: permissions,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   userID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Duration(minutes) * time.Minute)),
			ID:        buildTokenID(tokenType, userID, now),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

func ValidateAccessToken(secret string, tokenStr string) (*Claims, error) {
	return validateToken(secret, nil, nil, tokenStr, TokenTypeAccess)
}

func ValidateRefreshToken(secret string, tokenStr string) (*Claims, error) {
	return validateToken(secret, nil, nil, tokenStr, TokenTypeRefresh)
}

func ValidateAccessTokenWithPolicy(secret string, allowedIssuers []string, allowedAudiences []string, tokenStr string) (*Claims, error) {
	return validateToken(secret, allowedIssuers, allowedAudiences, tokenStr, TokenTypeAccess)
}

func ValidateRefreshTokenWithPolicy(secret string, allowedIssuers []string, allowedAudiences []string, tokenStr string) (*Claims, error) {
	return validateToken(secret, allowedIssuers, allowedAudiences, tokenStr, TokenTypeRefresh)
}

func validateToken(secret string, allowedIssuers []string, allowedAudiences []string, tokenStr string, expectedType string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, errors.New("metodo de firma invalido")
		}
		return []byte(secret), nil
	})
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, errors.New("token expirado")
		}
		if errors.Is(err, jwt.ErrTokenSignatureInvalid) {
			return nil, errors.New("firma JWT invalida")
		}
		return nil, err
	}
	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, errors.New("token invalido")
	}
	if claims.TokenType != expectedType {
		return nil, errors.New("tipo de token invalido")
	}
	if strings.TrimSpace(claims.Subject) == "" && strings.TrimSpace(claims.UserID) == "" {
		return nil, errors.New("claim de identidad faltante (sub/user_id)")
	}

	if len(allowedIssuers) > 0 && !matchAnyValue(claims.Issuer, allowedIssuers) {
		return nil, fmt.Errorf("issuer no permitido: %s", claims.Issuer)
	}

	if len(allowedAudiences) > 0 && !matchAnyAudience(claims.Audience, allowedAudiences) {
		return nil, fmt.Errorf("audience no permitido: %v", claims.Audience)
	}

	return claims, nil
}

func matchAnyValue(value string, allowed []string) bool {
	v := strings.TrimSpace(value)
	if v == "" {
		return false
	}
	for _, candidate := range allowed {
		if strings.EqualFold(v, strings.TrimSpace(candidate)) {
			return true
		}
	}
	return false
}

func matchAnyAudience(audience jwt.ClaimStrings, allowed []string) bool {
	for _, aud := range audience {
		for _, candidate := range allowed {
			if strings.EqualFold(strings.TrimSpace(aud), strings.TrimSpace(candidate)) {
				return true
			}
		}
	}
	return false
}

func buildTokenID(tokenType, userID string, now time.Time) string {
	return tokenType + ":" + userID + ":" + now.UTC().Format(time.RFC3339Nano)
}
