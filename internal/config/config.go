package config

import (
	"fmt"
	"net/url"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	BaseURL string
	APIKey  string
	Model   string
}

func Load() (*Config, error) {
	// Attempt to load .env, but don't fail if it's missing (might be in system env)
	_ = godotenv.Load()
	apiKey := os.Getenv("GROQ_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("GROQ_API_KEY environment variable is not set")
	}
	model := os.Getenv("MODEL")
	if model == "" {
		model = "openai/gpt-oss-120b"
	}
	baseURL := os.Getenv("GROQ_BASE_URL")
	if baseURL == "" {
		baseURL = "https://api.groq.com/openai/v1"
	}
	u, err := url.Parse(baseURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, fmt.Errorf("invalid GROQ_BASE_URL %q: must be an https URL with a host", baseURL)
	}
	return &Config{
		APIKey:  apiKey,
		BaseURL: baseURL,
		Model:   model,
	}, nil
}
