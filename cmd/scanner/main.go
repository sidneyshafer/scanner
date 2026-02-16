package main

import (
	"flag"
	"fmt"
	"os"

	"go.uber.org/zap"

	"github.com/scanner/internal/analyzer"
	"github.com/scanner/internal/config"
	"github.com/scanner/internal/logger"
	"github.com/scanner/internal/reporter"
	"github.com/scanner/internal/scanner"
)

const version = "1.0.0"

func main() {
	// ── CLI Flags ─────────────────────────────────────────────────────────
	configPath := flag.String("config", "config.yaml", "Path to YAML configuration file")
	showVersion := flag.Bool("version", false, "Show version and exit")
	rootOverride := flag.String("root", "", "Override scan root path (default from config)")
	jsonOverride := flag.String("output", "", "Override JSON output path (default from config)")
	flag.Parse()

	if *showVersion {
		fmt.Printf("scanner v%s\n", version)
		os.Exit(0)
	}

	// ── Load Configuration ─────────────────────────────────────────────
	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading config: %v\n", err)
		os.Exit(1)
	}

	// Apply CLI overrides.
	if *rootOverride != "" {
		cfg.Scanner.RootPath = *rootOverride
	}
	if *jsonOverride != "" {
		cfg.Reporter.JSONOutputPath = *jsonOverride
	}

	// ── Initialize Logger ──────────────────────────────────────────────
	log, err := logger.New(cfg.Logger)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error initializing logger: %v\n", err)
		os.Exit(1)
	}
	defer log.Sync()

	log.Info("scanner starting",
		zap.String("version", version),
		zap.String("root", cfg.Scanner.RootPath),
	)

	// ── Phase 1: Scan ──────────────────────────────────────────────────
	fmt.Println("Starting scan of", cfg.Scanner.RootPath, "...")
	fmt.Println("This is a READ-ONLY operation. No files will be modified or deleted.")
	fmt.Println()

	sc := scanner.New(cfg.Scanner, log)
	scanResult, err := sc.Run()
	if err != nil {
		log.Error("scan failed", zap.Error(err))
		fmt.Fprintf(os.Stderr, "Scan failed: %v\n", err)
		os.Exit(1)
	}

	// ── Phase 2: Analyze ───────────────────────────────────────────────
	az := analyzer.New(cfg.Analyzer, log)
	analysisResult := az.Analyze(scanResult)

	// ── Phase 3: Report ────────────────────────────────────────────────
	rp := reporter.New(cfg.Reporter, log)
	if err := rp.Generate(scanResult, analysisResult); err != nil {
		log.Error("report generation failed", zap.Error(err))
		fmt.Fprintf(os.Stderr, "Report generation failed: %v\n", err)
		os.Exit(1)
	}

	log.Info("scanner finished successfully")
}
