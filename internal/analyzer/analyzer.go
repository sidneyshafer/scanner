package analyzer

import (
	"sort"

	"github.com/scanner/internal/config"
	"github.com/scanner/internal/scanner"

	"go.uber.org/zap"
)

// Analyzer inspects scan results to find duplicates and large files.
// It performs no file-system operations — purely in-memory analysis.
type Analyzer struct {
	cfg config.AnalyzerConfig
	log *zap.Logger
}

// New creates an Analyzer.
func New(cfg config.AnalyzerConfig, log *zap.Logger) *Analyzer {
	return &Analyzer{cfg: cfg, log: log}
}

// Analyze processes the scan result and returns findings.
func (a *Analyzer) Analyze(sr *scanner.ScanResult) *AnalysisResult {
	a.log.Info("starting analysis",
		zap.Int("files", len(sr.Files)),
		zap.Int64("large_threshold_bytes", a.cfg.LargeFileSizeBytes),
	)

	result := &AnalysisResult{
		TotalFilesAnalyzed: len(sr.Files),
	}

	// ── Duplicate detection ───────────────────────────────────────────────
	hashMap := make(map[string][]scanner.FileInfo)
	for _, f := range sr.Files {
		if f.SHA256 == "" {
			continue // skip files that couldn't be hashed
		}
		if f.SizeBytes < a.cfg.MinDuplicateSize {
			continue
		}
		hashMap[f.SHA256] = append(hashMap[f.SHA256], f)
	}

	for hash, files := range hashMap {
		if len(files) < 2 {
			continue
		}
		group := DuplicateGroup{
			SHA256:    hash,
			SizeBytes: files[0].SizeBytes,
			Count:     len(files),
		}
		for _, f := range files {
			group.Files = append(group.Files, DuplicateFileRef{
				Path:    f.Path,
				ModTime: f.ModTime,
			})
		}
		// Wasted space = (count - 1) * size (one copy is kept).
		result.WastedBytes += int64(len(files)-1) * files[0].SizeBytes
		result.TotalDuplicates += len(files)
		result.DuplicateGroups = append(result.DuplicateGroups, group)
	}

	// Sort duplicates by wasted space descending.
	sort.Slice(result.DuplicateGroups, func(i, j int) bool {
		wi := int64(result.DuplicateGroups[i].Count-1) * result.DuplicateGroups[i].SizeBytes
		wj := int64(result.DuplicateGroups[j].Count-1) * result.DuplicateGroups[j].SizeBytes
		return wi > wj
	})

	// ── Large file detection ──────────────────────────────────────────────
	for _, f := range sr.Files {
		if f.SizeBytes >= a.cfg.LargeFileSizeBytes {
			result.LargeFiles = append(result.LargeFiles, LargeFile{
				Path:      f.Path,
				SizeBytes: f.SizeBytes,
				SizeMB:    float64(f.SizeBytes) / (1024 * 1024),
				SHA256:    f.SHA256,
				ModTime:   f.ModTime,
			})
			result.LargeFilesBytes += f.SizeBytes
		}
	}
	result.TotalLargeFiles = len(result.LargeFiles)

	// Sort large files by size descending.
	sort.Slice(result.LargeFiles, func(i, j int) bool {
		return result.LargeFiles[i].SizeBytes > result.LargeFiles[j].SizeBytes
	})

	a.log.Info("analysis complete",
		zap.Int("duplicate_groups", len(result.DuplicateGroups)),
		zap.Int("total_duplicates", result.TotalDuplicates),
		zap.Int64("wasted_bytes", result.WastedBytes),
		zap.Int("large_files", result.TotalLargeFiles),
	)

	return result
}
