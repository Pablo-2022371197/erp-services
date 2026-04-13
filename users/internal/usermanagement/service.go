package usermanagement

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
)

type UseCase interface {
	ListUsers(ctx context.Context) ([]UserDTO, error)
	GetUserByID(ctx context.Context, userID string) (UserDTO, error)
	CreateUser(ctx context.Context, req CreateUserRequest) (UserDTO, error)
	PatchUser(ctx context.Context, userID string, req PatchUserRequest) (UserDTO, error)
	PatchUserPermissions(ctx context.Context, userID string, permissionCodes []string) (UserDTO, error)
	GetUserRoleByID(ctx context.Context, userID string) (string, error)
}

type Service struct {
	db      *sql.DB
	timeout time.Duration
}

func NewService(db *sql.DB, timeout time.Duration) *Service {
	return &Service{db: db, timeout: timeout}
}

var serviceEmailRegex = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

func (s *Service) ListUsers(ctx context.Context) ([]UserDTO, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	rows, err := s.db.QueryContext(ctx, `
		SELECT
			u.id::text,
			COALESCE(u.name, ''),
			COALESCE(uc.email, ''),
			COALESCE(u.role, ''),
			COALESCE(u.department, ''),
			COALESCE(u.phone, ''),
			COALESCE(u.join_date::text, ''),
			COALESCE(u.status, ''),
			COALESCE(u.address, ''),
			COALESCE(u.city, ''),
			COALESCE(u.country, ''),
			COALESCE(u.bio, ''),
			COALESCE(u.linkedin, ''),
			COALESCE(u.github, ''),
			COALESCE(
				jsonb_agg(
					DISTINCT jsonb_build_object(
						'id', p.id::text,
						'code', p.code,
						'description', COALESCE(p.description, '')
					)
				) FILTER (WHERE p.id IS NOT NULL),
				'[]'::jsonb
			)
		FROM users u
		LEFT JOIN user_credentials uc ON uc.user_id = u.id
		LEFT JOIN LATERAL unnest(COALESCE(u.permission_ids, '{}'::uuid[])) pid(permission_id) ON TRUE
		LEFT JOIN permissions p ON p.id = pid.permission_id
		GROUP BY
			u.id,
			u.name,
			uc.email,
			u.role,
			u.department,
			u.phone,
			u.join_date,
			u.status,
			u.address,
			u.city,
			u.country,
			u.bio,
			u.linkedin,
			u.github
		ORDER BY u.name
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := make([]UserDTO, 0, 32)
	for rows.Next() {
		user, scanErr := scanUserRow(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		users = append(users, user)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return users, nil
}

func (s *Service) GetUserByID(ctx context.Context, userID string) (UserDTO, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	row := s.db.QueryRowContext(ctx, `
		SELECT
			u.id::text,
			COALESCE(u.name, ''),
			COALESCE(uc.email, ''),
			COALESCE(u.role, ''),
			COALESCE(u.department, ''),
			COALESCE(u.phone, ''),
			COALESCE(u.join_date::text, ''),
			COALESCE(u.status, ''),
			COALESCE(u.address, ''),
			COALESCE(u.city, ''),
			COALESCE(u.country, ''),
			COALESCE(u.bio, ''),
			COALESCE(u.linkedin, ''),
			COALESCE(u.github, ''),
			COALESCE(
				jsonb_agg(
					DISTINCT jsonb_build_object(
						'id', p.id::text,
						'code', p.code,
						'description', COALESCE(p.description, '')
					)
				) FILTER (WHERE p.id IS NOT NULL),
				'[]'::jsonb
			)
		FROM users u
		LEFT JOIN user_credentials uc ON uc.user_id = u.id
		LEFT JOIN LATERAL unnest(COALESCE(u.permission_ids, '{}'::uuid[])) pid(permission_id) ON TRUE
		LEFT JOIN permissions p ON p.id = pid.permission_id
		WHERE u.id = $1::uuid
		GROUP BY
			u.id,
			u.name,
			uc.email,
			u.role,
			u.department,
			u.phone,
			u.join_date,
			u.status,
			u.address,
			u.city,
			u.country,
			u.bio,
			u.linkedin,
			u.github
	`, userID)

	user, err := scanUserRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return UserDTO{}, ErrNotFound
	}
	if err != nil {
		return UserDTO{}, err
	}

	return user, nil
}

func (s *Service) GetUserRoleByID(ctx context.Context, userID string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	var role string
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(role, '') FROM users WHERE id = $1::uuid`, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}

	return strings.ToLower(strings.TrimSpace(role)), nil
}

