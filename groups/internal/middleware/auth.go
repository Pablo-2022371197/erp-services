package middleware

import (
	"context"
	"log"
	"net/http"
	"strings"

	"groups/internal/auth"
	"groups/internal/httpx"
)

type contextKey string

const claimsContextKey contextKey = "authClaims"

func RequireAuth(secret string, issuersRaw string, audiencesRaw string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := authenticateRequest(w, r, secret, issuersRaw, audiencesRaw)
		if !ok {
			return
		}

		next(w, withClaimsContext(r, claims))
	}
}

func RequirePermission(secret string, issuersRaw string, audiencesRaw string, requiredPermissions []string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := authenticateRequest(w, r, secret, issuersRaw, audiencesRaw)
		if !ok {
			return
		}

		if strings.EqualFold(strings.TrimSpace(claims.Role), "admin") {
			next(w, withClaimsContext(r, claims))
			return
		}

		if !hasAnyPermission(claims.PermissionCodes, requiredPermissions) {
			correlationID := getCorrelationID(r)
			log.Printf("[groups-auth] cid=%s path=%s decision=deny reason=permisos_insuficientes", correlationID, r.URL.Path)
			httpx.WriteJSON(w, http.StatusForbidden, 5003, []map[string]string{{"message": "permisos insuficientes"}})
			return
		}

		next(w, withClaimsContext(r, claims))
	}
}

func GetClaimsFromContext(ctx context.Context) (*auth.Claims, bool) {
	if ctx == nil {
		return nil, false
	}

	claims, ok := ctx.Value(claimsContextKey).(*auth.Claims)
	if !ok || claims == nil {
		return nil, false
	}

	return claims, true
}

func authenticateRequest(w http.ResponseWriter, r *http.Request, secret string, issuersRaw string, audiencesRaw string) (*auth.Claims, bool) {
	token, source := extractAccessToken(r)
	correlationID := getCorrelationID(r)

	if token == "" {
		log.Printf("[groups-auth] cid=%s path=%s source=%s decision=reject reason=token_ausente", correlationID, r.URL.Path, source)
		httpx.WriteJSON(w, http.StatusUnauthorized, 5002, []map[string]string{{"message": "token ausente en Authorization y cookie access_token"}})
		return nil, false
	}

	allowedIssuers := parseCSV(issuersRaw)
	allowedAudiences := parseCSV(audiencesRaw)

	claims, err := auth.ValidateAccessTokenWithPolicy(secret, allowedIssuers, allowedAudiences, token)
	if err != nil {
		reason := classifyAuthError(err)
		log.Printf("[groups-auth] cid=%s path=%s source=%s decision=reject reason=%s", correlationID, r.URL.Path, source, reason)
		httpx.WriteJSON(w, http.StatusUnauthorized, 5002, []map[string]string{{"message": "token invalido: " + reason}})
		return nil, false
	}

	log.Printf("[groups-auth] cid=%s path=%s source=%s decision=allow", correlationID, r.URL.Path, source)
	return claims, true
}

func withClaimsContext(r *http.Request, claims *auth.Claims) *http.Request {
	ctx := context.WithValue(r.Context(), claimsContextKey, claims)
	return r.WithContext(ctx)
}

func extractAccessToken(r *http.Request) (string, string) {
	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
	if authHeader != "" {
		const bearerPrefix = "Bearer "
		if strings.HasPrefix(authHeader, bearerPrefix) {
			token := strings.TrimSpace(strings.TrimPrefix(authHeader, bearerPrefix))
			if token != "" {
				return token, "header"
			}
		}
	}

	cookie, err := r.Cookie("access_token")
	if err == nil && strings.TrimSpace(cookie.Value) != "" {
		return strings.TrimSpace(cookie.Value), "cookie"
	}

	return "", "none"
}

func hasAnyPermission(userPermissions []string, requiredPermissions []string) bool {
	if len(requiredPermissions) == 0 {
		return true
	}

	permissionSet := make(map[string]struct{}, len(userPermissions))
	for _, permission := range userPermissions {
		permissionSet[strings.ToLower(strings.TrimSpace(permission))] = struct{}{}
	}

	for _, required := range requiredPermissions {
		if _, ok := permissionSet[strings.ToLower(strings.TrimSpace(required))]; ok {
			return true
		}
	}

	return false
}

func parseCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	values := make([]string, 0, len(parts))
	for _, part := range parts {
		value := strings.TrimSpace(part)
		if value == "" {
			continue
		}
		values = append(values, value)
	}
	return values
}

func classifyAuthError(err error) string {
	message := strings.ToLower(strings.TrimSpace(err.Error()))
	switch {
	case strings.Contains(message, "expir"):
		return "expirado"
	case strings.Contains(message, "firma"):
		return "firma_invalida"
	case strings.Contains(message, "issuer"):
		return "issuer_mismatch"
	case strings.Contains(message, "audience"):
		return "audience_mismatch"
	case strings.Contains(message, "identidad") || strings.Contains(message, "sub") || strings.Contains(message, "user_id"):
		return "claim_identidad_faltante"
	default:
		return "token_invalido"
	}
}

func getCorrelationID(r *http.Request) string {
	value := strings.TrimSpace(r.Header.Get("X-Correlation-ID"))
	if value == "" {
		return "n/a"
	}
	return value
}
