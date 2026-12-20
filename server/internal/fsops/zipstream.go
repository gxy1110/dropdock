package fsops

import (
	"archive/zip"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// ContentDispositionAttachment builds an RFC 5987 UTF-8 safe attachment header.
func ContentDispositionAttachment(filename string) string {
	asciiFallback := strings.Map(func(r rune) rune {
		if r >= 0x20 && r <= 0x7e && r != '"' && r != '\\' {
			return r
		}
		return '_'
	}, filename)
	if asciiFallback == "" {
		asciiFallback = "download"
	}
	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, asciiFallback, url.PathEscape(filename))
}

// StreamZip writes one or more sandboxed files/folders directly to w as an uncompressed
// (zip.Store) streaming ZIP archive with zero temporary disk usage.
func StreamZip(w http.ResponseWriter, rootPath string, relPaths []string, archiveName string) error {
	if len(relPaths) == 0 {
		return ErrInvalidPath
	}

	type target struct {
		absPath string
		relPath string
		info    os.FileInfo
	}
	targets := make([]target, 0, len(relPaths))
	for _, rp := range relPaths {
		abs, clean, err := ResolveInRoot(rootPath, rp)
		if err != nil {
			return err
		}
		if clean == "" {
			return ErrInvalidPath
		}
		info, err := os.Stat(abs)
		if err != nil {
			return err
		}
		targets = append(targets, target{absPath: abs, relPath: clean, info: info})
	}

	if archiveName == "" {
		if len(targets) == 1 {
			archiveName = path.Base(targets[0].relPath) + ".zip"
		} else {
			archiveName = "dropdock-files.zip"
		}
	}
	if !strings.HasSuffix(strings.ToLower(archiveName), ".zip") {
		archiveName += ".zip"
	}

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", ContentDispositionAttachment(archiveName))
	w.Header().Set("X-Content-Type-Options", "nosniff")

	zw := zip.NewWriter(w)
	defer zw.Close()

	buf := make([]byte, 64*1024)
	usedNames := make(map[string]struct{})

	addFile := func(absFile, zipName string, fi os.FileInfo) error {
		zipName = strings.TrimPrefix(path.Clean(strings.ReplaceAll(zipName, "\\", "/")), "/")
		if zipName == "" || zipName == "." {
			return nil
		}
		if _, exists := usedNames[zipName]; exists {
			return nil
		}
		usedNames[zipName] = struct{}{}

		hdr, err := zip.FileInfoHeader(fi)
		if err != nil {
			return err
		}
		hdr.Name = zipName
		// Store without re-compression: wire-speed & minimal CPU on iStoreOS/VPS.
		hdr.Method = zip.Store

		entryWriter, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		f, err := os.Open(absFile)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.CopyBuffer(entryWriter, f, buf)
		return err
	}

	for _, t := range targets {
		baseName := path.Base(t.relPath)
		if !t.info.IsDir() {
			if err := addFile(t.absPath, baseName, t.info); err != nil {
				return err
			}
			continue
		}

		err := filepath.WalkDir(t.absPath, func(p string, d os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			relFromBase, err := filepath.Rel(t.absPath, p)
			if err != nil {
				return nil
			}
			if relFromBase == "." {
				return nil
			}
			// Skip internal directories if encountered.
			firstSeg := strings.Split(filepath.ToSlash(relFromBase), "/")[0]
			if IsReservedTopSegment(firstSeg) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				return nil
			}
			fi, err := d.Info()
			if err != nil {
				return nil
			}
			zipPath := path.Join(baseName, filepath.ToSlash(relFromBase))
			return addFile(p, zipPath, fi)
		})
		if err != nil {
			return err
		}
	}

	return zw.Close()
}
