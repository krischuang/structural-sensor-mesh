package config

import "os"

type Config struct {
	DatabaseURL string
	GRPCAddr    string
}

func Load() Config {
	return Config{
		DatabaseURL: getenv("DATABASE_URL", "postgres://sensormesh:sensormesh@localhost:5432/sensormesh?sslmode=disable"),
		GRPCAddr:    getenv("GRPC_ADDR", ":9090"),
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
