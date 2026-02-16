package config

import (
	"fmt"
	"os"
	"runtime"

	"gopkg.in/yaml.v3"
)

// Config holds all configuration for the scanner application.
type Config struct {
	Scanner  ScannerConfig  `yaml:"scanner"`
	Analyzer AnalyzerConfig `yaml:"analyzer"`
	Reporter ReporterConfig `yaml:"reporter"`
	Logger   LoggerConfig   `yaml:"logger"`
}

// ScannerConfig controls the file scanning behavior.
type ScannerConfig struct {
	// RootPath is the top-level directory to scan (default: C:\Users).
	RootPath string `yaml:"root_path"`

	// MaxWorkers is the number of concurrent hashing goroutines.
	MaxWorkers int `yaml:"max_workers"`

	// CPUPercentLimit caps CPU usage (0.0–1.0). Default: 0.5 (50%).
	CPUPercentLimit float64 `yaml:"cpu_percent_limit"`

	// IgnoredDirs is a list of directory names to skip during scanning.
	IgnoredDirs []string `yaml:"ignored_dirs"`

	// FollowSymlinks controls whether symbolic links are followed.
	FollowSymlinks bool `yaml:"follow_symlinks"`
}

// AnalyzerConfig controls the analysis rules.
type AnalyzerConfig struct {
	// LargeFileSizeBytes is the threshold in bytes for flagging large files.
	LargeFileSizeBytes int64 `yaml:"large_file_size_bytes"`

	// MinDuplicateSize skips hashing files smaller than this (bytes).
	MinDuplicateSize int64 `yaml:"min_duplicate_size"`
}

// ReporterConfig controls output behavior.
type ReporterConfig struct {
	// JSONOutputPath is the file path for the JSON report.
	JSONOutputPath string `yaml:"json_output_path"`

	// PrintToConsole enables console output.
	PrintToConsole bool `yaml:"print_to_console"`
}

// LoggerConfig controls structured logging.
type LoggerConfig struct {
	// Level is the minimum log level: debug, info, warn, error.
	Level string `yaml:"level"`

	// OutputPath is the log file path. Use "stdout" for console.
	OutputPath string `yaml:"output_path"`
}

// DefaultConfig returns sensible defaults for Windows scanning.
func DefaultConfig() *Config {
	numCPU := runtime.NumCPU()
	workers := numCPU / 2
	if workers < 1 {
		workers = 1
	}

	return &Config{
		Scanner: ScannerConfig{
			RootPath:        `C:\Users`,
			MaxWorkers:      workers,
			CPUPercentLimit: 0.5,
			IgnoredDirs: []string{
				"AppData",
				"Application Data",
				"Local Settings",
				"$Recycle.Bin",
				"System Volume Information",
				"ProgramData",
				"Windows",
				"node_modules",
				".git",
				".vs",
				"__pycache__",
			},
			FollowSymlinks: false,
		},
		Analyzer: AnalyzerConfig{
			LargeFileSizeBytes: 500 * 1024 * 1024, // 500 MB
			MinDuplicateSize:   1,                  // hash all files ≥ 1 byte
		},
		Reporter: ReporterConfig{
			JSONOutputPath: "scan_results.json",
			PrintToConsole: true,
		},
		Logger: LoggerConfig{
			Level:      "info",
			OutputPath: "scanner.log",
		},
	}
}

// Load reads a YAML config file and merges it with defaults.
// If the file does not exist, defaults are used.
func Load(path string) (*Config, error) {
	cfg := DefaultConfig()

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, fmt.Errorf("reading config file: %w", err)
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parsing config file: %w", err)
	}

	// Validate
	if cfg.Scanner.MaxWorkers < 1 {
		cfg.Scanner.MaxWorkers = 1
	}
	if cfg.Scanner.CPUPercentLimit <= 0 || cfg.Scanner.CPUPercentLimit > 1.0 {
		cfg.Scanner.CPUPercentLimit = 0.5
	}
	if cfg.Analyzer.LargeFileSizeBytes <= 0 {
		cfg.Analyzer.LargeFileSizeBytes = 500 * 1024 * 1024
	}

	return cfg, nil
}
