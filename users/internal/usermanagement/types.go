package usermanagement

import "errors"

var (
	ErrNotFound        = errors.New("usuario no encontrado")
	ErrEmailDuplicated = errors.New("email duplicado")
)

type ValidationError struct {
	Message            string
	MissingPermissions []string
}

func (e ValidationError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return "error de validacion"
}

type PermissionDTO struct {
	ID          string `json:"id"`
	Code        string `json:"code"`
	Description string `json:"description"`
}

type UserDTO struct {
	UserID      string          `json:"userId"`
	FullName    string          `json:"fullName"`
	Email       string          `json:"email"`
	Role        string          `json:"role"`
	Department  string          `json:"department"`
	Phone       string          `json:"phone"`
	JoinDate    string          `json:"joinDate"`
	Status      string          `json:"status"`
	Address     string          `json:"address"`
	City        string          `json:"city"`
	Country     string          `json:"country"`
	Bio         string          `json:"bio"`
	LinkedIn    string          `json:"linkedin"`
	Github      string          `json:"github"`
	Permissions []PermissionDTO `json:"permissions"`
}

type CreateUserRequest struct {
	FullName    string
	Email       string
	Password    string
	Role        string
	Department  string
	Phone       string
	Status      string
	Address     string
	City        string
	Country     string
	Bio         string
	LinkedIn    string
	Github      string
	Permissions []string
}

type PatchUserRequest struct {
	FullName   *string
	Phone      *string
	Role       *string
	Department *string
	Status     *string
	Address    *string
	City       *string
	Country    *string
	Bio        *string
	LinkedIn   *string
	Github     *string
}
