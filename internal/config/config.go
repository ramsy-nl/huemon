package config

import (
	"encoding/json"
	"fmt"
	"os"
)

type Bridge struct {
	Name   string `json:"name"`
	IP     string `json:"ip"`
	AppKey string `json:"app_key"`
}

type Config struct {
	PollIntervalSeconds int      `json:"poll_interval_seconds"`
	Bridges             []Bridge `json:"bridges"`
}

const DefaultPath = "config.json"

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if c.PollIntervalSeconds == 0 {
		c.PollIntervalSeconds = 30
	}
	return &c, nil
}

func Save(path string, c *Config) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}
