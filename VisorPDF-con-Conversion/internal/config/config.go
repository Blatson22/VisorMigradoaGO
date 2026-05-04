package config

import (
	"os"
	"path/filepath"
)

const MaxUploadBytes = 10 << 30 // 10 GiB (same order as original Flask mapping)

type Config struct {
	SecretKey    string
	InstanceDir  string
	UploadDir    string
	MetadataPath string
	ListenAddr   string
}

func Load() *Config {
	secret := os.Getenv("SECRET_KEY")
	if secret == "" {
		secret = "dev"
	}

	instance := os.Getenv("INSTANCE_PATH")
	if instance == "" {
		wd, err := os.Getwd()
		if err != nil {
			instance = "instance"
		} else {
			instance = filepath.Join(wd, "instance")
		}
	}

	uploadDir := filepath.Join(instance, "uploads")
	metaPath := filepath.Join(instance, "documents.json")

	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = ":5000"
	}

	return &Config{
		SecretKey:    secret,
		InstanceDir:  instance,
		UploadDir:    uploadDir,
		MetadataPath: metaPath,
		ListenAddr:   addr,
	}
}

func (c *Config) EnsureDirs() error {
	if err := os.MkdirAll(c.InstanceDir, 0o755); err != nil {
		return err
	}
	return os.MkdirAll(c.UploadDir, 0o755)
}
