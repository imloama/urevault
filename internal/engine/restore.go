package engine

import (
	"archive/tar"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/imloama/urevault/internal/crypto"
	"github.com/imloama/urevault/internal/models"
	"github.com/imloama/urevault/internal/scanner"
)

func DetectStartupVault() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	dir := filepath.Dir(exe)
	if _, err := os.Stat(filepath.Join(dir, "manifest.json")); err == nil {
		return dir
	}
	return ""
}

func LoadVaultPreview(vaultDir, targetUserProfile string) (*models.RestorePreview, error) {
	manifestPath := filepath.Join(vaultDir, "manifest.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("未找到有效的备份清单 manifest.json: %w", err)
	}
	var manifest models.VaultManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("备份清单格式损坏: %w", err)
	}

	if targetUserProfile == "" {
		targetUserProfile = scanner.CurrentPathEnv().UserProfile
	}
	targetEnv := scanner.PathEnvForProfile(targetUserProfile)
	targetUser := filepath.Base(filepath.Clean(targetUserProfile))

	previews := make([]models.RestoreItemPreview, 0, len(manifest.Items))
	for _, it := range manifest.Items {
		targetPath := scanner.ResolveLogicalPath(it.LogicalPath, targetEnv)
		hasConflict := false
		if !it.IsVirtual && targetPath != "" {
			if _, err := os.Stat(targetPath); err == nil {
				hasConflict = true
			}
		}
		previews = append(previews, models.RestoreItemPreview{
			ID:          it.ID,
			Name:        it.Name,
			Category:    it.Category,
			LogicalPath: it.LogicalPath,
			TargetPath:  targetPath,
			Encrypted:   it.Encrypted,
			IsVirtual:   it.IsVirtual,
			SizeBytes:   it.SizeBytes,
			FileCount:   it.FileCount,
			HasConflict: hasConflict,
			Selected:    true,
			Description: it.Description,
		})
	}

	var envVars []models.EnvVarEntry
	if b, err := os.ReadFile(filepath.Join(vaultDir, "snapshots", "environment.json")); err == nil {
		_ = json.Unmarshal(b, &envVars)
	}
	var sysAccs []models.SystemAccountAsset
	if b, err := os.ReadFile(filepath.Join(vaultDir, "snapshots", "system_accounts.json")); err == nil {
		_ = json.Unmarshal(b, &sysAccs)
	}
	var apps []models.InstalledAppEntry
	if b, err := os.ReadFile(filepath.Join(vaultDir, "snapshots", "installed_apps.json")); err == nil {
		_ = json.Unmarshal(b, &apps)
	}

	return &models.RestorePreview{
		VaultDir:          vaultDir,
		Manifest:          manifest,
		TargetUsername:    targetUser,
		TargetUserProfile: targetUserProfile,
		Items:             previews,
		EnvVars:           envVars,
		SystemAccounts:    sysAccs,
		InstalledApps:     apps,
		BrowserCSVs:       manifest.BrowserCSVs,
	}, nil
}

