package config

import (
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	AppName         string
	AppEnv          string
	Port            string
	JWTSecret       string
	CORSOrigins     []string
	DBDriver        string
	DBSQLitePath    string
	DBHost          string
	DBPort          string
	DBUser          string
	DBPassword      string
	DBName          string
	DBSSLMode       string
	StorageDriver   string
	StorageLocalDir string
	PublicAPIURL     string
	PublicWebURL     string
	AccurateMode     string
	AccurateAgentKey string
}

func Load() *Config {
	_ = godotenv.Load()

	originsRaw := getEnv("CORS_ORIGINS", "http://localhost:3000,http://127.0.0.1:3000")
	var origins []string
	for _, o := range strings.Split(originsRaw, ",") {
		o = strings.TrimSpace(o)
		if o != "" {
			origins = append(origins, o)
		}
	}

	return &Config{
		AppName:         getEnv("APP_NAME", "Santani SFA API"),
		AppEnv:          getEnv("APP_ENV", "development"),
		Port:            getEnv("PORT", "8080"),
		JWTSecret:       getEnv("JWT_SECRET", "santani-sfa-dev-jwt-secret-2026"),
		CORSOrigins:     origins,
		DBDriver:        getEnv("DB_DRIVER", "sqlite"),
		DBSQLitePath:    getEnv("DB_SQLITE_PATH", "./storage/santani_sfa.db"),
		DBHost:          getEnv("DB_HOST", "localhost"),
		DBPort:          getEnv("DB_PORT", "5434"),
		DBUser:          getEnv("DB_USER", "postgres"),
		DBPassword:      getEnv("DB_PASSWORD", "postgres"),
		DBName:          getEnv("DB_NAME", "santani_sfa"),
		DBSSLMode:       getEnv("DB_SSLMODE", "disable"),
		StorageDriver:   getEnv("STORAGE_DRIVER", "local"),
		StorageLocalDir: getEnv("STORAGE_LOCAL_DIR", "./storage"),
		PublicAPIURL:     strings.TrimRight(getEnv("PUBLIC_API_URL", "http://localhost:8080"), "/"),
		PublicWebURL:     strings.TrimRight(getEnv("PUBLIC_WEB_URL", "http://localhost:3000"), "/"),
		AccurateMode:     getEnv("ACCURATE_MODE", "accurate_5_bridge"),
		AccurateAgentKey: getEnv("ACCURATE_AGENT_KEY", "santani-acc5-agent-key-2026"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
