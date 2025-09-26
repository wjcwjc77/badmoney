package dummygw

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// WorkerConfig represents a single worker configuration
type WorkerConfig struct {
	Name    string `yaml:"name"`
	Address string `yaml:"address"`
}

// Config represents the gateway configuration
type Config struct {
	Port    int           `yaml:"port"`
	Workers []WorkerConfig `yaml:"workers"`
}

// LoadConfig loads configuration from a YAML file
func LoadConfig(filename string) (*Config, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var config Config
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	// Validate configuration
	if config.Port <= 0 {
		config.Port = 8080 // Default port
	}

	if len(config.Workers) == 0 {
		return nil, fmt.Errorf("no workers configured")
	}

	// Validate worker addresses
	for i, worker := range config.Workers {
		if worker.Name == "" {
			return nil, fmt.Errorf("worker at index %d has empty name", i)
		}
		if worker.Address == "" {
			return nil, fmt.Errorf("worker '%s' has empty address", worker.Name)
		}
	}

	return &config, nil
}