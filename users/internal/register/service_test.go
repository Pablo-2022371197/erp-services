package register

import (
	"context"
	"errors"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type fakeRepository struct {
	lastInput RegisterInput
	err       error
	userID    string
}

func (f *fakeRepository) Register(_ context.Context, input RegisterInput) (string, error) {
	f.lastInput = input
	if f.err != nil {
		return "", f.err
	}
	if f.userID == "" {
		return "11111111-1111-1111-1111-111111111111", nil
	}
	return f.userID, nil
}

func TestRegisterServiceSuccess(t *testing.T) {
	repo := &fakeRepository{}
	service := NewService(repo, 2*time.Second)

	req := RegisterRequest{
		Username:        "juan.user",
		Email:           "JUAN.USER@MAIL.COM",
		Password:        "Password123!",
		ConfirmPassword: "Password123!",
		AcceptTerms:     true,
		Address:         "Av. Principal",
	}

	result, appErr := service.Register(context.Background(), req)
	if appErr != nil {
		t.Fatalf("expected no app error, got: %+v", appErr)
	}

	if result.UserID == "" {
		t.Fatalf("expected user id in result")
	}

	if repo.lastInput.Name != "juan.user" {
		t.Fatalf("expected mapped name from username, got: %s", repo.lastInput.Name)
	}

	if repo.lastInput.Email != "juan.user@mail.com" {
		t.Fatalf("expected lowercased email, got: %s", repo.lastInput.Email)
	}

	if repo.lastInput.Role != "Usuario" {
		t.Fatalf("expected default role Usuario, got: %s", repo.lastInput.Role)
	}

	if repo.lastInput.Department != "Tecnologia" {
		t.Fatalf("expected default department Tecnologia, got: %s", repo.lastInput.Department)
	}

	if repo.lastInput.Status != "Active" {
		t.Fatalf("expected default status Active, got: %s", repo.lastInput.Status)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(repo.lastInput.PasswordHash), []byte("Password123!")); err != nil {
		t.Fatalf("expected password hash to match original password")
	}
}

func TestRegisterServiceValidationError(t *testing.T) {
	repo := &fakeRepository{}
	service := NewService(repo, 2*time.Second)

	req := RegisterRequest{
		Username:        "",
		FullName:        "",
		Email:           "invalid-email",
		Password:        "weak",
		ConfirmPassword: "different",
		AcceptTerms:     false,
	}

	_, appErr := service.Register(context.Background(), req)
	if appErr == nil {
		t.Fatalf("expected validation app error")
	}

	if appErr.StatusCode != 400 || appErr.IntOpCode != 1002 {
		t.Fatalf("expected 400/1002, got %d/%d", appErr.StatusCode, appErr.IntOpCode)
	}
}

func TestRegisterServiceDuplicateEmail(t *testing.T) {
	repo := &fakeRepository{err: ErrEmailAlreadyExists}
	service := NewService(repo, 2*time.Second)

	req := RegisterRequest{
		Username:        "john",
		Email:           "john@mail.com",
		Password:        "Password123!",
		ConfirmPassword: "Password123!",
		AcceptTerms:     true,
	}

	_, appErr := service.Register(context.Background(), req)
	if appErr == nil {
		t.Fatalf("expected duplicate app error")
	}

	if appErr.StatusCode != 409 || appErr.IntOpCode != 1001 {
		t.Fatalf("expected 409/1001, got %d/%d", appErr.StatusCode, appErr.IntOpCode)
	}
}

func TestRegisterServiceInternalError(t *testing.T) {
	repo := &fakeRepository{err: errors.New("db down")}
	service := NewService(repo, 2*time.Second)

	req := RegisterRequest{
		Username:        "john",
		Email:           "john@mail.com",
		Password:        "Password123!",
		ConfirmPassword: "Password123!",
		AcceptTerms:     true,
	}

	_, appErr := service.Register(context.Background(), req)
	if appErr == nil {
		t.Fatalf("expected internal app error")
	}

	if appErr.StatusCode != 500 || appErr.IntOpCode != 1099 {
		t.Fatalf("expected 500/1099, got %d/%d", appErr.StatusCode, appErr.IntOpCode)
	}
}
