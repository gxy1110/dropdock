package openlist

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"strings"

	"dropdock/server/internal/model"
)

type DedupAction string

const (
	ActionTransfer        DedupAction = "transfer"
	ActionSkipIdentical   DedupAction = "skip_identical"
	ActionSkipConflict    DedupAction = "skip_conflict"
	ActionOverwrite       DedupAction = "overwrite"
	ActionRenameAndUpload DedupAction = "rename"
)

type DedupDecision struct {
	Action     DedupAction
	TargetName string
	Reason     string
}

// DecideDuplicate evaluates a local file against the refreshed OpenList remote directory listing:
//  1. If no remote entry shares the same name -> ActionTransfer.
//  2. If remote entry is a file with exact same size:
//     - If remote provides sha1 / md5 / sha256 in hash_info -> stream-hash local file and compare.
//       * Match -> ActionSkipIdentical (skip copy/upload!)
//       * Mismatch -> conflict!
//     - If remote provides no hash_info -> name + exact byte size match -> ActionSkipIdentical!
//  3. On conflict (different size, different hash, or remote is a directory):
//     - "overwrite" -> ActionOverwrite
//     - "rename" -> ActionRenameAndUpload with next free "stem (N).ext"
//     - default ("skip") -> ActionSkipConflict
func DecideDuplicate(
	localFilePath string,
	localSize int64,
	desiredName string,
	remoteEntries []model.OpenListRemoteEntry,
	conflictPolicy string,
) (DedupDecision, error) {
	byName := make(map[string]model.OpenListRemoteEntry, len(remoteEntries))
	for _, ent := range remoteEntries {
		byName[ent.Name] = ent
	}

	existing, exists := byName[desiredName]
	if !exists {
		return DedupDecision{
			Action:     ActionTransfer,
			TargetName: desiredName,
		}, nil
	}

	// Tier 1 + Tier 2 identical file detection
	if !existing.IsDir && existing.Size == localSize {
		if algo, wantHash, hasHash := pickSupportedHash(existing.HashInfo); hasHash {
			localHash, err := computeFileHash(localFilePath, algo)
			if err != nil {
				return DedupDecision{}, fmt.Errorf("compute local %s for dedup: %w", algo, err)
			}
			if strings.EqualFold(localHash, wantHash) {
				return DedupDecision{
					Action:     ActionSkipIdentical,
					TargetName: desiredName,
					Reason:     fmt.Sprintf("目标已存在完全相同文件（大小 %d B + %s 哈希一致），跳过复制上传", localSize, strings.ToUpper(algo)),
				}, nil
			}
			// Same name & same size, but hash differs -> fall through to conflict handling!
		} else {
			return DedupDecision{
				Action:     ActionSkipIdentical,
				TargetName: desiredName,
				Reason:     fmt.Sprintf("目标已存在同名同大小文件（%d B，网盘未提供哈希），跳过复制上传", localSize),
			}, nil
		}
	}

	// Conflict resolution
	switch strings.ToLower(strings.TrimSpace(conflictPolicy)) {
	case "overwrite":
		return DedupDecision{
			Action:     ActionOverwrite,
			TargetName: desiredName,
			Reason:     "目标存在同名不同内容文件，按策略覆盖",
		}, nil
	case "rename":
		altName := pickUniqueRemoteName(desiredName, byName)
		return DedupDecision{
			Action:     ActionRenameAndUpload,
			TargetName: altName,
			Reason:     fmt.Sprintf("目标存在同名冲突，自动重命名为 %s", altName),
		}, nil
	default:
		return DedupDecision{
			Action:     ActionSkipConflict,
			TargetName: desiredName,
			Reason:     fmt.Sprintf("目标已存在同名不同大小/内容文件（远端 %d B vs 本地 %d B），按策略跳过", existing.Size, localSize),
		}, nil
	}
}

func pickSupportedHash(info map[string]string) (algo string, hexDigest string, ok bool) {
	if len(info) == 0 {
		return "", "", false
	}
	for _, k := range []string{"sha1", "sha256", "md5"} {
		if v := strings.TrimSpace(info[k]); v != "" {
			return k, v, true
		}
	}
	return "", "", false
}

func computeFileHash(filePath, algo string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	var h hash.Hash
	switch algo {
	case "sha1":
		h = sha1.New()
	case "sha256":
		h = sha256.New()
	case "md5":
		h = md5.New()
	default:
		return "", fmt.Errorf("unsupported hash algo %q", algo)
	}

	buf := make([]byte, 1024*1024) // constant 1 MiB streaming buffer
	if _, err := io.CopyBuffer(h, f, buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func pickUniqueRemoteName(name string, existing map[string]model.OpenListRemoteEntry) string {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 1; i < 10000; i++ {
		cand := fmt.Sprintf("%s (%d)%s", stem, i, ext)
		if _, exists := existing[cand]; !exists {
			return cand
		}
	}
	return fmt.Sprintf("%s_copy%s", stem, ext)
}
