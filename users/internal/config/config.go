package config

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	Port                         string
	DBHost                       string
	DBPort                       string
	DBUser                       string
	DBPassword                   string
	DBName                       string
	DBSSLMode                    string
	CORSAllowedOrigin            string
	JWTSecret                    string
	JWTIssuer                    string
	JWTAudience                  string
	JWTAccessMinutes             int
	JWTRefreshMinutes            int
	JWTCookieSecure              bool
	JWTCookieSameSite            string
	PasswordResetExpiresMinutes  int
	PasswordRecoveryAppName      string
	PasswordRecoveryTemplatePath string
	SMTPHost                     string
	SMTPPort                     string
	SMTPUser                     string
	SMTPPassword                 string
	SMTPFrom                     string
}

func Load() Config {
	_ = godotenv.Load()

	return Config{
		Port:                         getEnv("APP_PORT", "8080"),
		DBHost:                       getEnv("DB_HOST", ""),
		DBPort:                       getEnv("DB_PORT", ""),
		DBUser:                       getEnv("DB_USER", ""),
		DBPassword:                   getEnv("DB_PASSWORD", ""),
		DBName:                       getEnv("DB_NAME", ""),
		DBSSLMode:                    getEnv("DB_SSLMODE", "disable"),
		CORSAllowedOrigin:            getEnv("CORS_ALLOWED_ORIGIN", "http://localhost:4200"),
		JWTSecret:                    getEnv("JWT_SECRET", "defaultsecret"),
		JWTIssuer:                    getEnv("JWT_ISSUER", "users-service"),
		JWTAudience:                  getEnv("JWT_AUDIENCE", "erp-clients"),
		JWTAccessMinutes:             getEnvInt("JWT_ACCESS_MINUTES", 15),
		JWTRefreshMinutes:            getEnvInt("JWT_REFRESH_MINUTES", 10080),
		JWTCookieSecure:              getEnvBool("JWT_COOKIE_SECURE", false),
		JWTCookieSameSite:            getEnv("JWT_COOKIE_SAMESITE", "lax"),
		PasswordResetExpiresMinutes:  getEnvInt("PASSWORD_RESET_EXPIRES_MINUTES", 15),
		PasswordRecoveryAppName:      getEnv("PASSWORD_RECOVERY_APP_NAME", "Sistema ERP"),
		PasswordRecoveryTemplatePath: getEnv("PASSWORD_RECOVERY_TEMPLATE_PATH", "docs/microservicios/users-password-recovery-email-template.html"),
		SMTPHost:                     getEnv("SMTP_HOST", ""),
		SMTPPort:                     getEnv("SMTP_PORT", "587"),
		SMTPUser:                     getEnv("SMTP_USER", ""),
		SMTPPassword:                 getEnv("SMTP_PASSWORD", ""),
		SMTPFrom:                     getEnv("SMTP_FROM", ""),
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
