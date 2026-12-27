package engine

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/imloama/urevault/internal/crypto"
	"github.com/imloama/urevault/internal/models"
	"github.com/imloama/urevault/internal/scanner"
	"golang.org/x/sys/windows"
)

type ProgressFunc func(evt models.ProgressEvent)

func RunBackup(req models.BackupRequest, onProgress ProgressFunc) (*models.OperationResult, error) {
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

	if strings.TrimSpace(req.DestDir) == "" {
		return nil, errors.New("请选择备份目标目录")
	}
	destAbs, err := filepath.Abs(req.DestDir)
	if err != nil {
		return nil, fmt.Errorf("无效的目标路径: %w", err)
	}
	sysDrive := strings.ToUpper(strings.TrimSuffix(os.Getenv("SystemDrive"), `\`))
	if sysDrive == "" {
		sysDrive = "C:"
	}
	if !req.AllowSystemDisk && strings.EqualFold(filepath.VolumeName(destAbs), sysDrive) {
		return nil, fmt.Errorf("安全限制：禁止将备份仓存放在系统盘 (%s)，请选择非系统盘或移动硬盘", sysDrive)
	}

	var selectedPlain []models.BackupItem
	var selectedEnc []models.BackupItem
	var reqBytes uint64
	for _, it := range req.Items {
		if !it.Selected {
			continue
		}
		sz := it.CleanBytes
		if !it.SkipCaches {
			sz = it.TotalBytes
		}
		if sz > 0 {
			reqBytes += uint64(sz)
		}
		if it.Encrypt {
			selectedEnc = append(selectedEnc, it)
		} else {
			selectedPlain = append(selectedPlain, it)
		}
	}

	needEncryption := len(selectedEnc) > 0 || len(req.BrowserCSVs) > 0
	if needEncryption && len(strings.TrimSpace(req.MasterPassword)) < 6 {
		return nil, errors.New("已勾选需要加密保护的敏感项或浏览器密码 CSV，请设置至少 6 位的主密码")
	}

	// Ensure destination directory exists and check free disk space
	if err := os.MkdirAll(destAbs, 0755); err != nil {
		return nil, fmt.Errorf("无法创建目标目录: %w", err)
	}
	if free, err := getFreeSpaceBytes(destAbs); err == nil {
		// Reserve 128 MB headroom
		if reqBytes+128*1024*1024 > free {
			return nil, fmt.Errorf("目标盘剩余空间不足：预计需要约 %.2f GB，当前仅剩 %.2f GB",
				float64(reqBytes)/(1024*1024*1024), float64(free)/(1024*1024*1024))
		}
	}

	filesDir := filepath.Join(destAbs, "files")
	vaultSubDir := filepath.Join(destAbs, "vault")
	snapDir := filepath.Join(destAbs, "snapshots")
	for _, d := range []string{filesDir, vaultSubDir, snapDir} {
		if err := os.MkdirAll(d, 0755); err != nil {
			return nil, err
		}
	}

	totalSteps := len(selectedPlain) + len(selectedEnc) + len(req.BrowserCSVs) + 2
	step := 0
	var warnings []string
	var manifestItems []models.ManifestItem
	var totalFiles int
	var totalPlainBytes int64

	// 1. Copy plain items (preserving folder structure for easy manual browsing)
	for _, it := range selectedPlain {
		step++
		emit("copy_plain", it.Name, step, totalSteps, "正在镜像复制："+it.Name)
		if it.IsVirtual {
			warnings = append(warnings, fmt.Sprintf("跳过不支持明文复制的虚拟项：%s", it.Name))
			continue
		}
		targetDir := filepath.Join(filesDir, it.ID)
		files, bytesCopied, itemWarns := copyItemPlain(it, targetDir)
		warnings = append(warnings, itemWarns...)
		totalFiles += files
		totalPlainBytes += bytesCopied

		manifestItems = append(manifestItems, models.ManifestItem{
			ID:          it.ID,
			Name:        it.Name,
			Category:    it.Category,
			LogicalPath: it.LogicalPath,
			IsDir:       it.IsDir,
			IsVirtual:   it.IsVirtual,
			Encrypted:   false,
			SkipCaches:  it.SkipCaches,
			SizeBytes:   bytesCopied,
			FileCount:   files,
			StorageRel:  filepath.ToSlash(filepath.Join("files", it.ID)),
			Description: it.Description,
			RiskNote:    it.RiskNote,
		})
	}

	// 2. Build encrypted vault (AES-256-GCM + Argon2id)
	var encSHA256 string
	var encBytes int64
	var manifestCSVs []models.ManifestBrowserCSV
	var csvPathsToShred []string

	if needEncryption {
		emit("encrypt_vault", "AES-256-GCM 加密保险箱", step, totalSteps, "正在使用主密码流式加密敏感数据...")
		vaultPath := filepath.Join(vaultSubDir, "secrets.revault.enc")

		var entryMetas []crypto.VaultEntryMeta
		var tempFilesToShred []string
		defer func() {
			for _, tp := range tempFilesToShred {
				_ = crypto.ShredFile(tp)
			}
		}()

		err = crypto.EncryptTarGzVault(vaultPath, req.MasterPassword, entryMetas, func(tw *tar.Writer) error {
			// Regular encrypted items
			for _, it := range selectedEnc {
				step++
				emit("encrypt_vault", it.Name, step, totalSteps, "正在加密归档："+it.Name)

				if it.ID == "wifi-profiles" {
					wifiTmp, err := os.MkdirTemp("", "revault-wifi-*")
					if err != nil {
						warnings = append(warnings, "创建 Wi-Fi 临时目录失败："+err.Error())
						continue
					}
					_ = runHiddenCommand(`netsh wlan export profile key=clear folder="`+wifiTmp+`"`, 15*time.Second)
					xmlEntries, _ := os.ReadDir(wifiTmp)
					var wCount int
					var wBytes int64
					for _, xe := range xmlEntries {
						if xe.IsDir() || !strings.HasSuffix(strings.ToLower(xe.Name()), ".xml") {
							continue
						}
						xp := filepath.Join(wifiTmp, xe.Name())
						tempFilesToShred = append(tempFilesToShred, xp)
						n, err := addFileToTar(tw, xp, "wifi/"+xe.Name())
						if err != nil {
							warnings = append(warnings, "归档 Wi-Fi 配置失败："+xe.Name())
							continue
						}
						wCount++
						wBytes += n
						totalFiles++
					}
					_ = os.Remove(wifiTmp)
					manifestItems = append(manifestItems, models.ManifestItem{
						ID:          it.ID,
						Name:        it.Name,
						Category:    it.Category,
						LogicalPath: it.LogicalPath,
						IsVirtual:   true,
						Encrypted:   true,
						SizeBytes:   wBytes,
						FileCount:   wCount,
						StorageRel:  "wifi/",
						Description: it.Description,
					})
					continue
				}

				if it.ID == "registry-navicat" {
					regTmpDir, err := os.MkdirTemp("", "revault-reg-*")
					if err != nil {
						warnings = append(warnings, "创建注册表临时目录失败："+err.Error())
						continue
					}
					regPath := filepath.Join(regTmpDir, "navicat.reg")
					tempFilesToShred = append(tempFilesToShred, regPath)
					_ = runHiddenCommand(`reg export "HKCU\Software\PremiumSoft" "`+regPath+`" /y`, 10*time.Second)
					if n, err := addFileToTar(tw, regPath, "registry/navicat.reg"); err == nil {
						totalFiles++
						manifestItems = append(manifestItems, models.ManifestItem{
							ID:          it.ID,
							Name:        it.Name,
							Category:    it.Category,
							LogicalPath: it.LogicalPath,
							IsVirtual:   true,
							Encrypted:   true,
							SizeBytes:   n,
							FileCount:   1,
							StorageRel:  "registry/navicat.reg",
							Description: it.Description,
						})
					} else {
						warnings = append(warnings, "导出 Navicat 注册表失败："+err.Error())
					}
					continue
				}

				prefix := "items/" + it.ID
				files, bytesAdded, itemWarns := addItemToTar(tw, it, prefix)
				warnings = append(warnings, itemWarns...)
				totalFiles += files
				manifestItems = append(manifestItems, models.ManifestItem{
					ID:          it.ID,
					Name:        it.Name,
					Category:    it.Category,
					LogicalPath: it.LogicalPath,
					IsDir:       it.IsDir,
					IsVirtual:   it.IsVirtual,
					Encrypted:   true,
					SkipCaches:  it.SkipCaches,
					SizeBytes:   bytesAdded,
					FileCount:   files,
					StorageRel:  prefix,
					Description: it.Description,
					RiskNote:    it.RiskNote,
				})
			}

			// Browser exported password CSVs
			for idx, att := range req.BrowserCSVs {
				step++
				emit("encrypt_vault", att.BrowserName+" CSV", step, totalSteps, "正在加密浏览器密码 CSV："+att.BrowserName)
				if att.CSVPath == "" {
					continue
				}
				safeName := fmt.Sprintf("%s_%s_%d.csv", sanitizeSlug(att.BrowserID), sanitizeSlug(att.ProfileName), idx+1)
				tarPath := "browser_csv/" + safeName
				if _, err := addFileToTar(tw, att.CSVPath, tarPath); err != nil {
					warnings = append(warnings, fmt.Sprintf("读取浏览器 CSV 失败 (%s): %v", att.BrowserName, err))
					continue
				}
				totalFiles++
				manifestCSVs = append(manifestCSVs, models.ManifestBrowserCSV{
					ID:                 fmt.Sprintf("csv-%d", idx+1),
					BrowserID:          att.BrowserID,
					BrowserName:        att.BrowserName,
					ProfileName:        att.ProfileName,
					FileName:           safeName,
					TarPath:            tarPath,
					PasswordManagerURL: defaultBrowserURL(att.BrowserID),
				})
				if req.ShredSourceCSVs {
					csvPathsToShred = append(csvPathsToShred, att.CSVPath)
				}
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("加密保险箱构建失败: %w", err)
		}

		// Explicitly shred temp exported files
		for _, tp := range tempFilesToShred {
			_ = crypto.ShredFile(tp)
		}
		tempFilesToShred = nil

		// Shred user-selected plaintext browser CSVs only after encrypted vault succeeded!
		for _, cp := range csvPathsToShred {
			if err := crypto.ShredFile(cp); err != nil {
				warnings = append(warnings, fmt.Sprintf("自动粉碎原 CSV 文件失败 (%s): %v", cp, err))
			}
		}

		encSHA256, encBytes, err = fileSHA256AndSize(vaultPath)
		if err != nil {
			return nil, err
		}
	}

	// 3. Snapshots (env vars, accounts inventory, installed apps, hosts, winget)
	step++
	emit("snapshots", "系统快照", step, totalSteps, "正在生成系统环境、账号资产清单与软件快照...")
	var hasEnv, hasSysAcc, hasApps, hasHosts, hasWinget bool
	if len(req.EnvVars) > 0 {
		if writeJSON(filepath.Join(snapDir, "environment.json"), req.EnvVars) == nil {
			hasEnv = true
		}
	}
	if len(req.SystemAccounts) > 0 {
		if writeJSON(filepath.Join(snapDir, "system_accounts.json"), req.SystemAccounts) == nil {
			hasSysAcc = true
		}
		_ = os.WriteFile(filepath.Join(snapDir, "system_accounts_guide.md"), []byte(buildAccountsGuideMarkdown(req.SystemAccounts, manifestCSVs)), 0644)
	}
	if len(req.InstalledApps) > 0 {
		if writeJSON(filepath.Join(snapDir, "installed_apps.json"), req.InstalledApps) == nil {
			hasApps = true
		}
	}
	if req.IncludeHosts {
		const hostsSrc = `C:\Windows\System32\drivers\etc\hosts`
		if data, err := os.ReadFile(hostsSrc); err == nil {
			if os.WriteFile(filepath.Join(snapDir, "hosts.bak"), data, 0644) == nil {
				hasHosts = true
			}
		}
	}
	if req.IncludeWinget {
		wingetOut := filepath.Join(snapDir, "winget_packages.json")
		if _, err := exec.LookPath("winget"); err == nil {
			_ = runHiddenCommand(`winget export -o "`+wingetOut+`" --accept-source-agreements --include-versions`, 25*time.Second)
			if fi, err := os.Stat(wingetOut); err == nil && fi.Size() > 0 {
				hasWinget = true
			}
		}
	}

	// 4. Write manifest & self-bundle portable executable
	step++
	emit("finalize", "清单与便携恢复端", step, totalSteps, "正在写入 manifest.json 并附带便携版 ReVault.exe...")
	sourceUser := req.SourceUsername
	if sourceUser == "" {
		sourceUser = scanner.CurrentUsername()
	}
	sourceProfile := req.SourceProfile
	if sourceProfile == "" {
		sourceProfile = scanner.CurrentPathEnv().UserProfile
	}

	manifest := models.VaultManifest{
		Version:           "1.0",
		CreatedAt:         time.Now().Format(time.RFC3339),
		SourceUsername:    sourceUser,
		SourceProfile:     sourceProfile,
		HasEncryptedVault: needEncryption,
		EncryptedSHA256:   encSHA256,
		EncryptedBytes:    encBytes,
		PlainBytes:        totalPlainBytes,
		Items:             manifestItems,
		BrowserCSVs:       manifestCSVs,
		HasEnvSnapshot:    hasEnv,
		HasHostsBackup:    hasHosts,
		HasSystemAccounts: hasSysAcc,
		HasInstalledApps:  hasApps,
		HasWingetExport:   hasWinget,
	}
	if err := writeJSON(filepath.Join(destAbs, "manifest.json"), manifest); err != nil {
		return nil, fmt.Errorf("写入 manifest.json 失败: %w", err)
	}

	// Bundle self executable into vault so user can restore right after formatting C:
	if exe, err := os.Executable(); err == nil {
		base := strings.ToLower(filepath.Base(exe))
		if !strings.Contains(base, ".test") && strings.HasSuffix(base, ".exe") {
			if err := copyFileSimple(exe, filepath.Join(destAbs, "ReVault.exe")); err != nil {
				warnings = append(warnings, "附带 ReVault.exe 便携恢复端失败："+err.Error())
			}
		}
	}

	emit("done", "完成", totalSteps, totalSteps, "备份完成！")
	dur := time.Since(start).Seconds()
	return &models.OperationResult{
		Success:         true,
		VaultDir:        destAbs,
		ItemsProcessed:  len(manifestItems) + len(manifestCSVs),
		FilesProcessed:  totalFiles,
		BytesProcessed:  totalPlainBytes + encBytes,
		EncryptedBytes:  encBytes,
		Warnings:        warnings,
		Summary:         fmt.Sprintf("已成功备份 %d 项资产（共 %d 个文件），耗时 %.1f 秒", len(manifestItems)+len(manifestCSVs), totalFiles, dur),
		DurationSeconds: dur,
	}, nil
}

func copyItemPlain(it models.BackupItem, targetRoot string) (int, int64, []string) {
	var files int
	var totalBytes int64
	var warnings []string

	info, err := os.Stat(it.SourcePath)
	if err != nil {
		return 0, 0, []string{fmt.Sprintf("无法访问 %s: %v", it.Name, err)}
	}
	if !info.IsDir() {
		dst := filepath.Join(targetRoot, filepath.Base(it.SourcePath))
		n, err := copyFileShared(it.SourcePath, dst)
		if err != nil {
			return 0, 0, []string{fmt.Sprintf("跳过被锁定文件 %s: %v", it.SourcePath, err)}
		}
		return 1, n, nil
	}

	_ = filepath.WalkDir(it.SourcePath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			if it.SkipCaches && path != it.SourcePath && scanner.IsCacheDirName(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(it.SourcePath, path)
		if err != nil {
			return nil
		}
		dst := filepath.Join(targetRoot, rel)
		n, err := copyFileShared(path, dst)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("跳过锁定/无权限文件: %s", rel))
			return nil
		}
		files++
		totalBytes += n
		return nil
	})
	return files, totalBytes, warnings
}

func addItemToTar(tw *tar.Writer, it models.BackupItem, prefix string) (int, int64, []string) {
	var files int
	var totalBytes int64
	var warnings []string

	info, err := os.Stat(it.SourcePath)
	if err != nil {
		return 0, 0, []string{fmt.Sprintf("无法访问 %s: %v", it.Name, err)}
	}
	if !info.IsDir() {
		tarName := prefix + "/" + filepath.Base(it.SourcePath)
		n, err := addFileToTar(tw, it.SourcePath, tarName)
		if err != nil {
			return 0, 0, []string{fmt.Sprintf("跳过文件 %s: %v", it.SourcePath, err)}
		}
		return 1, n, nil
	}

	_ = filepath.WalkDir(it.SourcePath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			if it.SkipCaches && path != it.SourcePath && scanner.IsCacheDirName(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(it.SourcePath, path)
		if err != nil {
			return nil
		}
		tarName := prefix + "/" + filepath.ToSlash(rel)
		n, err := addFileToTar(tw, path, tarName)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("跳过加密归档文件: %s", rel))
			return nil
		}
		files++
		totalBytes += n
		return nil
	})
	return files, totalBytes, warnings
}

func addFileToTar(tw *tar.Writer, srcPath, tarName string) (int64, error) {
	f, err := openFileSharedRead(srcPath)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return 0, err
	}
	hdr := &tar.Header{
		Name:    filepath.ToSlash(tarName),
		Size:    fi.Size(),
		Mode:    0600,
		ModTime: fi.ModTime(),
	}
	if err := tw.WriteHeader(hdr); err != nil {
		return 0, err
	}
	// Limit read to exact header size in case live file grows mid-copy
	return io.CopyN(tw, f, fi.Size())
}

func copyFileShared(src, dst string) (int64, error) {
	in, err := openFileSharedRead(src)
	if err != nil {
		return 0, err
	}
	defer in.Close()

	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return 0, err
	}
	out, err := os.Create(dst)
	if err != nil {
		return 0, err
	}
	n, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(dst)
		return 0, copyErr
	}
	if closeErr != nil {
		return 0, closeErr
	}
	return n, nil
}

func copyFileSimple(src, dst string) error {
	_, err := copyFileShared(src, dst)
	return err
}

func openFileSharedRead(path string) (*os.File, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(
		p,
		windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(h), path)
	if f == nil {
		_ = windows.CloseHandle(h)
		return nil, errors.New("failed to wrap file handle")
	}
	return f, nil
}

func getFreeSpaceBytes(dir string) (uint64, error) {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, err
	}
	var avail, total, totalFree uint64
	if err := windows.GetDiskFreeSpaceEx(p, &avail, &total, &totalFree); err != nil {
		return 0, err
	}
	return avail, nil
}

func fileSHA256AndSize(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0644)
}

func runHiddenCommand(cmdLine string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "cmd", "/c", cmdLine)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	return cmd.Run()
}

func sanitizeSlug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "profile"
	}
	return out
}

func defaultBrowserURL(browserID string) string {
	switch strings.ToLower(browserID) {
	case "chrome":
		return "chrome://password-manager/settings"
	case "edge":
		return "edge://wallet/passwords"
	case "brave":
		return "brave://password-manager/settings"
	case "vivaldi":
		return "vivaldi://settings/passwords"
	case "firefox":
		return "about:logins"
	default:
		return ""
	}
}

func buildAccountsGuideMarkdown(accounts []models.SystemAccountAsset, csvs []models.ManifestBrowserCSV) string {
	var b strings.Builder
	b.WriteString("# 系统已加载账号与凭据迁移清单\n\n")
	b.WriteString(fmt.Sprintf("生成时间：%s\n\n", time.Now().Format("2006-01-02 15:04:05")))
	if len(csvs) > 0 {
		b.WriteString("## 1. 已加密保存的浏览器密码 CSV\n\n")
		for _, c := range csvs {
			b.WriteString(fmt.Sprintf("- **%s (%s)**: `%s` (导入入口: `%s`)\n", c.BrowserName, c.ProfileName, c.FileName, c.PasswordManagerURL))
		}
		b.WriteString("\n")
	}
	b.WriteString("## 2. 系统凭据、远程桌面、映射盘与开发账号\n\n")
	b.WriteString("| 类型 | 目标/服务 | 用户名 | 可自动恢复 | 恢复说明 |\n")
	b.WriteString("| --- | --- | --- | --- | --- |\n")
	for _, a := range accounts {
		auto := "人工参考"
		if a.CanAutoRestore {
			auto = "自动恢复"
		}
		b.WriteString(fmt.Sprintf("| %s | %s | %s | %s | %s |\n", a.Kind, a.Target, a.Username, auto, a.RestoreHint))
	}
	return b.String()
}