func VerifyVaultPassword(vaultDir, password string) (bool, error) {
	vaultPath := filepath.Join(vaultDir, "vault", "secrets.revault.enc")
	if _, err := os.Stat(vaultPath); err != nil {
		return false, errors.New("备份仓中未找到加密保险箱文件")
	}
	if _, err := crypto.VerifyVaultHeader(vaultPath, password); err != nil {
		if errors.Is(err, crypto.ErrWrongPassword) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func RunRestore(req models.RestoreRequest, onProgress ProgressFunc) (*models.OperationResult, error) {
	start := time.Now()
	emit := func(phase, item string, cur, total int, msg string) {
		if onProgress == nil {
			return
		}
		pct := 0
		if total > 0 {
			pct = int(float64(cur) / float64(total) * 100)
			if pct > 100 {
				pct = 100
			}
		}
		onProgress(models.ProgressEvent{
			Phase:       phase,
			CurrentItem: item,
			Current:     cur,
			Total:       total,
			Percent:     pct,
			Message:     msg,
		})
	}

	preview, err := LoadVaultPreview(req.VaultDir, req.TargetUserProfile)
	if err != nil {
		return nil, err
	}
	manifest := preview.Manifest
	targetEnv := scanner.PathEnvForProfile(preview.TargetUserProfile)

	selectedSet := map[string]bool{}
	for _, id := range req.SelectedItemIDs {
		selectedSet[id] = true
	}
	csvSet := map[string]bool{}
	for _, id := range req.SelectedBrowserCSVs {
		csvSet[id] = true
	}
	policy := req.ConflictPolicy
	if policy == "" {
		policy = models.ConflictBackupExisting
	}

	var plainItems []models.ManifestItem
	encItemMap := map[string]models.ManifestItem{}
	for _, it := range manifest.Items {
		if !selectedSet[it.ID] {
			continue
		}
		if it.Encrypted {
			encItemMap[it.ID] = it
		} else {
			plainItems = append(plainItems, it)
		}
	}

	needDecrypt := len(encItemMap) > 0 || len(csvSet) > 0 || (req.RestoreWiFi && hasItemID(manifest.Items, "wifi-profiles"))
	if needDecrypt && manifest.HasEncryptedVault {
		ok, err := VerifyVaultPassword(req.VaultDir, req.MasterPassword)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, crypto.ErrWrongPassword
		}
	}

	var warnings []string
	var extractedCSVs []string
	var filesRestored int
	var bytesRestored int64
	var itemsRestored int
	totalSteps := len(plainItems) + 2
	step := 0

	// 1. Restore plain items
	for _, it := range plainItems {
		step++
		emit("restore_plain", it.Name, step, totalSteps, "正在恢复："+it.Name)
		srcDir := filepath.Join(req.VaultDir, filepath.FromSlash(it.StorageRel))
		targetPath := scanner.ResolveLogicalPath(it.LogicalPath, targetEnv)

		f, b, warns := restoreDirOrFile(srcDir, targetPath, it.IsDir, policy)
		filesRestored += f
		bytesRestored += b
		warnings = append(warnings, warns...)
		itemsRestored++
	}

	// 2. Decrypt & restore encrypted vault items + browser CSVs + Wi-Fi profiles
	if needDecrypt && manifest.HasEncryptedVault {
		step++
		emit("restore_encrypted", "解密保险箱", step, totalSteps, "正在解密并按需恢复受保护资产...")
		vaultPath := filepath.Join(req.VaultDir, "vault", "secrets.revault.enc")

		wifiTmpDir := ""
		var wifiXMLs []string
		defer func() {
			for _, wp := range wifiXMLs {
				_ = crypto.ShredFile(wp)
			}
			if wifiTmpDir != "" {
				_ = os.Remove(wifiTmpDir)
			}
		}()

		csvImportDir := filepath.Join(preview.TargetUserProfile, "Desktop", "ReVault-browser-import")
		csvByTar := map[string]models.ManifestBrowserCSV{}
		for _, c := range manifest.BrowserCSVs {
			if csvSet[c.ID] {
				csvByTar[c.TarPath] = c
			}
		}

		restoredEncIDs := map[string]bool{}
		_, err := crypto.DecryptTarGzVault(vaultPath, req.MasterPassword, func(th *tar.Header, r io.Reader) error {
			name := filepath.ToSlash(th.Name)

		// Browser password CSVs -> decrypt to Desktop\ReVault-browser-import\
			if meta, ok := csvByTar[name]; ok {
				if err := os.MkdirAll(csvImportDir, 0700); err != nil {
					return err
				}
				outPath := filepath.Join(csvImportDir, meta.FileName)
				n, err := writeStreamToFile(r, outPath)
				if err != nil {
					warnings = append(warnings, "恢复浏览器 CSV 失败："+meta.FileName)
					return nil
				}
				extractedCSVs = append(extractedCSVs, outPath)
				filesRestored++
				bytesRestored += n
				return nil
			}

			// Wi-Fi profiles
			if strings.HasPrefix(name, "wifi/") && (req.RestoreWiFi || selectedSet["wifi-profiles"]) {
				if wifiTmpDir == "" {
					wifiTmpDir, err = os.MkdirTemp("", "revault-wifi-restore-*")
					if err != nil {
						warnings = append(warnings, "创建 Wi-Fi 临时目录失败："+err.Error())
						return nil
					}
				}
				base := filepath.Base(name)
				wp := filepath.Join(wifiTmpDir, base)
				n, err := writeStreamToFile(r, wp)
				if err != nil {
					return nil
				}
				wifiXMLs = append(wifiXMLs, wp)
				filesRestored++
				bytesRestored += n
				restoredEncIDs["wifi-profiles"] = true
				return nil
			}

			// Navicat registry export -> save to Desktop\ReVault-browser-import\
			if name == "registry/navicat.reg" && selectedSet["registry-navicat"] {
				if err := os.MkdirAll(csvImportDir, 0700); err != nil {
					return err
				}
				outPath := filepath.Join(csvImportDir, "navicat_connections.reg")
				n, err := writeStreamToFile(r, outPath)
				if err == nil {
					filesRestored++
					bytesRestored += n
					restoredEncIDs["registry-navicat"] = true
					warnings = append(warnings, "Navicat 连接已解密导出至 "+outPath+"，请双击确认导入注册表。")
				}
				return nil
			}

			// Regular encrypted items
			if strings.HasPrefix(name, "items/") {
				parts := strings.SplitN(strings.TrimPrefix(name, "items/"), "/", 2)
				if len(parts) < 2 {
					return nil
				}
				itemID, rel := parts[0], parts[1]
				meta, ok := encItemMap[itemID]
				if !ok {
					return nil
				}
				targetBase := scanner.ResolveLogicalPath(meta.LogicalPath, targetEnv)
				var dstPath string
				if meta.IsDir {
					dstPath = filepath.Join(targetBase, filepath.FromSlash(rel))
				} else {
					dstPath = targetBase
				}
				if !isPathWithinBase(dstPath, filepath.Dir(targetBase)) && !isPathWithinBase(dstPath, targetBase) {
					return nil
				}
				applied, err := applyConflictPolicy(dstPath, policy)
				if err != nil {
					warnings = append(warnings, fmt.Sprintf("冲突处理失败 %s: %v", dstPath, err))
					return nil
				}
				if !applied {
					return nil
				}
				n, err := writeStreamToFile(r, dstPath)
				if err != nil {
					warnings = append(warnings, fmt.Sprintf("写入文件失败 %s: %v", dstPath, err))
					return nil
				}
				filesRestored++
				bytesRestored += n
				restoredEncIDs[itemID] = true
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("解密保险箱失败: %w", err)
		}
		itemsRestored += len(restoredEncIDs) + len(extractedCSVs)

		// Import Wi-Fi XMLs then immediately shred them
		if len(wifiXMLs) > 0 && !req.SkipWiFiImportCommand {
			for _, wp := range wifiXMLs {
				if err := runHiddenCommand(`netsh wlan add profile filename="`+wp+`" user=all`, 10*time.Second); err != nil {
					warnings = append(warnings, fmt.Sprintf("导入 Wi-Fi 配置失败 (%s)，请确认无线网卡可用", filepath.Base(wp)))
				}
				_ = crypto.ShredFile(wp)
			}
			wifiXMLs = nil
		}
	}

	// 3. Restore User Environment Variables
	step++
	emit("restore_env", "环境变量", step, totalSteps, "正在写回用户环境变量...")
	if len(req.RestoreEnvVars) > 0 {
		applied, warns := RestoreUserEnvVars(req.RestoreEnvVars, manifest.SourceProfile, preview.TargetUserProfile)
		itemsRestored += applied
		warnings = append(warnings, warns...)
	}

	emit("done", "完成", totalSteps, totalSteps, "恢复完成！")
	dur := time.Since(start).Seconds()
	return &models.OperationResult{
		Success:         true,
		VaultDir:        req.VaultDir,
		ItemsProcessed:  itemsRestored,
		FilesProcessed:  filesRestored,
		BytesProcessed:  bytesRestored,
		ExtractedCSVs:   extractedCSVs,
		Warnings:        warnings,
		Summary:         fmt.Sprintf("已恢复 %d 项资产（共 %d 个文件），耗时 %.1f 秒", itemsRestored, filesRestored, dur),
		DurationSeconds: dur,
	}, nil
}

func restoreDirOrFile(srcPath, targetPath string, isDir bool, policy models.ConflictPolicy) (int, int64, []string) {
	var files int
	var bytesCopied int64
	var warnings []string

	if !isDir {
		entries, err := os.ReadDir(srcPath)
		if err != nil || len(entries) == 0 {
			return 0, 0, []string{fmt.Sprintf("未找到备份文件：%s", srcPath)}
		}
		realSrc := filepath.Join(srcPath, entries[0].Name())
		applied, err := applyConflictPolicy(targetPath, policy)
		if err != nil || !applied {
			return 0, 0, warnings
		}
		n, err := copyFileShared(realSrc, targetPath)
		if err != nil {
			return 0, 0, []string{fmt.Sprintf("恢复文件失败 %s: %v", targetPath, err)}
		}
		return 1, n, nil
	}

	_ = filepath.WalkDir(srcPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(srcPath, path)
		if err != nil {
			return nil
		}
		dst := filepath.Join(targetPath, rel)
		applied, err := applyConflictPolicy(dst, policy)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("冲突处理失败 %s: %v", dst, err))
			return nil
		}
		if !applied {
			return nil
		}
		n, err := copyFileShared(path, dst)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("恢复文件失败 %s: %v", dst, err))
			return nil
		}
		files++
		bytesCopied += n
		return nil
	})
	return files, bytesCopied, warnings
}

