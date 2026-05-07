package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	Server  ServerConfig
	LLM     LLMConfig
	Tavily  TavilyConfig
	Session SessionConfig
}

type ServerConfig struct {
	Port string
}

type LLMConfig struct {
	Active   string
	URL      string
	APIKey   string
	Model    string
	MaxTries int
}

type TavilyConfig struct {
	APIKey string
}

type SessionConfig struct {
	Dir              string
	SummarizeAfter   int
}

func Load() (*Config, error) {
	cfg := &Config{
		Server: ServerConfig{
			Port: envOrDefault("SERVER_PORT", "8080"),
		},
		LLM: LLMConfig{
			Active:   envOrDefault("LLM_ACTIVE", "gemma"),
			URL:      os.Getenv("LLM_URL"),
			APIKey:   os.Getenv("LLM_API_KEY"),
			Model:    os.Getenv("LLM_MODEL"),
			MaxTries: envIntOrDefault("LLM_TRY_COUNT", 5),
		},
		Tavily: TavilyConfig{
			APIKey: os.Getenv("TAVILY_API_KEY"),
		},
		Session: SessionConfig{
			Dir:            envOrDefault("SESSION_DIR", "data/session"),
			SummarizeAfter: envIntOrDefault("SUMMARIZE_AFTER_TURN", 0),
		},
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

func (c *Config) validate() error {
	if c.LLM.URL == "" {
		return fmt.Errorf("config: LLM_URL is required")
	}
	if c.LLM.APIKey == "" {
		return fmt.Errorf("config: LLM_API_KEY is required")
	}
	if c.LLM.Model == "" {
		return fmt.Errorf("config: LLM_MODEL is required")
	}
	return nil
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envIntOrDefault(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}
