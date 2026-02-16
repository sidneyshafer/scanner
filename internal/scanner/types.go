package scanner

import "time"

// FileInfo holds metadata collected for every file encountered.
type FileInfo struct {
	Path       string    `json:"path"`
	Name       string    `json:"name"`
	SizeBytes  int64     `json:"size_bytes"`
	SHA256     string    `json:"sha256,omitempty"`
	ModTime    time.Time `json:"mod_time"`
	IsSymlink  bool      `json:"is_symlink"`
	HashError  string    `json:"hash_error,omitempty"`
}

// ScanResult is the complete output of a scan run.
type ScanResult struct {
	RootPath       string     `json:"root_path"`
	TotalFiles     int        `json:"total_files"`
	TotalDirs      int        `json:"total_dirs"`
	SkippedDirs    int        `json:"skipped_dirs"`
	PermErrors     int        `json:"permission_errors"`
	Files          []FileInfo `json:"files"`
	Duration       string     `json:"duration"`
	ScannedAt      time.Time  `json:"scanned_at"`
}