func applyConflictPolicy(dst string, policy models.ConflictPolicy) (bool, error) {
	if _, err := os.Stat(dst); err != nil {
		return true, nil
	}
	switch policy {
	case models.ConflictSkip:
		return false, nil
	case models.ConflictOverwrite:
		return true, nil
	default: // ConflictBackupExisting
		bak := dst + ".revault.bak"
		if _, err := os.Stat(bak); err == nil {
			bak = fmt.Sprintf("%s.%s.revault.bak", dst, time.Now().Format("20060102150405"))
		}
		if err := os.Rename(dst, bak); err != nil {
			return false, err
		}
		return true, nil
	}
}

func writeStreamToFile(r io.Reader, dst string) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
		return 0, err
	}
	f, err := os.Create(dst)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(f, r)
	cerr := f.Close()
	if err != nil {
		_ = os.Remove(dst)
		return 0, err
	}
	if cerr != nil {
		return 0, cerr
	}
	return n, nil
}

func hasItemID(items []models.ManifestItem, id string) bool {
	for _, it := range items {
		if it.ID == id {
			return true
		}
	}
	return false
}

func isPathWithinBase(path, base string) bool {
	pClean := strings.ToLower(filepath.Clean(path))
	bClean := strings.ToLower(filepath.Clean(base))
	return pClean == bClean || strings.HasPrefix(pClean, strings.TrimSuffix(bClean, `\`)+`\`)
}
