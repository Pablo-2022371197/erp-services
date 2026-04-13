package middleware

import (
	"context"
	"database/sql"
	"net/http"
	"strings"

	"users/internal/auth"
	"users/internal/httpx"
)

type contextKey string

const claimsContextKey contextKey = "authClaims"

func ClaimsFromContext(ctx context.Context) (*auth.Claims, bool) {
	claims, ok := ctx.Value(claimsContextKey).(*auth.Claims)
	if !ok || claims == nil {
		return nil, false
	}

	return claims, true
}

func RequireAuth(db *sql.DB, secret, issuer, audience string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := extractAccessToken(r)
		if token == "" {
			httpx.WriteJSON(w, http.StatusUnauthorized, 5001, []map[string]string{{"message": "token no proporcionado"}})
			return
		}

		claims, err := auth.ValidateAccessToken(secret, issuer, audience, token)
		if err != nil {
			httpx.WriteJSON(w, http.StatusUnauthorized, 5002, []map[string]string{{"message": "token invalido o expirado"}})
			return
		}

		revoked, err := isTokenRevoked(r.Context(), db, claims.ID)
		if err != nil {
			httpx.WriteJSON(w, http.StatusInternalServerError, 1099, []map[string]string{{"message": "no se pudo validar estado del token"}})
			return
		}
		if revoked {
			httpx.WriteJSON(w, http.StatusUnauthorized, 5002, []map[string]string{{"message": "token invalido o expirado"}})
			return
		}

		next(w, r.WithContext(context.WithValue(r.Context(), claimsContextKey, claims)))
	}
}

func RequirePermission(db *sql.DB, secret, issuer, audience string, requiredPermissions []string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := extractAccessToken(r)
		if token == "" {
			httpx.WriteJSON(w, http.StatusUnauthorized, 5001, []map[string]string{{"message": "token no proporcionado"}})
			return
		}

		claims, err := auth.ValidateAccessToken(secret, issuer, audience, token)
		if err != nil {
			httpx.WriteJSON(w, http.StatusUnauthorized, 5002, []map[string]string{{"message": "token invalido o expirado"}})
			return
		}

		revoked, err := isTokenRevoked(r.Context(), db, claims.ID)
		if err != nil {
			httpx.WriteJSON(w, http.StatusInternalServerError, 1099, []map[string]string{{"message": "no se pudo validar estado del token"}})
			return
		}
		if revoked {
			httpx.WriteJSON(w, http.StatusUnauthorized, 5002, []map[string]string{{"message": "token invalido o expirado"}})
			return
		}

		permissionCodes, err := loadPermissionCodesByUserID(r.Context(), db, claims.UserID)
		if err != nil {
			httpx.WriteJSON(w, http.StatusInternalServerError, 1099, []map[string]string{{"message": "no se pudieron validar permisos"}})
			return
		}

		if !hasAnyPermission(permissionCodes, requiredPermissions) {
			httpx.WriteJSON(w, http.StatusForbidden, 5003, []map[string]string{{"message": "permisos insuficientes"}})
			return
		}

		next(w, r.WithContext(context.WithValue(r.Context(), claimsContextKey, claims)))
	}
}

func extractAccessToken(r *http.Request) string {
	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
	if authHeader != "" {
		const bearerPrefix = "Bearer "
		if strings.HasPrefix(authHeader, bearerPrefix) {
			token := strings.TrimSpace(strings.TrimPrefix(authHeader, bearerPrefix))
			if token != "" {
				return token
			}
		}
	}

	cookie, err := r.Cookie("access_token")
	if err == nil && strings.TrimSpace(cookie.Value) != "" {
		return strings.TrimSpace(cookie.Value)
	}

	return ""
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

func loadPermissionCodesByUserID(ctx context.Context, db *sql.DB, userID string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT p.code
		FROM users u
		JOIN permissions p ON p.id = ANY(u.permission_ids)
		WHERE u.id = $1::uuid
		ORDER BY p.code
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	permissions := make([]string, 0, 8)
	for rows.Next() {
		var code string
		if scanErr := rows.Scan(&code); scanErr != nil {
			return nil, scanErr
		}
		permissions = append(permissions, code)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return permissions, nil
}

func isTokenRevoked(ctx context.Context, db *sql.DB, jti string) (bool, error) {
	if strings.TrimSpace(jti) == "" {
		return true, nil
	}

	var exists bool
	err := db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM auth_revoked_tokens
			WHERE jti = $1
			  AND expires_at > NOW()
		)
	`, jti).Scan(&exists)
	if err != nil {
		return false, err
	}

	return exists, nil
}
