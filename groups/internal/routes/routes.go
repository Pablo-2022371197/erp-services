package routes

import (
	"net/http"

	"groups/internal/config"
	"groups/internal/handlers"
	"groups/internal/httpx"
	"groups/internal/middleware"
)

func BuildMux(h *handlers.Handler, cfg config.Config) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc(
		"GET /api/v1/groups",
		httpx.MethodGuard(
			http.MethodGet,
			middleware.RequirePermission(cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTAudience, []string{"groups_view", "groups_admin"}, h.HandleGetGroupsWithMembers),
		),
	)
	mux.HandleFunc(
		"GET /api/v1/groups/{groupId}",
		httpx.MethodGuard(
			http.MethodGet,
			middleware.RequirePermission(cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTAudience, []string{"group_view", "groups_view", "groups_admin"}, h.HandleGetGroupByID),
		),
	)
	mux.HandleFunc(
		"GET /api/v1/groups/mine",
		httpx.MethodGuard(
			http.MethodGet,
			middleware.RequirePermission(cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTAudience, []string{"group_view", "groups_view", "groups_admin"}, h.HandleGetMyGroups),
		),
	)
	mux.HandleFunc(
		"POST /api/v1/groups/create",
		httpx.MethodGuard(
			http.MethodPost,
			middleware.RequirePermission(cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTAudience, []string{"groups_add", "groups_edit", "groups_admin"}, h.HandleCreateGroup),
		),
	)
	mux.HandleFunc(
		"POST /api/v1/groups/add-member",
		httpx.MethodGuard(
			http.MethodPost,
			middleware.RequirePermission(cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTAudience, []string{"group_add", "groups_edit", "groups_admin"}, h.HandleAddGroupMember),
		),
	)
	mux.HandleFunc(
		"PATCH /api/v1/groups/{groupId}",
		middleware.RequirePermission(cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTAudience, []string{"groups_edit"}, h.HandleUpdateGroup),
	)
	mux.HandleFunc(
		"DELETE /api/v1/groups/{groupId}",
		middleware.RequirePermission(cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTAudience, []string{"groups_delete", "groups_admin"}, h.HandleDeleteGroup),
	)
	return mux
}
