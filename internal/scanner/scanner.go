package scanner

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/scanner/internal/config"

	"go.uber.org/zap"
)

// Scanner performs read-only recursive file scanning.
type Scanner struct {
	cfg    config.ScannerConfig
	log    *zap.Logger
	result ScanResult

	ignoredSet map[string]bool
}

// New creates a Scanner from configuration.
func New(cfg config.ScannerConfig, log *zap.Logger) *Scanner {
	ignored := make(map[string]bool, len(cfg.IgnoredDirs))
	for _, d := range cfg.IgnoredDirs {
		ignored[strings.ToLower(d)] = true
	}
	return &Scanner{
		cfg:        cfg,
		log:        log,
		ignoredSet: ignored,
	}
}

// Run executes the scan and returns the result. It never modifies files.
func (s *Scanner) Run() (*ScanResult, error) {
	start := time.Now()
	s.result = ScanResult{
		RootPath:  s.cfg.RootPath,
		ScannedAt: start,
	}

	root := s.cfg.RootPath
	if _, err := os.Stat(root); err != nil {
		return nil, fmt.Errorf("cannot access root path %s: %w", root, err)
	}

	// Phase 1: Walk the tree and collect file paths.
	var (
		filePaths   []string
		totalDirs   int
		skippedDirs int
		permErrors  int32
	)

	s.log.Info("starting directory walk", zap.String("root", root))

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsPermission(err) {
				atomic.AddInt32(&permErrors, 1)
				s.log.Warn("permission denied, skipping",
					zap.String("path", path),
					zap.Error(err),
				)
				return filepath.SkipDir
			}
			s.log.Warn("walk error, skipping",
				zap.String("path", path),
				zap.Error(err),
			)
			return filepath.SkipDir
		}

		if d.IsDir() {
			totalDirs++
			name := strings.ToLower(d.Name())
			if s.ignoredSet[name] {
				skippedDirs++
				s.log.Debug("skipping ignored directory", zap.String("path", path))
				return filepath.SkipDir
			}
			return nil
		}

		// Skip symlinks unless configured otherwise.
		if d.Type()&fs.ModeSymlink != 0 && !s.cfg.FollowSymlinks {
			return nil
		}

		filePaths = append(filePaths, path)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walking directory tree: %w", err)
	}

	s.result.TotalDirs = totalDirs
	s.result.SkippedDirs = skippedDirs
	s.result.PermErrors = int(permErrors)
	s.result.TotalFiles = len(filePaths)

	s.log.Info("directory walk complete",
		zap.Int("files_found", len(filePaths)),
		zap.Int("dirs_found", totalDirs),
		zap.Int("dirs_skipped", skippedDirs),
		zap.Int("permission_errors", int(permErrors)),
	)

	// Phase 2: Hash files concurrently with CPU throttling.
	files := s.hashFiles(filePaths)
	s.result.Files = files
	s.result.Duration = time.Since(start).String()

	s.log.Info("scan complete",
		zap.String("duration", s.result.Duration),
		zap.Int("files_hashed", len(files)),
	)

	return &s.result, nil
}

// hashFiles processes the collected file paths using a bounded worker pool.
// It throttles CPU by limiting GOMAXPROCS and the number of simultaneous workers.
func (s *Scanner) hashFiles(paths []string) []FileInfo {
	// Limit CPU usage: set GOMAXPROCS to ceil(numCPU * limit).
	numCPU := runtime.NumCPU()
	allowedCPU := int(float64(numCPU) * s.cfg.CPUPercentLimit)
	if allowedCPU < 1 {
		allowedCPU = 1
	}
	prevProcs := runtime.GOMAXPROCS(allowedCPU)
	defer runtime.GOMAXPROCS(prevProcs)

	s.log.Info("CPU throttling active",
		zap.Int("total_cpus", numCPU),
		zap.Int("allowed_cpus", allowedCPU),
		zap.Int("workers", s.cfg.MaxWorkers),
	)

	type indexedFile struct {
		idx  int
		info FileInfo
	}

	results := make([]FileInfo, len(paths))
	jobs := make(chan int, s.cfg.MaxWorkers*2)
	var wg sync.WaitGroup

	// Spawn workers.
	for w := 0; w < s.cfg.MaxWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			buf := make([]byte, 64*1024) // reuse read buffer per worker
			for idx := range jobs {
				fi := s.processFile(paths[idx], buf)
				results[idx] = fi
			}
		}()
	}

	// Feed jobs.
	for i := range paths {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	return results
}

// processFile reads metadata and computes the SHA-256 hash of a single file.
// This is a read-only operation — no files are modified or deleted.
func (s *Scanner) processFile(path string, buf []byte) FileInfo {
	fi := FileInfo{
		Path: path,
		Name: filepath.Base(path),
	}

	info, err := os.Lstat(path)
	if err != nil {
		if os.IsPermission(err) {
			s.log.Debug("permission denied reading file", zap.String("path", path))
			fi.HashError = "permission denied"
			return fi
		}
		fi.HashError = err.Error()
		return fi
	}

	fi.SizeBytes = info.Size()
	fi.ModTime = info.ModTime()
	fi.IsSymlink = info.Mode()&fs.ModeSymlink != 0

	// Compute SHA-256 hash (read-only).
	hash, err := hashFile(path, buf)
	if err != nil {
		if os.IsPermission(err) {
			fi.HashError = "permission denied"
			s.log.Debug("permission denied hashing file", zap.String("path", path))
		} else {
			fi.HashError = err.Error()
			s.log.Debug("hash error", zap.String("path", path), zap.Error(err))
		}
		return fi
	}
	fi.SHA256 = hash

	return fi
}

// hashFile computes the SHA-256 digest of the file at path.
func hashFile(path string, buf []byte) (string, error) {
	f, err := os.Open(path) // read-only open
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.CopyBuffer(h, f, buf); err != nil {
		return "", err
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}
