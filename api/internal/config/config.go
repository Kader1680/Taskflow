package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds every externally-tunable setting for the API service.
// Everything comes from the environment so the same binary behaves correctly
// in Docker Compose, Kind, or a developer's shell.
type Config struct {
	Port            string
	DatabaseURL     string
	RedisAddr       string
	RedisPassword   string
	JWTSecret       string
	JWTExpiry       time.Duration
	ShutdownTimeout time.Duration
	Env             string
}

func mustGet(key string) string {
	v := os.Getenv(key)
	if v == "" {
		panic(fmt.Sprintf("required environment variable %s is not set", key))
	}
	return v
}

func getOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// Load reads configuration from the environment. It panics on missing
// required values intentionally: a service that starts with half-correct
// config is more dangerous than one that fails fast at boot.
func Load() Config {
	jwtExpirySeconds, err := strconv.Atoi(getOr("JWT_EXPIRY_SECONDS", "3600"))
	if err != nil {
		panic("JWT_EXPIRY_SECONDS must be an integer: " + err.Error())
	}

	shutdownSeconds, err := strconv.Atoi(getOr("SHUTDOWN_TIMEOUT_SECONDS", "15"))
	if err != nil {
		panic("SHUTDOWN_TIMEOUT_SECONDS must be an integer: " + err.Error())
	}

	return Config{
		Port:            getOr("PORT", "8080"),
		DatabaseURL:     mustGet("DATABASE_URL"),
		RedisAddr:       mustGet("REDIS_ADDR"),
		RedisPassword:   getOr("REDIS_PASSWORD", ""),
		JWTSecret:       mustGet("JWT_SECRET"),
		JWTExpiry:       time.Duration(jwtExpirySeconds) * time.Second,
		ShutdownTimeout: time.Duration(shutdownSeconds) * time.Second,
		Env:             getOr("APP_ENV", "development"),
	}
}
