package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"

	"users/internal/auth"
	"users/internal/config"
	"users/internal/httpx"
	"users/internal/middleware"
	"users/internal/register"
	"users/internal/usermanagement"

	"github.com/lib/pq"
)

const (
	opCodeOK              = 0
	opCodeEmailDuplicated = 1001
	opCodeValidation      = 1002
	opCodePayloadInvalid  = 1003
	opCodeForbidden       = 1004
	opCodeNotFound        = 1005
	opCodeInternal        = 1099
)

var defaultRegisterPermissions = []string{"users.read"}

var emailRegex = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

type Handler struct {
	db          *sql.DB
	cfg         config.Config
	registerSvc register.UseCase
	userSvc     usermanagement.UseCase
}

type loginPayload struct {
	Token           string   `json:"token"`
	Message         string   `json:"message"`
	PermissionCodes []string `json:"permissionCodes"`
}

type addUserRequest struct {
	Name            string   `json:"name"`
	Email           string   `json:"email"`
	Password        string   `json:"password"`
	Role            string   `json:"role"`
	Department      string   `json:"department"`
	Phone           string   `json:"phone"`
	JoinDate        string   `json:"joinDate"`
	Status          string   `json:"status"`
	Address         string   `json:"address"`
	City            string   `json:"city"`
	Country         string   `json:"country"`
	Bio             string   `json:"bio"`
	LinkedIn        string   `json:"linkedin"`
	Github          string   `json:"github"`
	PermissionCodes []string `json:"permissionCodes"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type mePayload struct {
	UserID          string   `json:"userId"`
	Name            string   `json:"name"`
	Email           string   `json:"email"`
	Role            string   `json:"role"`
	Department      string   `json:"department"`
	Phone           string   `json:"phone"`
	JoinDate        string   `json:"joinDate"`
	Status          string   `json:"status"`
	Address         string   `json:"address"`
	City            string   `json:"city"`
	Country         string   `json:"country"`
	Bio             string   `json:"bio"`
	LinkedIn        string   `json:"linkedin"`
	Github          string   `json:"github"`
	PermissionIDs   []string `json:"permissionIds"`
	PermissionCodes []string `json:"permissionCodes"`
}

type patchMeRequest struct {
	FullName   *string `json:"fullName"`
	Phone      *string `json:"phone"`
	Role       *string `json:"role"`
	Department *string `json:"department"`
	Status     *string `json:"status"`
	Address    *string `json:"address"`
	City       *string `json:"city"`
	Country    *string `json:"country"`
	Bio        *string `json:"bio"`
	LinkedIn   *string `json:"linkedin"`
	Github     *string `json:"github"`
}

type createUserAPIRequest struct {
	FullName    string   `json:"fullName"`
	Email       string   `json:"email"`
	Password    string   `json:"password"`
	Phone       string   `json:"phone"`
	Role        string   `json:"role"`
	Department  string   `json:"department"`
	Status      string   `json:"status"`
	Address     string   `json:"address"`
	City        string   `json:"city"`
	Country     string   `json:"country"`
	Bio         string   `json:"bio"`
	LinkedIn    string   `json:"linkedin"`
	Github      string   `json:"github"`
	Permissions []string `json:"permissions"`
}

type patchUserPermissionsRequest struct {
	Permissions []string `json:"permissions"`
}

func New(db *sql.DB, cfg config.Config) *Handler {
	repository := register.NewSQLRepository(db, 5*time.Second)
	service := register.NewService(repository, 5*time.Second)
	userSvc := usermanagement.NewService(db, 5*time.Second)

	return &Handler{
		db:          db,
		cfg:         cfg,
		registerSvc: service,
		userSvc:     userSvc,
	}
}

func NewWithServices(db *sql.DB, cfg config.Config, registerSvc register.UseCase) *Handler {
	if registerSvc == nil && db != nil {
		repository := register.NewSQLRepository(db, 5*time.Second)
		registerSvc = register.NewService(repository, 5*time.Second)
	}

	userSvc := usermanagement.NewService(db, 5*time.Second)

	return &Handler{
		db:          db,
		cfg:         cfg,
		registerSvc: registerSvc,
		userSvc:     userSvc,
	}
}

func (h *Handler) DB() *sql.DB {
	return h.db
}

func (h *Handler) HandleRegister(w http.ResponseWriter, r *http.Request) {
	var req register.RegisterRequest
	if err := httpx.DecodeBody(r, &req); err != nil {
		httpx.WriteJSON(w, http.StatusUnprocessableEntity, opCodePayloadInvalid, []map[string]string{{"message": "JSON invalido"}})
		return
	}

	if h.registerSvc == nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, opCodeInternal, []map[string]string{{"message": "servicio de registro no disponible"}})
		return
	}

	result, appErr := h.registerSvc.Register(r.Context(), req)
	if appErr != nil {
		httpx.WriteJSON(w, appErr.StatusCode, appErr.IntOpCode, []map[string]string{{"message": appErr.Message}})
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, opCodeOK, []map[string]string{{
		"userId":  result.UserID,
		"message": result.Message,
	}})
}

func (h *Handler) HandleAddUser(w http.ResponseWriter, r *http.Request) {
	var req addUserRequest
	if err := httpx.DecodeBody(r, &req); err != nil {
		httpx.WriteJSON(w, http.StatusUnprocessableEntity, opCodePayloadInvalid, []map[string]string{{"message": "JSON invalido"}})
		return
	}

	name := strings.TrimSpace(req.Name)
	email := strings.ToLower(strings.TrimSpace(req.Email))
	password := strings.TrimSpace(req.Password)

	if err := validateAddUserInput(name, email, password); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, opCodeValidation, []map[string]string{{"message": err.Error()}})
		return
	}

	role := strings.TrimSpace(req.Role)
	if role == "" {
		role = "user"
	}

	department := strings.TrimSpace(req.Department)
	if department == "" {
		department = "General"
	}

	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = "active"
	}

	joinDate := time.Now().UTC()
	if strings.TrimSpace(req.JoinDate) != "" {
		parsedDate, err := time.Parse("2006-01-02", strings.TrimSpace(req.JoinDate))
		if err != nil {
			httpx.WriteJSON(w, http.StatusBadRequest, opCodeValidation, []map[string]string{{"message": "joinDate debe tener formato YYYY-MM-DD"}})
			return
		}
		joinDate = parsedDate
	}

	permissions := req.PermissionCodes
	if len(permissions) == 0 {
		permissions = defaultRegisterPermissions
	}

	var userID string
	err := h.db.QueryRow(
		`SELECT fn_create_user($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)`,
		name,
		email,
		password,
		strings.ToLower(role),
		department,
		strings.TrimSpace(req.Phone),
		joinDate,
		status,
		strings.TrimSpace(req.Address),
		strings.TrimSpace(req.City),
		strings.TrimSpace(req.Country),
		strings.TrimSpace(req.Bio),
		strings.TrimSpace(req.LinkedIn),
		strings.TrimSpace(req.Github),
		pq.Array(permissions),
	).Scan(&userID)

	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") || strings.Contains(strings.ToLower(err.Error()), "unique") {
			httpx.WriteJSON(w, http.StatusConflict, opCodeEmailDuplicated, []map[string]string{{"message": "El email ya se encuentra registrado"}})
			return
		}
		httpx.WriteJSON(w, http.StatusInternalServerError, opCodeInternal, []map[string]string{{"message": "no se pudo agregar usuario"}})
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, opCodeOK, []map[string]string{{
		"userId":  userID,
		"message": "Usuario agregado correctamente",
	}})
}

func (h *Handler) HandleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := httpx.DecodeBody(r, &req); err != nil {
		httpx.WriteJSON(w, http.StatusUnprocessableEntity, opCodePayloadInvalid, []map[string]string{{"message": "JSON invalido"}})
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	password := strings.TrimSpace(req.Password)
	if email == "" || password == "" {
		httpx.WriteJSON(w, http.StatusBadRequest, opCodeValidation, []map[string]string{{"message": "email y password son obligatorios"}})
		return
	}

	var userID string
	var role string
	var permissionCodes pq.StringArray

	err := h.db.QueryRow(
		`SELECT id::text, role, COALESCE(permission_codes, '{}'::text[]) FROM fn_login($1, $2) LIMIT 1`,
		email,
		password,
	).Scan(&userID, &role, &permissionCodes)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.WriteJSON(w, http.StatusUnauthorized, opCodeValidation, []map[string]string{{"message": "credenciales invalidas"}})
		return
	}
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, opCodeInternal, []map[string]string{{"message": "error consultando usuario"}})
		return
	}

	loadedPermissions, err := h.loadPermissionCodes(email)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, opCodeInternal, []map[string]string{{"message": "no se pudieron cargar permisos"}})
		return
	}
	if len(loadedPermissions) > 0 {
		permissionCodes = pq.StringArray(loadedPermissions)
	}

	accessToken, err := auth.GenerateAccessToken(
		h.cfg.JWTSecret,
		h.cfg.JWTIssuer,
		h.cfg.JWTAudience,
		h.cfg.JWTAccessMinutes,
		userID,
		email,
		role,
		[]string(permissionCodes),
	)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, opCodeInternal, []map[string]string{{"message": "no se pudo generar access token"}})
		return
	}

	refreshToken, err := auth.GenerateRefreshToken(
		h.cfg.JWTSecret,
		h.cfg.JWTIssuer,
		h.cfg.JWTAudience,
		h.cfg.JWTRefreshMinutes,
		userID,
		email,
		role,
		[]string(permissionCodes),
	)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, opCodeInternal, []map[string]string{{"message": "no se pudo generar refresh token"}})
		return
	}

	h.setAuthCookies(w, accessToken, refreshToken)

	httpx.WriteJSON(w, http.StatusOK, opCodeOK, []loginPayload{{
		Token:           accessToken,
		Message:         "Login exitoso",
		PermissionCodes: []string(permissionCodes),
	}})
}

func (h *Handler) HandleRefreshToken(w http.ResponseWriter, r *http.Request) {
	refreshCookie, err := r.Cookie("refresh_token")
	if err != nil || strings.TrimSpace(refreshCookie.Value) == "" {
		httpx.WriteJSON(w, http.StatusUnauthorized, opCodeValidation, []map[string]string{{"message": "refresh token no proporcionado"}})
		return
	}

	claims, err := auth.ValidateRefreshToken(h.cfg.JWTSecret, h.cfg.JWTIssuer, h.cfg.JWTAudience, strings.TrimSpace(refreshCookie.Value))
	if err != nil {
		httpx.WriteJSON(w, http.StatusUnauthorized, opCodeValidation, []map[string]string{{"message": "refresh token invalido o expirado"}})
		return
	}

	accessToken, err := auth.GenerateAccessToken(
		h.cfg.JWTSecret,
		h.cfg.JWTIssuer,
		h.cfg.JWTAudience,
		h.cfg.JWTAccessMinutes,
		claims.UserID,
		claims.Email,
		claims.Role,
		claims.PermissionCodes,
	)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, opCodeInternal, []map[string]string{{"message": "no se pudo generar nuevo access token"}})
		return
	}

	newRefreshToken, err := auth.GenerateRefreshToken(
		h.cfg.JWTSecret,
		h.cfg.JWTIssuer,
		h.cfg.JWTAudience,
		h.cfg.JWTRefreshMinutes,
		claims.UserID,
		claims.Email,
		claims.Role,
		claims.PermissionCodes,
	)
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, opCodeInternal, []map[string]string{{"message": "no se pudo rotar refresh token"}})
		return
	}

	h.setAuthCookies(w, accessToken, newRefreshToken)

	httpx.WriteJSON(w, http.StatusOK, opCodeOK, []loginPayload{{
		Token:           accessToken,
		Message:         "Token renovado",
		PermissionCodes: claims.PermissionCodes,
	}})
}

func (h *Handler) HandleLogout(w http.ResponseWriter, r *http.Request) {
	h.revokeTokenCookie(r, "access_token", auth.TokenTypeAccess)
	h.revokeTokenCookie(r, "refresh_token", auth.TokenTypeRefresh)
	h.clearAuthCookies(w)
	httpx.WriteJSON(w, http.StatusOK, opCodeOK, []map[string]string{{"message": "Sesion cerrada"}})
}

func (h *Handler) HandleMe(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok || strings.TrimSpace(claims.UserID) == "" {
		httpx.WriteJSON(w, http.StatusUnauthorized, opCodeValidation, []map[string]string{{"message": "token no valido"}})
		return
	}

	payload, err := h.fetchMePayload(claims.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.WriteJSON(w, http.StatusNotFound, opCodeValidation, []map[string]string{{"message": "usuario no encontrado"}})
		return
	}
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, opCodeInternal, []map[string]string{{"message": "error consultando perfil"}})
		return
	}

	httpx.WriteJSON(w, http.StatusOK, opCodeOK, []mePayload{payload})
}

func (h *Handler) HandlePatchMe(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok || strings.TrimSpace(claims.UserID) == "" {
		httpx.WriteJSON(w, http.StatusUnauthorized, opCodeValidation, []map[string]string{{"message": "token no valido"}})
		return
	}

	if !isJSONContentType(r.Header.Get("Content-Type")) {
		httpx.WriteJSON(w, http.StatusBadRequest, opCodeValidation, []map[string]string{{"message": "Content-Type debe ser application/json"}})
		return
	}

	req, payloadInvalid, err := decodePatchMeRequest(r)
	if err != nil {
		if payloadInvalid {
			httpx.WriteJSON(w, http.StatusUnprocessableEntity, opCodePayloadInvalid, []map[string]string{{"message": "JSON invalido"}})
			return
		}

		httpx.WriteJSON(w, http.StatusBadRequest, opCodeValidation, []map[string]string{{"message": err.Error()}})
		return
	}

	if err := validatePatchMeInput(req); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, opCodeValidation, []map[string]string{{"message": err.Error()}})
		return
	}

	roleValue := normalizeOptionalString(req.Role)
	if req.Role != nil {
		roleValue = strings.ToLower(strings.TrimSpace(*req.Role))
	}

	statusValue := normalizeOptionalString(req.Status)
	if req.Status != nil {
		statusValue = strings.ToLower(strings.TrimSpace(*req.Status))
	}

	var updatedUserID string
	err = h.db.QueryRow(
		`UPDATE users
		 SET
			name = CASE WHEN $2::text IS NULL THEN name ELSE $2 END,
			phone = CASE WHEN $3::text IS NULL THEN phone ELSE $3 END,
			role = CASE WHEN $4::text IS NULL THEN role ELSE $4 END,
			department = CASE WHEN $5::text IS NULL THEN department ELSE $5 END,
			status = CASE WHEN $6::text IS NULL THEN status ELSE $6 END,
			address = CASE WHEN $7::text IS NULL THEN address ELSE $7 END,
			city = CASE WHEN $8::text IS NULL THEN city ELSE $8 END,
			country = CASE WHEN $9::text IS NULL THEN country ELSE $9 END,
			bio = CASE WHEN $10::text IS NULL THEN bio ELSE $10 END,
			linkedin = CASE WHEN $11::text IS NULL THEN linkedin ELSE $11 END,
			github = CASE WHEN $12::text IS NULL THEN github ELSE $12 END
		 WHERE id = $1::uuid
		 RETURNING id::text`,
		claims.UserID,
		normalizeOptionalString(req.FullName),
		normalizeOptionalString(req.Phone),
		roleValue,
		normalizeOptionalString(req.Department),
		statusValue,
		normalizeOptionalString(req.Address),
		normalizeOptionalString(req.City),
		normalizeOptionalString(req.Country),
		normalizeOptionalString(req.Bio),
		normalizeOptionalString(req.LinkedIn),
		normalizeOptionalString(req.Github),
	).Scan(&updatedUserID)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.WriteJSON(w, http.StatusNotFound, opCodeValidation, []map[string]string{{"message": "usuario no encontrado"}})
		return
	}
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, opCodeInternal, []map[string]string{{"message": "error actualizando perfil"}})
		return
	}

	payload, err := h.fetchMePayload(updatedUserID)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.WriteJSON(w, http.StatusNotFound, opCodeValidation, []map[string]string{{"message": "usuario no encontrado"}})
		return
	}
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, opCodeInternal, []map[string]string{{"message": "error consultando perfil actualizado"}})
		return
	}

	httpx.WriteJSON(w, http.StatusOK, opCodeOK, []mePayload{payload})
}

func (h *Handler) HandleGetUsers(w http.ResponseWriter, r *http.Request) {
	users, err := h.userSvc.ListUsers(r.Context())
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, opCodeInternal, []map[string]string{{"message": "error consultando usuarios"}})
		return
	}

	httpx.WriteJSON(w, http.StatusOK, opCodeOK, users)
}

func (h *Handler) HandleGetUserByID(w http.ResponseWriter, r *http.Request) {
	userID := extractUserID(r)
	if userID == "" {
		httpx.WriteJSON(w, http.StatusBadRequest, opCodeValidation, []map[string]string{{"message": "id de usuario invalido"}})
		return
	}

	user, err := h.userSvc.GetUserByID(r.Context(), userID)
	if errors.Is(err, usermanagement.ErrNotFound) {
		httpx.WriteJSON(w, http.StatusNotFound, opCodeNotFound, []map[string]string{{"message": "usuario no encontrado"}})
		return
	}
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, opCodeInternal, []map[string]string{{"message": "error consultando usuario"}})
		return
	}

	httpx.WriteJSON(w, http.StatusOK, opCodeOK, []usermanagement.UserDTO{user})
}

func (h *Handler) HandlePatchUserByID(w http.ResponseWriter, r *http.Request) {
	userID := extractUserID(r)
	if userID == "" {
		httpx.WriteJSON(w, http.StatusBadRequest, opCodeValidation, []map[string]string{{"message": "id de usuario invalido"}})
		return
	}

	if !isJSONContentType(r.Header.Get("Content-Type")) {
		httpx.WriteJSON(w, http.StatusBadRequest, opCodeValidation, []map[string]string{{"message": "Content-Type debe ser application/json"}})
		return
	}

	req, payloadInvalid, err := decodePatchMeRequest(r)
	if err != nil {
		if payloadInvalid {
			httpx.WriteJSON(w, http.StatusUnprocessableEntity, opCodePayloadInvalid, []map[string]string{{"message": "JSON invalido"}})
			return
		}

		httpx.WriteJSON(w, http.StatusBadRequest, opCodeValidation, []map[string]string{{"message": err.Error()}})
		return
	}

	if err := validatePatchMeInput(req); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, opCodeValidation, []map[string]string{{"message": err.Error()}})
		return
	}

	user, err := h.userSvc.PatchUser(r.Context(), userID, toPatchUserRequest(req))
	if errors.Is(err, usermanagement.ErrNotFound) {
		httpx.WriteJSON(w, http.StatusNotFound, opCodeNotFound, []map[string]string{{"message": "usuario no encontrado"}})
		return
	}
	if validationErr, ok := err.(usermanagement.ValidationError); ok {
		httpx.WriteJSON(w, http.StatusBadRequest, opCodeValidation, []map[string]string{{"message": validationErr.Error()}})
		return
	}
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, opCodeInternal, []map[string]string{{"message": "error actualizando usuario"}})
		return
	}

	httpx.WriteJSON(w, http.StatusOK, opCodeOK, []usermanagement.UserDTO{user})
}

func (h *Handler) HandlePatchUserPermissions(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok || strings.TrimSpace(claims.UserID) == "" {
		httpx.WriteJSON(w, http.StatusUnauthorized, opCodeValidation, []map[string]string{{"message": "token no valido"}})
		return
	}

	userID := extractUserID(r)
	if userID == "" {
		httpx.WriteJSON(w, http.StatusBadRequest, opCodeValidation, []map[string]string{{"message": "id de usuario invalido"}})
		return
	}

	if strings.EqualFold(userID, claims.UserID) {
		httpx.WriteJSON(w, http.StatusForbidden, opCodeForbidden, []map[string]string{{"message": "no puedes modificar tus propios permisos"}})
		return
	}

	if !isJSONContentType(r.Header.Get("Content-Type")) {
		httpx.WriteJSON(w, http.StatusBadRequest, opCodeValidation, []map[string]string{{"message": "Content-Type debe ser application/json"}})
		return
	}

	var req patchUserPermissionsRequest
	if err := httpx.DecodeBody(r, &req); err != nil {
		httpx.WriteJSON(w, http.StatusUnprocessableEntity, opCodePayloadInvalid, []map[string]string{{"message": "JSON invalido"}})
		return
	}

	if len(req.Permissions) == 0 {
		httpx.WriteJSON(w, http.StatusBadRequest, opCodeValidation, []map[string]string{{"message": "permissions es obligatorio y no puede estar vacio"}})
		return
	}

	user, err := h.userSvc.PatchUserPermissions(r.Context(), userID, req.Permissions)
	if errors.Is(err, usermanagement.ErrNotFound) {
		httpx.WriteJSON(w, http.StatusNotFound, opCodeNotFound, []map[string]string{{"message": "usuario no encontrado"}})
		return
	}
	if validationErr, ok := err.(usermanagement.ValidationError); ok {
		status := http.StatusBadRequest
		payload := map[string]any{"message": validationErr.Error()}
		if len(validationErr.MissingPermissions) > 0 {
			status = http.StatusUnprocessableEntity
			payload["missingPermissions"] = validationErr.MissingPermissions
		}
		httpx.WriteJSON(w, status, opCodeValidation, []map[string]any{payload})
		return
	}
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, opCodeInternal, []map[string]string{{"message": "error actualizando permisos"}})
		return
	}

	httpx.WriteJSON(w, http.StatusOK, opCodeOK, []usermanagement.UserDTO{user})
}

func (h *Handler) HandleCreateUser(w http.ResponseWriter, r *http.Request) {
	if !isJSONContentType(r.Header.Get("Content-Type")) {
		httpx.WriteJSON(w, http.StatusBadRequest, opCodeValidation, []map[string]string{{"message": "Content-Type debe ser application/json"}})
		return
	}

	var req createUserAPIRequest
	if err := httpx.DecodeBody(r, &req); err != nil {
		httpx.WriteJSON(w, http.StatusUnprocessableEntity, opCodePayloadInvalid, []map[string]string{{"message": "JSON invalido"}})
		return
	}

	user, err := h.userSvc.CreateUser(r.Context(), usermanagement.CreateUserRequest{
		FullName:    req.FullName,
		Email:       req.Email,
		Password:    req.Password,
		Phone:       req.Phone,
		Role:        req.Role,
		Department:  req.Department,
		Status:      req.Status,
		Address:     req.Address,
		City:        req.City,
		Country:     req.Country,
		Bio:         req.Bio,
		LinkedIn:    req.LinkedIn,
		Github:      req.Github,
		Permissions: req.Permissions,
	})
	if errors.Is(err, usermanagement.ErrEmailDuplicated) {
		httpx.WriteJSON(w, http.StatusConflict, opCodeEmailDuplicated, []map[string]string{{"message": "El email ya se encuentra registrado"}})
		return
	}
	if validationErr, ok := err.(usermanagement.ValidationError); ok {
		status := http.StatusBadRequest
		payload := map[string]any{"message": validationErr.Error()}
		if len(validationErr.MissingPermissions) > 0 {
			status = http.StatusUnprocessableEntity
			payload["missingPermissions"] = validationErr.MissingPermissions
		}
		httpx.WriteJSON(w, status, opCodeValidation, []map[string]any{payload})
		return
	}
	if err != nil {
		httpx.WriteJSON(w, http.StatusInternalServerError, opCodeInternal, []map[string]string{{"message": "error creando usuario"}})
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, opCodeOK, []usermanagement.UserDTO{user})
}

func (h *Handler) fetchMePayload(userID string) (mePayload, error) {
	var payload mePayload
	var permissionIDs pq.StringArray
	var joinDate sql.NullTime
	var phone sql.NullString
	var address sql.NullString
	var city sql.NullString
	var country sql.NullString
	var bio sql.NullString
	var linkedIn sql.NullString
	var github sql.NullString

	err := h.db.QueryRow(
		`SELECT
			id::text,
			name,
			COALESCE(role, ''),
			COALESCE(department, ''),
			phone,
			join_date,
			COALESCE(status, ''),
			address,
			city,
			country,
			bio,
			linkedin,
			github,
			COALESCE(permission_ids, '{}'::uuid[])::text[],
			COALESCE(email, '')
		 FROM fn_get_user_by_id($1)
		 LIMIT 1`,
		userID,
	).Scan(
		&payload.UserID,
		&payload.Name,
		&payload.Role,
		&payload.Department,
		&phone,
		&joinDate,
		&payload.Status,
		&address,
		&city,
		&country,
		&bio,
		&linkedIn,
		&github,
		&permissionIDs,
		&payload.Email,
	)
	if err != nil {
		return mePayload{}, err
	}

	payload.Phone = phone.String
	payload.Address = address.String
	payload.City = city.String
	payload.Country = country.String
	payload.Bio = bio.String
	payload.LinkedIn = linkedIn.String
	payload.Github = github.String
	payload.PermissionIDs = []string(permissionIDs)

	if joinDate.Valid {
		payload.JoinDate = joinDate.Time.UTC().Format("2006-01-02")
	}

	permissions, err := h.loadPermissionCodes(payload.Email)
	if err != nil {
		return mePayload{}, err
	}
	payload.PermissionCodes = permissions

	return payload, nil
}

func extractUserID(r *http.Request) string {
	if id := strings.TrimSpace(r.PathValue("id")); id != "" {
		return id
	}

	trimmed := strings.Trim(r.URL.Path, "/")
	if trimmed == "" {
		return ""
	}

	parts := strings.Split(trimmed, "/")
	if len(parts) < 2 {
		return ""
	}

	for i := 0; i < len(parts)-1; i++ {
		if parts[i] == "users" {
			return parts[i+1]
		}
	}

	if len(parts) >= 3 && parts[0] == "api" && parts[1] == "v1" {
		if len(parts) == 3 {
			return parts[2]
		}
		if len(parts) == 4 && parts[3] == "permissions" {
			return parts[2]
		}
	}

	return ""
}

func toPatchUserRequest(req patchMeRequest) usermanagement.PatchUserRequest {
	return usermanagement.PatchUserRequest{
		FullName:   req.FullName,
		Phone:      req.Phone,
		Role:       req.Role,
		Department: req.Department,
		Status:     req.Status,
		Address:    req.Address,
		City:       req.City,
		Country:    req.Country,
		Bio:        req.Bio,
		LinkedIn:   req.LinkedIn,
		Github:     req.Github,
	}
}

func validateAddUserInput(name, email, password string) error {
	if name == "" || email == "" || password == "" {
		return errors.New("name, email y password son obligatorios")
	}

	if len([]rune(name)) < 3 || len([]rune(name)) > 120 {
		return errors.New("name debe tener entre 3 y 120 caracteres")
	}

	if !emailRegex.MatchString(email) {
		return errors.New("email invalido")
	}

	if !isStrongPassword(password) {
		return errors.New("password debe tener minimo 8 caracteres, mayuscula, minuscula, numero y simbolo")
	}

	return nil
}

func isStrongPassword(password string) bool {
	if len(password) < 8 {
		return false
	}

	var hasUpper, hasLower, hasDigit, hasSymbol bool
	for _, char := range password {
		switch {
		case unicode.IsUpper(char):
			hasUpper = true
		case unicode.IsLower(char):
			hasLower = true
		case unicode.IsDigit(char):
			hasDigit = true
		case unicode.IsPunct(char) || unicode.IsSymbol(char):
			hasSymbol = true
		}
	}

	return hasUpper && hasLower && hasDigit && hasSymbol
}

func validatePatchMeInput(req patchMeRequest) error {
	if req.FullName == nil && req.Phone == nil && req.Role == nil && req.Department == nil && req.Status == nil && req.Address == nil && req.City == nil && req.Country == nil && req.Bio == nil && req.LinkedIn == nil && req.Github == nil {
		return errors.New("debe enviar al menos un campo para actualizar")
	}

	if req.FullName != nil {
		name := strings.TrimSpace(*req.FullName)
		if len([]rune(name)) < 3 || len([]rune(name)) > 120 {
			return errors.New("fullName debe tener entre 3 y 120 caracteres")
		}
	}

	if req.Role != nil {
		role := strings.ToLower(strings.TrimSpace(*req.Role))
		if role == "" {
			return errors.New("role no puede ser vacio")
		}
	}

	if req.Status != nil {
		status := strings.ToLower(strings.TrimSpace(*req.Status))
		if status != "active" && status != "inactive" {
			return errors.New("status debe ser active o inactive")
		}
	}

	return nil
}

func decodePatchMeRequest(r *http.Request) (patchMeRequest, bool, error) {
	defer r.Body.Close()

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var raw map[string]json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return patchMeRequest{}, true, err
	}

	if err := decoder.Decode(&struct{}{}); err == nil {
		return patchMeRequest{}, true, errors.New("el body contiene datos extra")
	} else if !errors.Is(err, io.EOF) {
		return patchMeRequest{}, true, err
	}

	allowedKeys := map[string]struct{}{
		"fullName":   {},
		"phone":      {},
		"role":       {},
		"department": {},
		"status":     {},
		"address":    {},
		"city":       {},
		"country":    {},
		"bio":        {},
		"linkedin":   {},
		"github":     {},
	}

	for key := range raw {
		if key == "permission_ids" || key == "permissionIds" || key == "permissionCodes" {
			return patchMeRequest{}, false, errors.New("permission_ids y permissionCodes no estan permitidos")
		}

		if _, ok := allowedKeys[key]; !ok {
			return patchMeRequest{}, false, errors.New("campo no permitido: " + key)
		}
	}

	payloadBytes, err := json.Marshal(raw)
	if err != nil {
		return patchMeRequest{}, true, err
	}

	var req patchMeRequest
	if err := json.Unmarshal(payloadBytes, &req); err != nil {
		return patchMeRequest{}, true, err
	}

	return req, false, nil
}

func normalizeOptionalString(value *string) any {
	if value == nil {
		return nil
	}

	return strings.TrimSpace(*value)
}

func isJSONContentType(contentType string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(contentType)), "application/json")
}

func (h *Handler) loadPermissionCodes(email string) ([]string, error) {
	var permissionCodes pq.StringArray
	err := h.db.QueryRow(
		`SELECT COALESCE(permission_codes, '{}'::text[]) FROM fn_get_user_permissions_by_email($1) LIMIT 1`,
		email,
	).Scan(&permissionCodes)
	if errors.Is(err, sql.ErrNoRows) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}

	return []string(permissionCodes), nil
}

func (h *Handler) parseSameSiteMode() http.SameSite {
	switch strings.ToLower(strings.TrimSpace(h.cfg.JWTCookieSameSite)) {
	case "none":
		return http.SameSiteNoneMode
	case "strict":
		return http.SameSiteStrictMode
	default:
		return http.SameSiteLaxMode
	}
}

func (h *Handler) resolveCookieSecuritySettings() (http.SameSite, bool) {
	sameSite := h.parseSameSiteMode()
	secure := h.cfg.JWTCookieSecure

	// Browsers reject SameSite=None cookies unless Secure=true.
	if sameSite == http.SameSiteNoneMode {
		secure = true
	}

	return sameSite, secure
}

func (h *Handler) setAuthCookies(w http.ResponseWriter, accessToken, refreshToken string) {
	now := time.Now().UTC()
	sameSite, secure := h.resolveCookieSecuritySettings()

	http.SetCookie(w, &http.Cookie{
		Name:     "access_token",
		Value:    accessToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: sameSite,
		Expires:  now.Add(time.Duration(h.cfg.JWTAccessMinutes) * time.Minute),
		MaxAge:   h.cfg.JWTAccessMinutes * 60,
	})

	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    refreshToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: sameSite,
		Expires:  now.Add(time.Duration(h.cfg.JWTRefreshMinutes) * time.Minute),
		MaxAge:   h.cfg.JWTRefreshMinutes * 60,
	})
}

func (h *Handler) clearAuthCookies(w http.ResponseWriter) {
	sameSite, secure := h.resolveCookieSecuritySettings()

	http.SetCookie(w, &http.Cookie{
		Name:     "access_token",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: sameSite,
		MaxAge:   -1,
	})

	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: sameSite,
		MaxAge:   -1,
	})
}

func (h *Handler) revokeTokenCookie(r *http.Request, cookieName string, tokenType string) {
	cookie, err := r.Cookie(cookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return
	}

	tokenValue := strings.TrimSpace(cookie.Value)
	var claims *auth.Claims

	switch tokenType {
	case auth.TokenTypeRefresh:
		claims, err = auth.ValidateRefreshToken(h.cfg.JWTSecret, h.cfg.JWTIssuer, h.cfg.JWTAudience, tokenValue)
	default:
		claims, err = auth.ValidateAccessToken(h.cfg.JWTSecret, h.cfg.JWTIssuer, h.cfg.JWTAudience, tokenValue)
	}
	if err != nil || claims == nil || claims.ExpiresAt == nil || strings.TrimSpace(claims.ID) == "" {
		return
	}

	_, _ = h.db.ExecContext(r.Context(), `
		INSERT INTO auth_revoked_tokens (jti, token_type, user_id, expires_at)
		VALUES ($1, $2, NULLIF($3, '')::uuid, $4)
		ON CONFLICT (jti) DO NOTHING
	`, claims.ID, tokenType, claims.UserID, claims.ExpiresAt.Time.UTC())
}
