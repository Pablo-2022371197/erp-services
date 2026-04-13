package register

import "time"

type RegisterRequest struct {
	Username        string `json:"username"`
	FullName        string `json:"fullName"`
	Email           string `json:"email"`
	BirthDate       string `json:"birthDate"`
	Phone           string `json:"phone"`
	Address         string `json:"address"`
	Password        string `json:"password"`
	ConfirmPassword string `json:"confirmPassword"`
	AcceptTerms     bool   `json:"acceptTerms"`
	Role            string `json:"role"`
	Department      string `json:"department"`
	City            string `json:"city"`
	Country         string `json:"country"`
	Bio             string `json:"bio"`
	LinkedIn        string `json:"linkedin"`
	Github          string `json:"github"`
}

type RegisterInput struct {
	Name         string
	Email        string
	PasswordHash string
	Role         string
	Department   string
	Phone        string
	Status       string
	Address      string
	City         string
	Country      string
	Bio          string
	LinkedIn     string
	Github       string
	JoinDate     time.Time
}

type RegisterResult struct {
	UserID  string
	Message string
}
