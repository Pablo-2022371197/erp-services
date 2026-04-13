package config

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	Port              string
	DBHost            string
	DBPort            string
	DBUser            string
	DBPassword        string
	DBName            string
	DBSSLMode         string
	JWTSecret         string
	JWTIssuer         string
	JWTAudience       string
	JWTAccessMinutes  int
	JWTRefreshMinutes int
	JWTCookieSecure   bool
}

func Load() Config {
	_ = godotenv.Load()

	return Config{
		Port:              getEnv("APP_PORT", ""),
		DBHost:            getEnv("DB_HOST", ""),
		DBPort:            getEnv("DB_PORT", ""),
		DBUser:            getEnv("DB_USER", ""),
		DBPassword:        getEnv("DB_PASSWORD", ""),
		DBName:            getEnv("DB_NAME", ""),
		DBSSLMode:         getEnv("DB_SSLMODE", "disable"),
		JWTSecret:         getEnv("JWT_SECRET", "defaultsecret"),
		JWTIssuer:         getEnv("JWT_ISSUER", "users-service,groups-service"),
		JWTAudience:       getEnv("JWT_AUDIENCE", "erp-clients"),
		JWTAccessMinutes:  getEnvInt("JWT_ACCESS_MINUTES", 15),
		JWTRefreshMinutes: getEnvInt("JWT_REFRESH_MINUTES", 10080),
		JWTCookieSecure:   getEnvBool("JWT_COOKIE_SECURE", true),
	}
}

func getEnv(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

func getEnvInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}

	return parsed
}

func getEnvBool(key string, fallback bool) bool {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}

	return parsed
}
