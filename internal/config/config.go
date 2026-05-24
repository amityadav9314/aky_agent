package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type EnvKey string

const (
	ServerPort       EnvKey = "SERVER_PORT"
	LLMActive        EnvKey = "LLM_ACTIVE"
	LLMURL           EnvKey = "LLM_URL"
	LLMAPIKey        EnvKey = "LLM_API_KEY"
	LLMModel         EnvKey = "LLM_MODEL"
	LLMTryCount      EnvKey = "LLM_TRY_COUNT"
	TavilyAPIKey     EnvKey = "TAVILY_API_KEY"
	TavilyMCP        EnvKey = "TAVILY_MCP"
	SessionDir       EnvKey = "SESSION_DIR"
	MemoryDir        EnvKey = "MEMORY_DIR"
	SummarizeAfter   EnvKey = "SUMMARIZE_AFTER_TURN"
	FileLockStrategy EnvKey = "LOCK_STRATEGY"
	GRPCPort         EnvKey = "GRPC_PORT"
	MPCServersKey    EnvKey = "MPC_SERVERS"
)

type MCPServerConfig struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

type Config struct {
	Server     ServerConfig
	LLM        LLMConfig
	Tavily     TavilyConfig
	Session    SessionConfig
	Memory     MemoryConfig
	MPCServers []MCPServerConfig
}

type ServerConfig struct {
	Port     string
	GRPCPort string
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
	MCPURL string
}

type LockStrategy string

const (
	LockStrategyPerFile LockStrategy = "perfile"
	LockStrategyStriped LockStrategy = "striped"
)

type MemoryConfig struct {
	Dir          string
	LockStrategy LockStrategy
}

type SessionConfig struct {
	Dir            string
	SummarizeAfter int
	LockStrategy   LockStrategy
}

func Load() (*Config, error) {
	cfg := &Config{
		Server: ServerConfig{
			Port:     envOrDefault(ServerPort, "8080"),
			GRPCPort: envOrDefault(GRPCPort, "8081"),
		},
		LLM: LLMConfig{
			Active:   envOrDefault(LLMActive, "gemma"),
			URL:      envOrPanic(LLMURL),
			APIKey:   envOrPanic(LLMAPIKey),
			Model:    envOrPanic(LLMModel),
			MaxTries: envIntOrDefault(LLMTryCount, 5),
		},
		Tavily: TavilyConfig{
			APIKey: envOrPanic(TavilyAPIKey),
			MCPURL: envOrDefault(TavilyMCP, ""),
		},

		Session: SessionConfig{
			Dir:            envOrDefault(SessionDir, "data/session"),
			SummarizeAfter: envIntOrDefault(SummarizeAfter, 0),
			LockStrategy:   LockStrategy(envOrDefault(FileLockStrategy, string(LockStrategyStriped))),
		},
		Memory: MemoryConfig{
			Dir:          envOrDefault(MemoryDir, "data/memory"),
			LockStrategy: LockStrategy(envOrDefault(FileLockStrategy, string(LockStrategyStriped))),
		},
		MPCServers: func() []MCPServerConfig {
			val := os.Getenv(string(MPCServersKey))
			if val == "" {
				return []MCPServerConfig{}
			}
			var res []MCPServerConfig
			// Attempt to unmarshal as JSON array
			if err := json.Unmarshal([]byte(val), &res); err != nil {
				// Fallback: treat as comma-separated URLs
				parts := strings.Split(val, ",")
				for _, part := range parts {
					part = strings.TrimSpace(part)
					if part != "" {
						res = append(res, MCPServerConfig{URL: part})
					}
				}
			}
			return res
		}(),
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
	switch c.Session.LockStrategy {
	case LockStrategyPerFile, LockStrategyStriped:
	default:
		return fmt.Errorf("config: LOCK_STRATEGY must be %q or %q, got %q",
			LockStrategyPerFile, LockStrategyStriped, c.Session.LockStrategy)
	}
	return nil
}

func envOrPanic(key EnvKey) string {
	if v := os.Getenv(string(key)); v != "" {
		return v
	}
	panic(fmt.Sprintf("envOrPanic(%s): environment variable not set", key))
}

func envOrDefault(key EnvKey, fallback string) string {
	if v := os.Getenv(string(key)); v != "" {
		return v
	}
	return fallback
}

func envIntOrDefault(key EnvKey, fallback int) int {
	v := os.Getenv(string(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}
