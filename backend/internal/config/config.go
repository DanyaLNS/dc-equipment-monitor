package config

import (
	"os"
)

type Config struct {
	DatabaseURL string
	HTTPAddr    string
	// CookieSecure activa la bandera Secure en la cookie de sesión (true en producción).
	CookieSecure bool
}

func Load() Config {
	loadDotEnv()
	return Config{
		DatabaseURL:  os.Getenv("DATABASE_URL"),
		HTTPAddr:     env("HTTP_ADDR", ":8081"),
		CookieSecure: env("COOKIE_SECURE", "true") == "true",
	}
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
