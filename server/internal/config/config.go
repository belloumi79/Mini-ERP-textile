// Package config lit la configuration depuis l'environnement (et un fichier .env optionnel).
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	Port           string
	DatabaseURL    string
	JWTSecret      []byte
	AccessTTL      time.Duration
	RefreshTTL     time.Duration
	AdminUsername  string
	AdminPassword  string
	MigrationsDir  string // vide = scripts embarqués dans le binaire
	AllowedOrigins string
}

// Load lit .env (s'il existe, à côté de l'exécutable ou dans le dossier courant) puis l'environnement.
func Load() (*Config, error) {
	_ = godotenv.Load()

	c := &Config{
		Port:           env("PORT", "8080"),
		DatabaseURL:    os.Getenv("DATABASE_URL"),
		JWTSecret:      []byte(os.Getenv("JWT_SECRET")),
		AdminUsername:  env("ADMIN_USERNAME", "admin"),
		AdminPassword:  os.Getenv("ADMIN_PASSWORD"),
		MigrationsDir:  os.Getenv("MIGRATIONS_DIR"),
		AllowedOrigins: env("ALLOWED_ORIGINS", "*"),
	}
	var err error
	if c.AccessTTL, err = minutes("ACCESS_TOKEN_MINUTES", 15); err != nil {
		return nil, err
	}
	if c.RefreshTTL, err = minutes("REFRESH_TOKEN_MINUTES", 60*24*7); err != nil {
		return nil, err
	}
	if c.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL manquant (ex. postgres://erp:motdepasse@localhost:5432/textile_erp)")
	}
	if len(c.JWTSecret) < 32 {
		return nil, fmt.Errorf("JWT_SECRET doit contenir au moins 32 caractères")
	}
	return c, nil
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func minutes(k string, def int) (time.Duration, error) {
	v := os.Getenv(k)
	if v == "" {
		return time.Duration(def) * time.Minute, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s invalide: %q", k, v)
	}
	return time.Duration(n) * time.Minute, nil
}
