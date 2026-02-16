package analyzer

import (
	"time"

	"github.com/scanner/internal/scanner"
)

// DuplicateGroup holds a set of files that share the same SHA-256 hash.
type DuplicateGroup struct {
	SHA256     string              `json:"sha256"`
	SizeBytes  int64               `json:"size_bytes"`
	Count      int                 `json:"count"`
	Files      []DuplicateFileRef  `json:"files"`
}

// DuplicateFileRef is a lightweight reference to a duplicate file.
type DuplicateFileRef struct {
	Path    string    `json:"path"`
	ModTime time.Time `json:"mod_time"`
}

// LargeFile represents a file exceeding the size threshold.
type LargeFile struct {
	Path      string    `json:"path"`
	SizeBytes int64     `json:"size_bytes"`
	SizeMB    float64   `json:"size_mb"`
	SHA256    string    `json:"sha256,omitempty"`
	ModTime   time.Time `json:"mod_time"`
}

// AnalysisResult contains all findings from the analysis phase.
type AnalysisResult struct {
	TotalFilesAnalyzed int              `json:"total_files_analyzed"`
	DuplicateGroups    []DuplicateGroup `json:"duplicate_groups"`
	TotalDuplicates    int              `json:"total_duplicates"`
	WastedBytes        int64            `json:"wasted_bytes"`
	LargeFiles         []LargeFile      `json:"large_files"`
	TotalLargeFiles    int              `json:"total_large_files"`
	LargeFilesBytes    int64            `json:"large_files_total_bytes"`
}

// Report is the full combined output written to JSON and console.
type Report struct {
	ScanResult   *scanner.ScanResult `json:"scan_result"`
	Analysis     *AnalysisResult     `json:"analysis"`
	GeneratedAt  time.Time           `json:"generated_at"`
}
