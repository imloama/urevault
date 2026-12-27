package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/imloama/urevault/internal/models"
	"golang.org/x/sys/windows/registry"
)

var pureCacheDotDirs = map[string]bool{
	".cache":         true,
	".npm":           true,
	".yarn":          true,
	".pnpm-store":    true,
	".parcel-cache":  true,
	".electron-gyp":  true,
	".node-gyp":      true,
	".m2":            true,
	".gradle":        true,
	".nuget":         true,
	".thumbnails":    true,
	".local":         true,
}

var heavySDKDotDirs = map[string]bool{
	".conda":   true,
	".cargo":   true,
	".rustup":  true,
	".android": true,
	".ollama":  true,
	".nvm":     true,
	".volta":   true,
	".pyenv":   true,
	".sdkman":  true,
}

var highValueAIDotDirs = map[string]bool{
	".gemini":  true,
	".claude":  true,
	".codex":   true,
	".agents":  true,
	".cursor":  true,
	".vscode":  true,
	".copilot": true,
	".codeium": true,
	".config":  true,
}

func ScanUserDirsAndAppData(env PathEnv, claimedDotEntries map[string]bool) []models.BackupItem {
	var items []models.BackupItem

	// 1. Standard user folders
	stdDirs := []struct {
		name     string
		label    string
		desc     string
		selected bool
		rec      models.RecommendLevel
	}{
		{"Desktop", "桌面 (Desktop)", "桌面上的文件与快捷方式。", true, models.RecommendMust},
		{"Documents", "文档 (Documents)", "个人文档、项目配置与部分软件数据（如微信/QQ 默认路径）。", true, models.RecommendMust},
		{"Downloads", "下载 (Downloads)", "浏览器与软件下载的文件，体积可能较大，请按需勾选。", false, models.RecommendOptional},
		{"Pictures", "图片 (Pictures)", "个人图片与截图。", false, models.RecommendOptional},
		{"Videos", "视频 (Videos)", "个人视频文件，通常体积较大。", false, models.RecommendOptional},
	}
	for _, sd := range stdDirs {
		p := filepath.Join(env.UserProfile, sd.name)
		if _, err := os.Stat(p); err != nil {
			continue
		}
		sz := WalkSizeBounded(p)
		if sz.FileCount == 0 && sz.TotalBytes == 0 {
			continue
		}
		items = append(items, models.BackupItem{
			ID:              stableID("user", sd.name),
			Name:            sd.label,
			Category:        models.CategoryUserData,
			SourcePath:      p,
			LogicalPath:     ToLogicalPath(p, env),
			TotalBytes:      sz.TotalBytes,
			CleanBytes:      sz.CleanBytes,
			CacheBytes:      sz.CacheBytes,
			FileCount:       sz.FileCount,
			SizeApproximate: sz.Approximate,
			LastModified:    sz.LastModified.Format(time.RFC3339),
			Recommend:       sd.rec,
			Selected:        sd.selected,
			Encrypt:         false,
			SkipCaches:      true,
			IsDir:           true,
			Description:     sd.desc,
			Tags:            []string{"用户目录"},
		})
	}

	// 2. Dedicated detection for WeChat / QQ chat records inside Documents
	chatFolders := []struct {
		rel   string
		label string
	}{
		{`Documents\WeChat Files`, "微信聊天记录 (WeChat Files)"},
		{`Documents\xwechat_files`, "新版微信聊天记录 (xwechat_files)"},
		{`Documents\Tencent Files`, "QQ 聊天记录 (Tencent Files)"},
	}
	for _, cf := range chatFolders {
		p := filepath.Join(env.UserProfile, cf.rel)
		if _, err := os.Stat(p); err != nil {
			continue
		}
		sz := WalkSizeBounded(p)
		if sz.FileCount == 0 {
			continue
		}
		items = append(items, models.BackupItem{
			ID:              stableID("chat", cf.rel),
			Name:            cf.label,
			Category:        models.CategoryUserData,
			SourcePath:      p,
			LogicalPath:     ToLogicalPath(p, env),
			TotalBytes:      sz.TotalBytes,
			CleanBytes:      sz.CleanBytes,
			CacheBytes:      sz.CacheBytes,
			FileCount:       sz.FileCount,
			SizeApproximate: sz.Approximate,
			LastModified:    sz.LastModified.Format(time.RFC3339),
			Recommend:       models.RecommendRecommended,
			Selected:        false,
			Encrypt:         false,
			SkipCaches:      true,
			IsDir:           true,
			Description:     "检测到本地聊天记录目录；若已勾选整个「文档」，建议二选一避免重复备份。",
			RiskNote:        "请同时在微信/QQ「设置 → 文件管理」确认实际存储路径是否在其它盘。",
			Tags:            []string{"聊天记录"},
		})
	}

	// 3. All dot directories / dot files in USERPROFILE not already claimed
	entries, err := os.ReadDir(env.UserProfile)
	if err == nil {
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasPrefix(name, ".") || name == "." || name == ".." {
				continue
			}
			lower := strings.ToLower(name)
			if claimedDotEntries[lower] {
				continue
			}
			full := filepath.Join(env.UserProfile, name)
			sz := WalkSizeBounded(full)
			if sz.FileCount == 0 && sz.TotalBytes == 0 {
				continue
			}

			rec := models.RecommendOptional
			selected := false
			encrypt := false
			desc := "用户目录下的隐藏配置目录，建议按实际使用软件勾选。"
			tags := []string{"隐藏配置"}

			switch {
			case pureCacheDotDirs[lower]:
				rec = models.RecommendCacheSkip
				desc = "主要为包管理缓存或临时文件，重装后可自动重新下载，通常无需备份。"
				tags = []string{"缓存", "可跳过"}
			case heavySDKDotDirs[lower]:
				rec = models.RecommendOptional
				desc = "开发环境/SDK 目录，可能含大量下载缓存，默认剔除缓存目录。"
				tags = []string{"开发环境"}
			case highValueAIDotDirs[lower]:
				rec = models.RecommendRecommended
				selected = true
				encrypt = strings.Contains(lower, "claude") || strings.Contains(lower, "gemini") || strings.Contains(lower, "codex") || strings.Contains(lower, "copilot")
				desc = "AI 助手、编辑器或 CLI 工具配置目录（可能包含插件、规则、记忆与登录状态）。"
				tags = []string{"AI/开发配置"}
			}

			items = append(items, models.BackupItem{
				ID:              stableID("dot", name),
				Name:            name,
				Category:        models.CategoryDevConfig,
				SourcePath:      full,
				LogicalPath:     ToLogicalPath(full, env),
				TotalBytes:      sz.TotalBytes,
				CleanBytes:      sz.CleanBytes,
				CacheBytes:      sz.CacheBytes,
				FileCount:       sz.FileCount,
				SizeApproximate: sz.Approximate,
				LastModified:    sz.LastModified.Format(time.RFC3339),
				Recommend:       rec,
				Selected:        selected,
				Encrypt:         encrypt,
				SkipCaches:      true,
				IsDir:           entry.IsDir(),
				Description:     desc,
				Tags:            tags,
			})
		}
	}

	// 4. Curated AppData software configs
	type appDataSpec struct {
		base    string
		rel     string
		name    string
		desc    string
		rec     models.RecommendLevel
		encrypt bool
	}
	appSpecs := []appDataSpec{
		{env.AppData, `Code\User`, "VS Code 用户配置 (settings/keybindings/snippets)", "VS Code 设置、快捷键与代码片段。", models.RecommendRecommended, false},
		{env.AppData, `Cursor\User`, "Cursor 编辑器配置", "Cursor 编辑器设置、快捷键与片段。", models.RecommendRecommended, false},
		{env.AppData, `JetBrains`, "JetBrains IDE 配置", "IntelliJ / GoLand / PyCharm / WebStorm 本地配置。", models.RecommendOptional, false},
		{env.AppData, `DBeaverData`, "DBeaver 数据库连接配置", "数据库连接信息与 SQL 脚本工作区。", models.RecommendRecommended, true},
		{env.AppData, `Postman`, "Postman 接口集合与配置", "Postman 本地缓存与环境数据。", models.RecommendOptional, true},
		{env.AppData, `apifox`, "Apifox 本地数据", "Apifox 客户端本地配置。", models.RecommendOptional, true},
		{env.AppData, `Sublime Text`, "Sublime Text 配置", "Sublime 插件与用户配置。", models.RecommendOptional, false},
		{env.AppData, `obsidian`, "Obsidian 应用配置", "Obsidian 客户端设置与状态。", models.RecommendOptional, false},
		{env.AppData, `Typora`, "Typora 配置与主题", "Typora 偏好设置与自定义主题。", models.RecommendOptional, false},
		{env.AppData, `Termius`, "Termius SSH 客户端数据", "Termius 本地主机与连接配置。", models.RecommendRecommended, true},
		{env.AppData, `WindTerm`, "WindTerm 终端配置", "WindTerm 会话与连接数据。", models.RecommendRecommended, true},
		{env.AppData, `MobaXterm`, "MobaXterm 会话配置", "MobaXterm 终端连接会话。", models.RecommendRecommended, true},
		{env.AppData, `FileZilla`, "FileZilla 站点配置", "FTP/SFTP 站点连接信息（建议加密）。", models.RecommendRecommended, true},
		{env.AppData, `Microsoft\Windows\Start Menu\Programs\Startup`, "开机自启项 (Startup)", "当前用户的开机自动启动快捷方式。", models.RecommendOptional, false},
	}

	for _, sp := range appSpecs {
		full := filepath.Join(sp.base, sp.rel)
		if _, err := os.Stat(full); err != nil {
			continue
		}
		sz := WalkSizeBounded(full)
		if sz.FileCount == 0 {
			continue
		}
		items = append(items, models.BackupItem{
			ID:              stableID("appdata", sp.rel),
			Name:            sp.name,
			Category:        models.CategoryAppData,
			SourcePath:      full,
			LogicalPath:     ToLogicalPath(full, env),
			TotalBytes:      sz.TotalBytes,
			CleanBytes:      sz.CleanBytes,
			CacheBytes:      sz.CacheBytes,
			FileCount:       sz.FileCount,
			SizeApproximate: sz.Approximate,
			LastModified:    sz.LastModified.Format(time.RFC3339),
			Recommend:       sp.rec,
			Selected:        sp.rec == models.RecommendRecommended,
			Encrypt:         sp.encrypt,
			SkipCaches:      true,
			IsDir:           true,
			Description:     sp.desc,
			Tags:            []string{"AppData"},
		})
	}

	// Windows Terminal settings inside Packages
	pkgDir := filepath.Join(env.LocalAppData, "Packages")
	if entries, err := os.ReadDir(pkgDir); err == nil {
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "Microsoft.WindowsTerminal_") {
				settingsPath := filepath.Join(pkgDir, e.Name(), "LocalState", "settings.json")
				if fi, err := os.Stat(settingsPath); err == nil {
					items = append(items, models.BackupItem{
						ID:           "appdata-windows-terminal",
						Name:         "Windows Terminal 配置 (settings.json)",
						Category:     models.CategoryAppData,
						SourcePath:   settingsPath,
						LogicalPath:  ToLogicalPath(settingsPath, env),
						TotalBytes:   fi.Size(),
						CleanBytes:   fi.Size(),
						FileCount:    1,
						LastModified: fi.ModTime().Format(time.RFC3339),
						Recommend:    models.RecommendRecommended,
						Selected:     true,
						Encrypt:      false,
						IsDir:        false,
						Description:  "Windows 终端配色、快捷键与配置文件。",
						Tags:         []string{"AppData", "终端"},
					})
				}
				break
			}
		}
	}

	// Check Navicat registry presence
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\PremiumSoft`, registry.ENUMERATE_SUB_KEYS); err == nil {
		subs, _ := k.ReadSubKeyNames(-1)
		_ = k.Close()
		if len(subs) > 0 {
			items = append(items, models.BackupItem{
				ID:           "registry-navicat",
				Name:         "Navicat 数据库连接注册表配置",
				Category:     models.CategoryAppData,
				SourcePath:   `HKCU\Software\PremiumSoft`,
				LogicalPath:  `registry://HKCU/Software/PremiumSoft`,
				TotalBytes:   16384,
				CleanBytes:   16384,
				FileCount:    len(subs),
				LastModified: time.Now().Format(time.RFC3339),
				Recommend:    models.RecommendRecommended,
				Selected:     true,
				Encrypt:      true,
				IsVirtual:    true,
				Description:  "检测到 Navicat 连接注册表项，将加密导出为 .reg 文件；同时建议在 Navicat 内执行「导出连接」。",
				RiskNote:     "包含数据库连接地址与加密凭据，默认开启主密码加密。",
				Tags:         []string{"数据库", "注册表", "加密"},
			})
		}
	}

	return items
}
