package routes

import (
	"testing"

	"users/internal/config"
	"users/internal/handlers"
)

func TestBuildMuxDoesNotPanic(t *testing.T) {
	cfg := config.Config{
		JWTSecret:   "test-secret",
		JWTIssuer:   "users-service",
		JWTAudience: "erp-clients",
	}

	h := handlers.NewWithServices(nil, cfg, nil)

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("BuildMux panic: %v", r)
		}
	}()

	mux := BuildMux(h, cfg)
	if mux == nil {
		t.Fatal("expected non-nil mux")
	}
}
