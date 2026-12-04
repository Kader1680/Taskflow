package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	DatabaseURL     string
	RedisAddr       string
	RedisPassword   string
	WorkerID        string
	Concurrency     int
	HeartbeatSecs   int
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

func Load() Config {
	concurrency, err := strconv.Atoi(getOr("WORKER_CONCURRENCY", "4"))
	if err != nil {
		panic("WORKER_CONCURRENCY must be an integer: " + err.Error())
	}
	heartbeat, err := strconv.Atoi(getOr("WORKER_HEARTBEAT_SECONDS", "10"))
	if err != nil {
		panic("WORKER_HEARTBEAT_SECONDS must be an integer: " + err.Error())
	}

	hostname, _ := os.Hostname()
	workerID := getOr("WORKER_ID", hostname)
	if workerID == "" {
		workerID = fmt.Sprintf("worker-%d", os.Getpid())
	}

	return Config{
		DatabaseURL:   mustGet("DATABASE_URL"),
		RedisAddr:     mustGet("REDIS_ADDR"),
		RedisPassword: getOr("REDIS_PASSWORD", ""),
		WorkerID:      workerID,
		Concurrency:   concurrency,
		HeartbeatSecs: heartbeat,
		Env:           getOr("APP_ENV", "development"),
	}
}
