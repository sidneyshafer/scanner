package reporter

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/scanner/internal/analyzer"
	"github.com/scanner/internal/config"
	"github.com/scanner/internal/scanner"

	"go.uber.org/zap"
)

// Reporter writes scan results to console and/or JSON file.
// It never modifies or deletes scanned files.
type Reporter struct {
	cfg config.ReporterConfig
	log *zap.Logger
}

// New creates a Reporter.
func New(cfg config.ReporterConfig, log *zap.Logger) *Reporter {
	return &Reporter{cfg: cfg, log: log}
}

// Generate produces the full report from scan and analysis results.
func (r *Reporter) Generate(sr *scanner.ScanResult, ar *analyzer.AnalysisResult) error {
	report := &analyzer.Report{
		ScanResult:  sr,
		Analysis:    ar,
		GeneratedAt: time.Now(),
	}

	if r.cfg.PrintToConsole {
		r.printConsole(sr, ar)
	}

	if r.cfg.JSONOutputPath != "" {
		if err := r.writeJSON(report); err != nil {
			return err
		}
	}

	return nil
}

// printConsole writes a human-readable summary to stdout.
func (r *Reporter) printConsole(sr *scanner.ScanResult, ar *analyzer.AnalysisResult) {
	divider := "════════════════════════════════════════════════════════════"

	fmt.Println()
	fmt.Println(divider)
	fmt.Println("                   FILE SCANNER REPORT")
	fmt.Println(divider)

	// ── Scan Summary ─────────────────────────────────────────────────────
	fmt.Println()
	fmt.Println("  SCAN SUMMARY")
	fmt.Println("  ────────────────────────────────────────────────────────")
	fmt.Printf("  Root Path:          %s\n", sr.RootPath)
	fmt.Printf("  Scanned At:         %s\n", sr.ScannedAt.Format(time.RFC3339))
	fmt.Printf("  Duration:           %s\n", sr.Duration)
	fmt.Printf("  Total Files:        %d\n", sr.TotalFiles)
	fmt.Printf("  Total Directories:  %d\n", sr.TotalDirs)
	fmt.Printf("  Skipped Dirs:       %d\n", sr.SkippedDirs)
	fmt.Printf("  Permission Errors:  %d\n", sr.PermErrors)

	// ── Duplicate Files ──────────────────────────────────────────────────
	fmt.Println()
	fmt.Println("  DUPLICATE FILES")
	fmt.Println("  ────────────────────────────────────────────────────────")
	if len(ar.DuplicateGroups) == 0 {
		fmt.Println("  No duplicates found.")
	} else {
		fmt.Printf("  Duplicate Groups:   %d\n", len(ar.DuplicateGroups))
		fmt.Printf("  Total Duplicates:   %d files\n", ar.TotalDuplicates)
		fmt.Printf("  Wasted Space:       %s\n", formatBytes(ar.WastedBytes))
		fmt.Println()

		limit := 20
		if len(ar.DuplicateGroups) < limit {
			limit = len(ar.DuplicateGroups)
		}
		for i, g := range ar.DuplicateGroups[:limit] {
			fmt.Printf("  [%d] SHA256: %s  |  Size: %s  |  Copies: %d\n",
				i+1, g.SHA256[:16]+"...", formatBytes(g.SizeBytes), g.Count)
			for _, f := range g.Files {
				fmt.Printf("       • %s\n", f.Path)
			}
			fmt.Println()
		}
		if len(ar.DuplicateGroups) > limit {
			fmt.Printf("  ... and %d more groups (see JSON report for full list)\n\n",
				len(ar.DuplicateGroups)-limit)
		}
	}

	// ── Large Files ──────────────────────────────────────────────────────
	fmt.Println("  LARGE FILES (≥ 500 MB)")
	fmt.Println("  ────────────────────────────────────────────────────────")
	if len(ar.LargeFiles) == 0 {
		fmt.Println("  No large files found.")
	} else {
		fmt.Printf("  Large Files Found:  %d\n", ar.TotalLargeFiles)
		fmt.Printf("  Total Size:         %s\n", formatBytes(ar.LargeFilesBytes))
		fmt.Println()

		limit := 30
		if len(ar.LargeFiles) < limit {
			limit = len(ar.LargeFiles)
		}
		for i, f := range ar.LargeFiles[:limit] {
			fmt.Printf("  [%d] %.2f MB  %s\n", i+1, f.SizeMB, f.Path)
		}
		if len(ar.LargeFiles) > limit {
			fmt.Printf("\n  ... and %d more (see JSON report)\n",
				len(ar.LargeFiles)-limit)
		}
	}

	fmt.Println()
	fmt.Println(divider)
	fmt.Println("  NOTE: This tool is READ-ONLY. No files were modified or deleted.")
	fmt.Println(divider)
	fmt.Println()
}

// writeJSON marshals the full report to a JSON file.
func (r *Reporter) writeJSON(report *analyzer.Report) error {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling JSON report: %w", err)
	}

	if err := os.WriteFile(r.cfg.JSONOutputPath, data, 0644); err != nil {
		return fmt.Errorf("writing JSON report to %s: %w", r.cfg.JSONOutputPath, err)
	}

	r.log.Info("JSON report written", zap.String("path", r.cfg.JSONOutputPath))
	fmt.Printf("  JSON report saved to: %s\n\n", r.cfg.JSONOutputPath)
	return nil
}

// formatBytes returns a human-readable byte string.
func formatBytes(b int64) string {
	const (
		KB = 1024
		MB = KB * 1024
		GB = MB * 1024
		TB = GB * 1024
	)
	switch {
	case b >= TB:
		return fmt.Sprintf("%.2f TB", float64(b)/float64(TB))
	case b >= GB:
		return fmt.Sprintf("%.2f GB", float64(b)/float64(GB))
	case b >= MB:
		return fmt.Sprintf("%.2f MB", float64(b)/float64(MB))
	case b >= KB:
		return fmt.Sprintf("%.2f KB", float64(b)/float64(KB))
	default:
		return fmt.Sprintf("%d B", b)
	}
}
