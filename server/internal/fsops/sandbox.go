package fsops

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	UploadTmpDir = ".upload_tmp"
	TrashDir     = ".trash"
)

var (
	ErrInvalidPath = errors.New("invalid path")
	ErrEscapeRoot  = errors.New("path escapes storage root")
	ErrReserved    = errors.New("access to reserved internal directory is forbidden")
)

type FileEntry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	IsDir   bool   `json:"is_dir"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"mtime"`
}

func IsReservedTopSegment(seg string) bool {
	return seg == UploadTmpDir || seg == TrashDir
}

// NormalizeRelPath cleans a client-provided relative path and blocks traversal or internal dirs.
func NormalizeRelPath(raw string) (string, error) {
	if strings.ContainsRune(raw, 0) {
		return "", ErrInvalidPath
	}
	s := strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/")
	s = strings.Trim(s, "/")
	if s == "" {
		return "", nil
	}
	parts := strings.Split(s, "/")
	out := make([]string, 0, len(parts))
	for i, part := range parts {
		if part == "" || part == "." || part == ".." {
			return "", ErrInvalidPath
		}
		if i == 0 && IsReservedTopSegment(part) {
			return "", ErrReserved
		}
		out = append(out, part)
	}
	return strings.Join(out, "/"), nil
}

func ValidateFilename(name string) error {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return ErrInvalidPath
	}
	if strings.ContainsAny(name, "/\\\x00") {
		return ErrInvalidPath
	}
	if IsReservedTopSegment(name) {
		return ErrReserved
	}
	return nil
}

// ResolveInRoot safely maps a relative path to an absolute host path inside rootPath,
// validating against path traversal and symlink escape.
func ResolveInRoot(rootPath, relPath string) (string, string, error) {
	cleanRel, err := NormalizeRelPath(relPath)
	if err != nil {
		return "", "", err
	}
	realRoot, err := filepath.EvalSymlinks(rootPath)
	if err != nil {
		return "", "", fmt.Errorf("resolve root: %w", err)
	}

	var candidate string
	if cleanRel == "" {
		candidate = realRoot
	} else {
		candidate = filepath.Join(realRoot, filepath.FromSlash(cleanRel))
	}

	if !isWithin(realRoot, candidate) {
		return "", "", ErrEscapeRoot
	}

	// Verify nearest existing ancestor does not symlink outside root.
	check := candidate
	for {
		realCheck, err := filepath.EvalSymlinks(check)
		if err == nil {
			if !isWithin(realRoot, realCheck) {
				return "", "", ErrEscapeRoot
			}
			break
		}
		if !os.IsNotExist(err) {
			return "", "", err
		}
		parent := filepath.Dir(check)
		if parent == check {
			break
		}
		check = parent
	}

	return candidate, cleanRel, nil
}

// ResolveInternalDir returns <root>/.upload_tmp or <root>/.trash and ensures it exists.
func ResolveInternalDir(rootPath, dirName string) (string, error) {
	if !IsReservedTopSegment(dirName) {
		return "", ErrInvalidPath
	}
	p := filepath.Join(rootPath, dirName)
	if err := os.MkdirAll(p, 0o755); err != nil {
		return "", err
	}
	return p, nil
}

func isWithin(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}

// ListDir lists visible entries in a directory inside rootPath with optional filtering & sorting.
func ListDir(rootPath, relDir, query, sortBy, order string) ([]FileEntry, string, error) {
	absDir, cleanRel, err := ResolveInRoot(rootPath, relDir)
	if err != nil {
		return nil, "", err
	}
	info, err := os.Stat(absDir)
	if err != nil {
		return nil, "", err
	}
	if !info.IsDir() {
		return nil, "", errors.New("path is not a directory")
	}

	dirEntries, err := os.ReadDir(absDir)
	if err != nil {
		return nil, "", err
	}

	q := strings.ToLower(strings.TrimSpace(query))
	items := make([]FileEntry, 0, len(dirEntries))
	for _, de := range dirEntries {
		name := de.Name()
		if cleanRel == "" && IsReservedTopSegment(name) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(name), q) {
			continue
		}
		fi, err := de.Info()
		if err != nil {
			continue
		}
		entryRel := name
		if cleanRel != "" {
			entryRel = path.Join(cleanRel, name)
		}
		// Skip symlinks pointing outside root.
		if fi.Mode()&os.ModeSymlink != 0 {
			if _, _, err := ResolveInRoot(rootPath, entryRel); err != nil {
				continue
			}
			if targetStat, err := os.Stat(filepath.Join(absDir, name)); err == nil {
				fi = targetStat
			}
		}
		size := fi.Size()
		if fi.IsDir() {
			size = 0
		}
		items = append(items, FileEntry{
			Name:    name,
			Path:    entryRel,
			IsDir:   fi.IsDir(),
			Size:    size,
			ModTime: fi.ModTime().Unix(),
		})
	}

	desc := strings.EqualFold(order, "desc")
	sort.Slice(items, func(i, j int) bool {
		// Directories always first.
		if items[i].IsDir != items[j].IsDir {
			return items[i].IsDir
		}
		var less bool
		switch strings.ToLower(sortBy) {
		case "size":
			if items[i].Size != items[j].Size {
				less = items[i].Size < items[j].Size
			} else {
				less = strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
			}
		case "mtime":
			if items[i].ModTime != items[j].ModTime {
				less = items[i].ModTime < items[j].ModTime
			} else {
				less = strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
			}
		default:
			less = strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
		}
		if desc {
			return !less
		}
		return less
	})

	return items, cleanRel, nil
}

// UniqueFilename returns a non-colliding filename inside absDir (e.g. "video (1).mkv").
func UniqueFilename(absDir, filename string) (string, string) {
	candidate := filepath.Join(absDir, filename)
	if _, err := os.Lstat(candidate); os.IsNotExist(err) {
		return filename, candidate
	}
	ext := filepath.Ext(filename)
	stem := strings.TrimSuffix(filename, ext)
	// Preserve multi-part extensions like .tar.gz
	if strings.HasSuffix(strings.ToLower(stem), ".tar") {
		ext = ".tar" + ext
		stem = strings.TrimSuffix(stem, ".tar")
	}
	for i := 1; i <= 10000; i++ {
		name := fmt.Sprintf("%s (%d)%s", stem, i, ext)
		p := filepath.Join(absDir, name)
		if _, err := os.Lstat(p); os.IsNotExist(err) {
			return name, p
		}
	}
	fallback := fmt.Sprintf("%s_%d%s", stem, time.Now().UnixNano(), ext)
	return fallback, filepath.Join(absDir, fallback)
}

func DirSizeQuick(absPath string, isDir bool) int64 {
	if !isDir {
		if fi, err := os.Stat(absPath); err == nil {
			return fi.Size()
		}
		return 0
	}
	var total int64
	_ = filepath.WalkDir(absPath, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if fi, err := d.Info(); err == nil {
			total += fi.Size()
		}
		return nil
	})
	return total
}
