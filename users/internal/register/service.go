package register

import (
	"context"
	"errors"
	"log"
	"regexp"
	"strings"
	"time"
	"unicode"

	"golang.org/x/crypto/bcrypt"
)

var emailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

type UseCase interface {
	Register(ctx context.Context, req RegisterRequest) (RegisterResult, *AppError)
}

type Service struct {
	repo    Repository
	timeout time.Duration
}

func NewService(repo Repository, timeout time.Duration) *Service {
	return &Service{repo: repo, timeout: timeout}
}

func (s *Service) Register(ctx context.Context, req RegisterRequest) (RegisterResult, *AppError) {
	requestCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	input, appErr := s.validateAndMap(req)
	if appErr != nil {
		return RegisterResult{}, appErr
	}

	log.Printf("event=users_register_attempt email=%s", input.Email)

	userID, err := s.repo.Register(requestCtx, input)
	if err != nil {
		if errors.Is(err, ErrEmailAlreadyExists) {
			log.Printf("event=users_register_duplicate email=%s", input.Email)
			return RegisterResult{}, NewDuplicateEmailError()
		}

		log.Printf("event=users_register_error email=%s err=%v", input.Email, err)
		return RegisterResult{}, NewInternalError("error interno registrando usuario", err)
	}

	log.Printf("event=users_register_success email=%s userId=%s", input.Email, userID)

	return RegisterResult{
		UserID:  userID,
		Message: "Usuario registrado correctamente",
	}, nil
}

func (s *Service) validateAndMap(req RegisterRequest) (RegisterInput, *AppError) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	password := strings.TrimSpace(req.Password)
	confirmPassword := strings.TrimSpace(req.ConfirmPassword)

	name := strings.TrimSpace(req.FullName)
	if name == "" {
		name = strings.TrimSpace(req.Username)
	}

	if name == "" {
		return RegisterInput{}, NewValidationError("fullName o username es requerido")
	}
	if len([]rune(name)) < 3 || len([]rune(name)) > 120 {
		return RegisterInput{}, NewValidationError("fullName/username debe tener entre 3 y 120 caracteres")
	}

	if email == "" || !emailPattern.MatchString(email) {
		return RegisterInput{}, NewValidationError("email requerido y con formato valido")
	}

	if password == "" {
		return RegisterInput{}, NewValidationError("password es requerida")
	}
	if !isStrongPassword(password) {
		return RegisterInput{}, NewValidationError("password debe ser fuerte (8+, mayuscula, minuscula, numero y simbolo)")
	}
	if confirmPassword != password {
		return RegisterInput{}, NewValidationError("confirmPassword debe coincidir con password")
	}

	if !req.AcceptTerms {
		return RegisterInput{}, NewValidationError("acceptTerms debe ser true")
	}

	if strings.TrimSpace(req.BirthDate) != "" {
		if _, err := time.Parse("2006-01-02", strings.TrimSpace(req.BirthDate)); err != nil {
			return RegisterInput{}, NewValidationError("birthDate debe tener formato YYYY-MM-DD")
		}
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return RegisterInput{}, NewInternalError("no se pudo hashear password", err)
	}

	role := strings.TrimSpace(req.Role)
	if role == "" {
		role = "Usuario"
	}

	department := strings.TrimSpace(req.Department)
	if department == "" {
		department = "Tecnologia"
	}

	return RegisterInput{
		Name:         name,
		Email:        email,
		PasswordHash: string(hashedPassword),
		Role:         role,
		Department:   department,
		Phone:        strings.TrimSpace(req.Phone),
		Status:       "Active",
		Address:      strings.TrimSpace(req.Address),
		City:         strings.TrimSpace(req.City),
		Country:      strings.TrimSpace(req.Country),
		Bio:          strings.TrimSpace(req.Bio),
		LinkedIn:     strings.TrimSpace(req.LinkedIn),
		Github:       strings.TrimSpace(req.Github),
		JoinDate:     time.Now().UTC(),
	}, nil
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
