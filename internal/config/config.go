package config

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
)

// Config 保存服务运行所需的全部配置，均可通过环境变量覆盖。
type Config struct {
	Addr          string
	DBPath        string
	PluginDir     string
	JWTSecret     string
	SecretKey     []byte
	AdminPassword string
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func Load() *Config {
	addr := env("OPS_ADDR", ":8080")
	dbPath := env("OPS_DB", "data/ops.db")
	if abs, err := filepath.Abs(dbPath); err == nil {
		dbPath = abs
	}
	_ = os.MkdirAll(filepath.Dir(dbPath), 0o755)

	pluginDir := env("OPS_PLUGIN_DIR", "")
	if pluginDir == "" {
		pluginDir = filepath.Join(filepath.Dir(dbPath), "plugins")
	}
	if abs, err := filepath.Abs(pluginDir); err == nil {
		pluginDir = abs
	}
	_ = os.MkdirAll(pluginDir, 0o755)

	secretKey := env("OPS_SECRET_KEY", "opsdeck-dev-encrypt-key-change-me")
	sum := sha256.Sum256([]byte(secretKey))

	return &Config{
		Addr:          addr,
		DBPath:        dbPath,
		PluginDir:     pluginDir,
		JWTSecret:     env("OPS_JWT_SECRET", "opsdeck-dev-jwt-secret-change-me"),
		SecretKey:     sum[:],
		AdminPassword: env("OPS_ADMIN_PASSWORD", "admin123"),
	}
}
