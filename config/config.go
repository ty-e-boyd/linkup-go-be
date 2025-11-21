package config

import (
	"log"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL string
	ServerPort  string
	Environment string
	JWTSecret   string

	// Google OAuth configs
	GoogleClientID     string
	GoogleClientSecret string
	GoogleRedirectURI  string

	// Twilio configs
	TwilioAccountSID  string
	TwilioAuthToken   string
	TwilioPhoneNumber string

	// Web Push VAPID configs
	VAPIDPublicKey  string
	VAPIDPrivateKey string
	VAPIDSubject    string

	// Frontend URL for magic links
	FrontendURL string

	// Encryption key for sensitive data
	EncryptionKey string
}

var AppConfig *Config

// Load reads environment variables and populates the Config struct
func Load() *Config {
	// Load .env file if it exists (development)
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using system environment variables")
	}

	AppConfig = &Config{
		DatabaseURL: getEnv("DATABASE_URL", "postgres://localhost/linkup?sslmode=disable"),
		ServerPort:  getEnv("SERVER_PORT", "8080"),
		Environment: getEnv("ENVIRONMENT", "development"),
		JWTSecret:   getEnv("JWT_SECRET", "change-me-in-production"),

		GoogleClientID:     getEnv("GOOGLE_CLIENT_ID", ""),
		GoogleClientSecret: getEnv("GOOGLE_CLIENT_SECRET", ""),
		GoogleRedirectURI:  getEnv("GOOGLE_REDIRECT_URI", "http://localhost:8080/api/v1/auth/google/callback"),

		TwilioAccountSID:  getEnv("TWILIO_ACCOUNT_SID", ""),
		TwilioAuthToken:   getEnv("TWILIO_AUTH_TOKEN", ""),
		TwilioPhoneNumber: getEnv("TWILIO_PHONE_NUMBER", ""),

		VAPIDPublicKey:  getEnv("VAPID_PUBLIC_KEY", ""),
		VAPIDPrivateKey: getEnv("VAPID_PRIVATE_KEY", ""),
		VAPIDSubject:    getEnv("VAPID_SUBJECT", "mailto:support@linkup.app"),

		FrontendURL: getEnv("FRONTEND_URL", "http://localhost:5173"),

		EncryptionKey: getEnv("ENCRYPTION_KEY", "change-me-32-byte-key-for-aes!"),
	}

	return AppConfig
}

// getEnv retrieves an environment variable or returns a default value
func getEnv(key, defaultValue string) string {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	return value
}
