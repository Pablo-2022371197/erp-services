package main

import (
	"errors"
	"log"
	"net/http"
	"time"

	"users/internal/config"
	"users/internal/database"
	"users/internal/handlers"
	"users/internal/middleware"
	"users/internal/routes"
)

func main() {
	cfg := config.Load()

	db, err := database.Connect(cfg)
	if err != nil {
		log.Fatalf("no se pudo conectar a DB: %v", err)
	}
	defer db.Close()

	if err := database.EnsureSchema(db); err != nil {
		log.Fatalf("no se pudo crear/validar el esquema: %v", err)
	}

	h := handlers.New(db, cfg)
	mux := routes.BuildMux(h, cfg)

	server := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      middleware.CORS(cfg.CORSAllowedOrigin, mux),
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 5 * time.Second,
		IdleTimeout:  30 * time.Second,
	}

	log.Printf("Users service escuchando en puerto %s", cfg.Port)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("error en servidor HTTP: %v", err)
	}
}
