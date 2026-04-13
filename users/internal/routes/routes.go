package routes

import (
	"net/http"
	"strings"

	"users/internal/config"
	"users/internal/handlers"
	"users/internal/httpx"
	"users/internal/middleware"
)

var routePermissions = map[string][]string{
	"GET /users":                   {"users_view"},
	"GET /users/:id":               {"users_view"},
	"PATCH /users/:id":             {"user_edit", "users_admin"},
	"PATCH /users/me":              {"user_edit", "user_edit_profile"},
	"POST /users":                  {"user_add"},
	"POST /users/add-user":         {"user_add"},
	"PATCH /users/:id/permissions": {"users_edit"},
}

func BuildMux(h *handlers.Handler, cfg config.Config) *http.ServeMux {
	mux := http.NewServeMux()
	db := h.DB()

	registerHandler := httpx.MethodGuard(http.MethodPost, h.HandleRegister)
	loginHandler := httpx.MethodGuard(http.MethodPost, h.HandleLogin)
	refreshHandler := httpx.MethodGuard(http.MethodPost, h.HandleRefreshToken)
	logoutHandler := httpx.MethodGuard(http.MethodPost, h.HandleLogout)
	forgotPasswordHandler := httpx.MethodGuard(http.MethodPost, h.HandleForgotPassword)
	resetPasswordHandler := httpx.MethodGuard(http.MethodPost, h.HandleResetPassword)
	meGetHandler := httpx.MethodGuard(http.MethodGet, middleware.RequireAuth(db, cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTAudience, h.HandleMe))
	mePatchHandler := httpx.MethodGuard(http.MethodPatch, middleware.RequirePermission(db, cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTAudience, routePermissions["PATCH /users/me"], h.HandlePatchMe))
	usersGetHandler := httpx.MethodGuard(http.MethodGet, middleware.RequirePermission(db, cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTAudience, routePermissions["GET /users"], h.HandleGetUsers))
	usersPostHandler := httpx.MethodGuard(http.MethodPost, middleware.RequirePermission(db, cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTAudience, routePermissions["POST /users"], h.HandleCreateUser))
	usersCollectionHandler := func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			usersGetHandler(w, r)
		case http.MethodPost:
			usersPostHandler(w, r)
		default:
			httpx.WriteJSON(w, http.StatusMethodNotAllowed, 1010, []map[string]string{{"message": "Metodo no permitido"}})
		}
	}
	userByIDGetHandler := httpx.MethodGuard(http.MethodGet, middleware.RequirePermission(db, cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTAudience, routePermissions["GET /users/:id"], h.HandleGetUserByID))
	userByIDPatchHandler := httpx.MethodGuard(http.MethodPatch, middleware.RequirePermission(db, cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTAudience, routePermissions["PATCH /users/:id"], h.HandlePatchUserByID))
	userByIDHandler := func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			userByIDGetHandler(w, r)
		case http.MethodPatch:
			userByIDPatchHandler(w, r)
		default:
			httpx.WriteJSON(w, http.StatusMethodNotAllowed, 1010, []map[string]string{{"message": "Metodo no permitido"}})
		}
	}
	userPermissionsPatchHandler := httpx.MethodGuard(http.MethodPatch, middleware.RequirePermission(db, cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTAudience, routePermissions["PATCH /users/:id/permissions"], h.HandlePatchUserPermissions))
	apiV1CompatibilityHandler := func(w http.ResponseWriter, r *http.Request) {
		trimmed := strings.TrimPrefix(r.URL.Path, "/api/v1/")
		if trimmed == "" || trimmed == r.URL.Path {
			httpx.WriteJSON(w, http.StatusNotFound, 1011, []map[string]string{{"message": "Ruta no encontrada"}})
			return
		}

		segments := strings.Split(strings.Trim(trimmed, "/"), "/")
		switch {
		case len(segments) == 1 && segments[0] != "":
			userByIDHandler(w, r)
		case len(segments) == 2 && segments[1] == "permissions":
			userPermissionsPatchHandler(w, r)
		default:
			httpx.WriteJSON(w, http.StatusNotFound, 1011, []map[string]string{{"message": "Ruta no encontrada"}})
		}
	}
	meHandler := func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			meGetHandler(w, r)
		case http.MethodPatch:
			mePatchHandler(w, r)
		default:
			httpx.WriteJSON(w, http.StatusMethodNotAllowed, 1010, []map[string]string{{"message": "Metodo no permitido"}})
		}
	}
	addUserHandler := httpx.MethodGuard(
		http.MethodPost,
		middleware.RequirePermission(db, cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTAudience, routePermissions["POST /users/add-user"], h.HandleAddUser),
	)

	mux.HandleFunc("/api/v1/register", httpx.MethodGuard(http.MethodPost, h.HandleRegister))
	mux.HandleFunc("/api/v1/login", httpx.MethodGuard(http.MethodPost, h.HandleLogin))
	mux.HandleFunc("/api/v1/forgot-password", forgotPasswordHandler)
	mux.HandleFunc("/api/v1/reset-password", resetPasswordHandler)
	mux.HandleFunc("/api/v1/refresh", httpx.MethodGuard(http.MethodPost, h.HandleRefreshToken))
	mux.HandleFunc("/api/v1/logout", httpx.MethodGuard(http.MethodPost, h.HandleLogout))
	mux.HandleFunc("/api/v1/me", meHandler)
	mux.HandleFunc("/api/v1", usersCollectionHandler)
	mux.HandleFunc("/api/v1/", apiV1CompatibilityHandler)
	mux.HandleFunc("/api/v1/users", usersCollectionHandler)
	mux.HandleFunc("/api/v1/users/{id}", userByIDHandler)
	mux.HandleFunc("/api/v1/users/{id}/permissions", userPermissionsPatchHandler)
	mux.HandleFunc("/api/v1/add-user", addUserHandler)

	mux.HandleFunc("/users/register", registerHandler)
	mux.HandleFunc("/users/login", loginHandler)
	mux.HandleFunc("/users/forgot-password", forgotPasswordHandler)
	mux.HandleFunc("/users/reset-password", resetPasswordHandler)
	mux.HandleFunc("/users/refresh", refreshHandler)
	mux.HandleFunc("/users/logout", logoutHandler)
	mux.HandleFunc("/users/me", meHandler)
	mux.HandleFunc("/users", usersCollectionHandler)
	mux.HandleFunc("/users/{id}", userByIDHandler)
	mux.HandleFunc("/users/{id}/permissions", userPermissionsPatchHandler)
	mux.HandleFunc("/users/add-user", addUserHandler)

	return mux
}
