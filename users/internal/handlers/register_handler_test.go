package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"users/internal/config"
	"users/internal/register"
)

type fakeRegisterUseCase struct {
	result      register.RegisterResult
	err         *register.AppError
	receivedReq register.RegisterRequest
}

func (f *fakeRegisterUseCase) Register(_ context.Context, req register.RegisterRequest) (register.RegisterResult, *register.AppError) {
	f.receivedReq = req
	if f.err != nil {
		return register.RegisterResult{}, f.err
	}
	return f.result, nil
}

type apiResponse struct {
	StatusCode int                      `json:"statusCode"`
	IntOpCode  int                      `json:"intOpCode"`
	Data       []map[string]interface{} `json:"data"`
}

func TestHandleRegisterInvalidJSON(t *testing.T) {
	fakeSvc := &fakeRegisterUseCase{}
	h := NewWithServices(nil, config.Config{}, fakeSvc)

	req := httptest.NewRequest(http.MethodPost, "/users/register", strings.NewReader("{invalid"))
	rec := httptest.NewRecorder()

	h.HandleRegister(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected status 422, got %d", rec.Code)
	}

	var response apiResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("invalid json response: %v", err)
	}

	if response.IntOpCode != 1003 {
		t.Fatalf("expected intOpCode 1003, got %d", response.IntOpCode)
	}
}

func TestHandleRegisterValidationError(t *testing.T) {
	fakeSvc := &fakeRegisterUseCase{err: register.NewValidationError("acceptTerms debe ser true")}
	h := NewWithServices(nil, config.Config{}, fakeSvc)

	body := `{"username":"john","email":"john@mail.com","password":"Password123!","confirmPassword":"Password123!","acceptTerms":false}`
	req := httptest.NewRequest(http.MethodPost, "/users/register", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.HandleRegister(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rec.Code)
	}

	var response apiResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("invalid json response: %v", err)
	}

	if response.IntOpCode != 1002 {
		t.Fatalf("expected intOpCode 1002, got %d", response.IntOpCode)
	}
}

func TestHandleRegisterSuccess(t *testing.T) {
	fakeSvc := &fakeRegisterUseCase{result: register.RegisterResult{UserID: "7f99f5bf-3f4a-4e5a-9ef4-4d21cf0c4ca0", Message: "Usuario registrado correctamente"}}
	h := NewWithServices(nil, config.Config{}, fakeSvc)

	body := `{"username":"jperez","fullName":"Juan Perez","email":"juan.perez@example.com","password":"Password123!","confirmPassword":"Password123!","acceptTerms":true}`
	req := httptest.NewRequest(http.MethodPost, "/users/register", strings.NewReader(body))
	rec := httptest.NewRecorder()

	h.HandleRegister(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d", rec.Code)
	}

	var response apiResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("invalid json response: %v", err)
	}

	if response.IntOpCode != 0 {
		t.Fatalf("expected intOpCode 0, got %d", response.IntOpCode)
	}

	if len(response.Data) != 1 {
		t.Fatalf("expected data length 1, got %d", len(response.Data))
	}

	if response.Data[0]["userId"] == "" {
		t.Fatalf("expected userId in response")
	}

	if fakeSvc.receivedReq.FullName != "Juan Perez" {
		t.Fatalf("expected fullName to be passed to use case")
	}
}
