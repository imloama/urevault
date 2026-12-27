package scanner

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	MaxWalkFiles    = 30000
	MaxWalkDuration = 2 * time.Second
)

var cacheDirNames = map[string]bool{
	"cache":                       true,
	"cache2":                      true,
	"code cache":                  true,
	"gpucache":                    true,
	"dawncache":                   true,
	"dawnwebgpucache":             true,
	"dawngraphitecache":           true,
	"shader cache":                true,
	"shadercache":                 true,
	"grshadercache":               true,
	"crashpad":                    true,
	"crashreports":                true,
	"temp":                        true,
	"tmp":                         true,
	"logs":                        true,
	"pkgs":                        true,
	"node_modules":                true,
	"cachestorage":                true,
	"cacheddata":                  true,
	"cachedextensionvsixs":        true,
	"service worker":              true,
	"blob_storage":                true,
	"__pycache__":                 true,
	".pytest_cache":               true,
	"optimization_guide_model_store": true,
	"component_crx_cache":         true,
	"extensions_crx_cache":        true,
}

type SizeResult struct {
	TotalBytes   int64
	CacheBytes   int64
	CleanBytes   int64
	FileCount    int
	Approximate  bool
	LastModified time.Time
}

func IsCacheDirName(name string) bool {
	return cacheDirNames[strings.ToLower(strings.TrimSpace(name))]
}

func WalkSizeBounded(root string) SizeResult {
	var res SizeResult
	info, err := os.Lstat(root)
	if err != nil {
		return res
	}
	res.LastModified = info.ModTime()
	if !info.IsDir() {
		res.TotalBytes = info.Size()
		res.CleanBytes = info.Size()
		res.FileCount = 1
		return res
	}

	deadline := time.Now().Add(MaxWalkDuration)
	stopErr := fs.SkipAll
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if res.FileCount >= MaxWalkFiles || time.Now().After(deadline) {
			res.Approximate = true
			return stopErr
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		size := fi.Size()
		res.TotalBytes += size
		res.FileCount++
		if fi.ModTime().After(res.LastModified) {
			res.LastModified = fi.ModTime()
		}
		if pathHasCacheSegment(root, path) {
			res.CacheBytes += size
		} else {
			res.CleanBytes += size
		}
		return nil
	})
	if res.CleanBytes < 0 {
		res.CleanBytes = 0
	}
	return res
}

func pathHasCacheSegment(root, fullPath string) bool {
	rel, err := filepath.Rel(root, fullPath)
	if err != nil {
		return false
	}
	parts := strings.Split(filepath.Dir(rel), string(filepath.Separator))
	for _, seg := range parts {
		if seg == "." || seg == "" {
			continue
		}
		if IsCacheDirName(seg) {
			return true
		}
	}
	return false
}
