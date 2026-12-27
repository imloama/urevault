package scanner

import (
	"crypto/sha1"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/imloama/urevault/internal/models"
)

var standardCRootEntries = map[string]bool{
	"windows":                     true,
	"program files":               true,
	"program files (x86)":         true,
	"programdata":                 true,
	"users":                       true,
	"perflogs":                    true,
	"recovery":                    true,
	"boot":                        true,
	"system volume information":   true,
	"$recycle.bin":                true,
	"$sysreset":                   true,
	"$winreagent":                 true,
	"$getcurrent":                 true,
	"documents and settings":      true,
	"config.msi":                  true,
	"onedrivetemp":                true,
	"intel":                       true,
	"amd":                         true,
	"nvidia":                      true,
	"dell":                        true,
	"lenovo":                      true,
	"hp":                          true,
	"drivers":                     true,
	"inetpub":                     true,
	"pagefile.sys":                true,
	"hiberfil.sys":                true,
	"swapfile.sys":                true,
	"dumpstack.log":               true,
	"dumpstack.log.tmp":           true,
	"bootmgr":                     true,
	"bootnxt":                     true,
	"$winre_backup_partition.marker": true,
	"amtag.bin":                   true,
}

func IsStandardCRootEntry(name string) bool {
	return standardCRootEntries[strings.ToLower(strings.TrimSpace(name))]
}

func ScanCRootCustom(env PathEnv) []models.BackupItem {
	entries, err := os.ReadDir(env.CRoot)
	if err != nil {
		return nil
	}
	var items []models.BackupItem
	for _, entry := range entries {
		name := entry.Name()
		if IsStandardCRootEntry(name) {
			continue
		}
		if !entry.IsDir() {
			// Skip small OS-placed system files at root unless notable, keep folders as primary items.
			continue
		}
		lower := strings.ToLower(name)
		if lower == "temp" || lower == "tmp" || lower == ".trashes" {
			continue
		}

		fullPath := filepath.Join(env.CRoot, name)
		sz := WalkSizeBounded(fullPath)
		if sz.FileCount == 0 && sz.TotalBytes == 0 {
			continue
		}

		recommend := models.RecommendRecommended
		selected := false
		riskNote := "非 Windows 原生系统目录，格式化 C 盘会永久删除其中数据。"
		desc := "位于系统盘根目录的自定义文件夹，建议确认用途后勾选备份。"
		tags := []string{"C盘根目录"}

		if strings.Contains(lower, "database") || strings.Contains(lower, "sql") || strings.Contains(lower, "db") || strings.Contains(lower, "mysql") || strings.Contains(lower, "postgres") {
			recommend = models.RecommendMust
			selected = true
			riskNote = "疑似数据库或 SQL 资产！如果数据库服务正在运行，直接拷贝文件可能损坏，建议同步导出 mysqldump / pg_dump。"
			tags = append(tags, "数据库")
		} else if strings.Contains(lower, "mingw") || strings.Contains(lower, "devkit") || strings.Contains(lower, "sdk") || strings.Contains(lower, "gcc") {
			recommend = models.RecommendOptional
			desc = "编译工具链目录，重装后也可重新下载，或迁往非系统盘。"
			tags = append(tags, "工具链")
		} else if strings.Contains(lower, "download") || strings.Contains(name, "下载") {
			recommend = models.RecommendOptional
			desc = "下载目录，通常体积较大，建议人工核查后仅备份重要文件。"
			tags = append(tags, "下载")
		}

		items = append(items, models.BackupItem{
			ID:              stableID("croot", name),
			Name:            "C:\\" + name,
			Category:        models.CategoryCRootCustom,
			SourcePath:      fullPath,
			LogicalPath:     ToLogicalPath(fullPath, env),
			TotalBytes:      sz.TotalBytes,
			CleanBytes:      sz.CleanBytes,
			CacheBytes:      sz.CacheBytes,
			FileCount:       sz.FileCount,
			SizeApproximate: sz.Approximate,
			LastModified:    sz.LastModified.Format(time.RFC3339),
			Recommend:       recommend,
			Selected:        selected,
			Encrypt:         false,
			SkipCaches:      true,
			IsDir:           true,
			Description:     desc,
			RiskNote:        riskNote,
			Tags:            tags,
		})
	}
	return items
}

func stableID(prefix, key string) string {
	h := sha1.Sum([]byte(prefix + ":" + strings.ToLower(key)))
	return prefix + "-" + hex.EncodeToString(h[:6])
}