func (s *Service) CreateUser(ctx context.Context, req CreateUserRequest) (UserDTO, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	if err := validateCreateRequest(req); err != nil {
		return UserDTO{}, ValidationError{Message: err.Error()}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return UserDTO{}, err
	}
	defer tx.Rollback()

	permissionCodes := normalizePermissionCodes(req.Permissions)
	permissionIDs, missingPermissions, err := resolvePermissionIDsByCodesTx(ctx, tx, permissionCodes)
	if err != nil {
		return UserDTO{}, err
	}
	if len(missingPermissions) > 0 {
		return UserDTO{}, ValidationError{Message: "algunos permisos no existen", MissingPermissions: missingPermissions}
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(strings.TrimSpace(req.Password)), bcrypt.DefaultCost)
	if err != nil {
		return UserDTO{}, err
	}

	role := strings.ToLower(strings.TrimSpace(req.Role))
	if role == "" {
		role = "user"
	}
	department := strings.TrimSpace(req.Department)
	if department == "" {
		department = "General"
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status == "" {
		status = "active"
	}

	var userID string
	err = tx.QueryRowContext(ctx, `
		INSERT INTO users (
			name,
			role,
			department,
			phone,
			join_date,
			status,
			address,
			city,
			country,
			bio,
			linkedin,
			github,
			permission_ids
		) VALUES (
			$1, $2, $3, $4, CURRENT_DATE, $5, $6, $7, $8, $9, $10, $11, $12::uuid[]
		)
		RETURNING id::text
	`,
		strings.TrimSpace(req.FullName),
		role,
		department,
		strings.TrimSpace(req.Phone),
		status,
		strings.TrimSpace(req.Address),
		strings.TrimSpace(req.City),
		strings.TrimSpace(req.Country),
		strings.TrimSpace(req.Bio),
		strings.TrimSpace(req.LinkedIn),
		strings.TrimSpace(req.Github),
		pq.Array(permissionIDs),
	).Scan(&userID)
	if err != nil {
		return UserDTO{}, err
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	_, err = tx.ExecContext(ctx, `
		INSERT INTO user_credentials (user_id, email, password)
		VALUES ($1::uuid, $2, $3)
	`, userID, email, string(passwordHash))
	if err != nil {
		if pqErr, ok := err.(*pq.Error); ok && pqErr.Code == "23505" {
			return UserDTO{}, ErrEmailDuplicated
		}
		return UserDTO{}, err
	}

	if err := tx.Commit(); err != nil {
		return UserDTO{}, err
	}

	return s.GetUserByID(context.Background(), userID)
}

func (s *Service) PatchUser(ctx context.Context, userID string, req PatchUserRequest) (UserDTO, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	if err := validatePatchRequest(req); err != nil {
		return UserDTO{}, ValidationError{Message: err.Error()}
	}

	roleValue := optionalTrimLower(req.Role)
	statusValue := optionalTrimLower(req.Status)

	var updatedID string
	err := s.db.QueryRowContext(ctx, `
		UPDATE users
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
		RETURNING id::text
	`,
		userID,
		optionalTrim(req.FullName),
		optionalTrim(req.Phone),
		roleValue,
		optionalTrim(req.Department),
		statusValue,
		optionalTrim(req.Address),
		optionalTrim(req.City),
		optionalTrim(req.Country),
		optionalTrim(req.Bio),
		optionalTrim(req.LinkedIn),
		optionalTrim(req.Github),
	).Scan(&updatedID)
	if errors.Is(err, sql.ErrNoRows) {
		return UserDTO{}, ErrNotFound
	}
	if err != nil {
		return UserDTO{}, err
	}

	return s.GetUserByID(ctx, updatedID)
}

func (s *Service) PatchUserPermissions(ctx context.Context, userID string, permissionCodes []string) (UserDTO, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	normalizedCodes := normalizePermissionCodes(permissionCodes)
	if len(normalizedCodes) == 0 {
		return UserDTO{}, ValidationError{Message: "permissions es obligatorio y no puede estar vacio"}
	}

	var missingCodes pq.StringArray
	var updatedID sql.NullString
	err := s.db.QueryRowContext(ctx, `
		WITH requested AS (
			SELECT unnest($2::text[]) AS code
		),
		normalized AS (
			SELECT lower(trim(code)) AS code
			FROM requested
		),
		resolved AS (
			SELECT n.code, p.id
			FROM normalized n
			LEFT JOIN permissions p ON p.code = n.code
		),
		missing AS (
			SELECT COALESCE(array_agg(code ORDER BY code), '{}'::text[]) AS missing_codes
			FROM resolved
			WHERE id IS NULL
		),
		updated AS (
			UPDATE users u
			SET permission_ids = (
				SELECT COALESCE(array_agg(id ORDER BY code), '{}'::uuid[])
				FROM resolved
				WHERE id IS NOT NULL
			)
			WHERE u.id = $1::uuid
			  AND (SELECT cardinality(missing_codes) = 0 FROM missing)
			RETURNING u.id::text AS id
		)
		SELECT
			(SELECT missing_codes FROM missing),
			(SELECT id FROM updated LIMIT 1)
	`, userID, pq.Array(normalizedCodes)).Scan(&missingCodes, &updatedID)
	if err != nil {
		return UserDTO{}, err
	}

	if len(missingCodes) > 0 {
		return UserDTO{}, ValidationError{Message: "algunos permisos no existen", MissingPermissions: []string(missingCodes)}
	}

	if !updatedID.Valid || strings.TrimSpace(updatedID.String) == "" {
		var exists bool
		err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id = $1::uuid)`, userID).Scan(&exists)
		if err != nil {
			return UserDTO{}, err
		}
		if !exists {
			return UserDTO{}, ErrNotFound
		}
		return UserDTO{}, errors.New("no se pudo actualizar permisos")
	}

	return s.GetUserByID(context.Background(), updatedID.String)
}

func resolvePermissionIDsByCodesTx(ctx context.Context, tx *sql.Tx, permissionCodes []string) ([]string, []string, error) {
	if len(permissionCodes) == 0 {
		return []string{}, []string{}, nil
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT code, id::text
		FROM permissions
		WHERE code = ANY($1)
	`, pq.Array(permissionCodes))
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	idByCode := make(map[string]string, len(permissionCodes))
	for rows.Next() {
		var code string
		var id string
		if scanErr := rows.Scan(&code, &id); scanErr != nil {
			return nil, nil, scanErr
		}
		idByCode[strings.ToLower(strings.TrimSpace(code))] = id
	}

	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	permissionIDs := make([]string, 0, len(permissionCodes))
	missing := make([]string, 0)
	for _, code := range permissionCodes {
		id, ok := idByCode[code]
		if !ok {
			missing = append(missing, code)
			continue
		}
		permissionIDs = append(permissionIDs, id)
	}

	return permissionIDs, missing, nil
}

func validateCreateRequest(req CreateUserRequest) error {
	if strings.TrimSpace(req.FullName) == "" || strings.TrimSpace(req.Email) == "" || strings.TrimSpace(req.Password) == "" {
		return errors.New("fullName, email y password son obligatorios")
	}

	if len([]rune(strings.TrimSpace(req.FullName))) < 3 || len([]rune(strings.TrimSpace(req.FullName))) > 120 {
		return errors.New("fullName debe tener entre 3 y 120 caracteres")
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !serviceEmailRegex.MatchString(email) {
		return errors.New("email invalido")
	}

	if !isStrongPassword(strings.TrimSpace(req.Password)) {
		return errors.New("password debe tener minimo 8 caracteres, mayuscula, minuscula, numero y simbolo")
	}

	if strings.TrimSpace(req.Status) != "" {
		status := strings.ToLower(strings.TrimSpace(req.Status))
		if status != "active" && status != "inactive" {
			return errors.New("status debe ser active o inactive")
		}
	}

	return nil
}

func validatePatchRequest(req PatchUserRequest) error {
	if req.FullName == nil && req.Phone == nil && req.Role == nil && req.Department == nil && req.Status == nil && req.Address == nil && req.City == nil && req.Country == nil && req.Bio == nil && req.LinkedIn == nil && req.Github == nil {
		return errors.New("debe enviar al menos un campo para actualizar")
	}

	if req.FullName != nil {
		name := strings.TrimSpace(*req.FullName)
		if len([]rune(name)) < 3 || len([]rune(name)) > 120 {
			return errors.New("fullName debe tener entre 3 y 120 caracteres")
		}
	}

	if req.Status != nil {
		status := strings.ToLower(strings.TrimSpace(*req.Status))
		if status != "active" && status != "inactive" {
			return errors.New("status debe ser active o inactive")
		}
	}

	if req.Role != nil && strings.TrimSpace(*req.Role) == "" {
		return errors.New("role no puede ser vacio")
	}

	return nil
}

func normalizePermissionCodes(codes []string) []string {
	if len(codes) == 0 {
		return []string{}
	}

	set := make(map[string]struct{}, len(codes))
	result := make([]string, 0, len(codes))
	for _, code := range codes {
		normalized := strings.ToLower(strings.TrimSpace(code))
		if normalized == "" {
			continue
		}
		if _, exists := set[normalized]; exists {
			continue
		}
		set[normalized] = struct{}{}
		result = append(result, normalized)
	}

	sort.Strings(result)
	return result
}

func optionalTrim(value *string) any {
	if value == nil {
		return nil
	}
	return strings.TrimSpace(*value)
}

func optionalTrimLower(value *string) any {
	if value == nil {
		return nil
	}
	return strings.ToLower(strings.TrimSpace(*value))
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

func scanUserRow(scanner interface {
	Scan(dest ...any) error
}) (UserDTO, error) {
	var user UserDTO
	var permissionsJSON []byte

	err := scanner.Scan(
		&user.UserID,
		&user.FullName,
		&user.Email,
		&user.Role,
		&user.Department,
		&user.Phone,
		&user.JoinDate,
		&user.Status,
		&user.Address,
		&user.City,
		&user.Country,
		&user.Bio,
		&user.LinkedIn,
		&user.Github,
		&permissionsJSON,
	)
	if err != nil {
		return UserDTO{}, err
	}

	if len(permissionsJSON) == 0 {
		user.Permissions = []PermissionDTO{}
		return user, nil
	}

	if err := json.Unmarshal(permissionsJSON, &user.Permissions); err != nil {
		return UserDTO{}, err
	}

	if user.Permissions == nil {
		user.Permissions = []PermissionDTO{}
	}

	return user, nil
}
