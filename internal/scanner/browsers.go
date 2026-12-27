package scanner

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/imloama/urevault/internal/models"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

type browserSpec struct {
	id         string
	name       string
	baseRel    string // relative to LocalAppData for Chromium, AppData for Firefox
	isFirefox  bool
	managerURL string
	exePaths   []string
	regAppKey  string
}

var knownBrowsers = []browserSpec{
	{
		id:         "chrome",
		name:       "Google Chrome",
		baseRel:    `Google\Chrome\User Data`,
		managerURL: "chrome://password-manager/settings",
		exePaths: []string{
			`C:\Program Files\Google\Chrome\Application\chrome.exe`,
			`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
		},
		regAppKey: `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\chrome.exe`,
	},
	{
		id:         "edge",
		name:       "Microsoft Edge",
		baseRel:    `Microsoft\Edge\User Data`,
		managerURL: "edge://wallet/passwords",
		exePaths: []string{
			`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
			`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
		},
		regAppKey: `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\msedge.exe`,
	},
	{
		id:         "brave",
		name:       "Brave Browser",
		baseRel:    `BraveSoftware\Brave-Browser\User Data`,
		managerURL: "brave://password-manager/settings",
		exePaths: []string{
			`C:\Program Files\BraveSoftware\Brave-Browser\Application\brave.exe`,
			`C:\Program Files (x86)\BraveSoftware\Brave-Browser\Application\brave.exe`,
		},
		regAppKey: `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\brave.exe`,
	},
	{
		id:         "vivaldi",
		name:       "Vivaldi",
		baseRel:    `Vivaldi\User Data`,
		managerURL: "vivaldi://settings/passwords",
		exePaths: []string{
			`C:\Program Files\Vivaldi\Application\vivaldi.exe`,
		},
		regAppKey: `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\vivaldi.exe`,
	},
	{
		id:         "firefox",
		name:       "Mozilla Firefox",
		baseRel:    `Mozilla\Firefox\Profiles`,
		isFirefox:  true,
		managerURL: "about:logins",
		exePaths: []string{
			`C:\Program Files\Mozilla Firefox\firefox.exe`,
			`C:\Program Files (x86)\Mozilla Firefox\firefox.exe`,
		},
		regAppKey: `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\firefox.exe`,
	},
}

func ScanBrowsers(env PathEnv) ([]models.BackupItem, []models.BrowserAccountStatus) {
	var items []models.BackupItem
	var statuses []models.BrowserAccountStatus

	for _, spec := range knownBrowsers {
		baseDir := filepath.Join(env.LocalAppData, spec.baseRel)
		if spec.isFirefox {
			baseDir = filepath.Join(env.AppData, spec.baseRel)
		}
		if _, err := os.Stat(baseDir); err != nil {
			continue
		}

		exePath := findBrowserExe(spec, env)
		if spec.isFirefox {
			fi, fs := scanFirefoxProfiles(spec, baseDir, exePath, env)
			items = append(items, fi...)
			statuses = append(statuses, fs...)
		} else {
			ci, cs := scanChromiumProfiles(spec, baseDir, exePath, env)
			items = append(items, ci...)
			statuses = append(statuses, cs...)
		}
	}
	return items, statuses
}

func FindBrowserExeByID(browserID string) string {
	id := strings.ToLower(strings.TrimSpace(browserID))
	env := CurrentPathEnv()
	for _, spec := range knownBrowsers {
		if spec.id == id {
			return findBrowserExe(spec, env)
		}
	}
	return ""
}

func findBrowserExe(spec browserSpec, env PathEnv) string {
	for _, p := range spec.exePaths {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if spec.id == "chrome" {
		p := filepath.Join(env.LocalAppData, `Google\Chrome\Application\chrome.exe`)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if spec.regAppKey != "" {
		for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
			k, err := registry.OpenKey(root, spec.regAppKey, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			val, _, err := k.GetStringValue("")
			_ = k.Close()
			if err == nil && val != "" {
				if _, err := os.Stat(val); err == nil {
					return val
				}
			}
		}
	}
	return ""
}

func scanChromiumProfiles(spec browserSpec, userDataDir, exePath string, env PathEnv) ([]models.BackupItem, []models.BrowserAccountStatus) {
	entries, err := os.ReadDir(userDataDir)
	if err != nil {
		return nil, nil
	}

	var items []models.BackupItem
	var statuses []models.BrowserAccountStatus

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if name != "Default" && !strings.HasPrefix(name, "Profile ") {
			continue
		}
		profileDir := filepath.Join(userDataDir, name)
		sz := WalkSizeBounded(profileDir)
		if sz.FileCount == 0 {
			continue
		}

		loginPath := filepath.Join(profileDir, "Login Data")
		hasLogin, loginSize, estCount := inspectChromiumLoginData(loginPath)

		statuses = append(statuses, models.BrowserAccountStatus{
			BrowserID:             spec.id,
			BrowserName:           spec.name,
			ExePath:               exePath,
			ProfileName:           name,
			ProfilePath:           profileDir,
			HasLoginData:          hasLogin,
			LoginDBBytes:          loginSize,
			EstimatedAccountCount: estCount,
			PasswordManagerURL:    spec.managerURL,
		})

		risk := "重装系统后，浏览器本地密文（Cookies/密码）受 Windows DPAPI 绑定会失效！书签/历史/扩展可无损保留，但密码请前往「账号与凭据中心」导出 CSV 并主密码加密。"
		items = append(items, models.BackupItem{
			ID:              stableID("browser", spec.id+"-"+name),
			Name:            fmt.Sprintf("%s (%s)", spec.name, name),
			Category:        models.CategoryBrowser,
			SourcePath:      profileDir,
			LogicalPath:     ToLogicalPath(profileDir, env),
			TotalBytes:      sz.TotalBytes,
			CleanBytes:      sz.CleanBytes,
			CacheBytes:      sz.CacheBytes,
			FileCount:       sz.FileCount,
			SizeApproximate: sz.Approximate,
			LastModified:    sz.LastModified.Format(time.RFC3339),
			Recommend:       models.RecommendMust,
			Selected:        true,
			Encrypt:         false,
			SkipCaches:      true,
			IsDir:           true,
			Description:     "保留书签、历史记录、扩展程序及本地配置（默认自动剔除数 GB 缓存）。",
			RiskNote:        risk,
			Tags:            []string{"浏览器", spec.name},
		})
	}
	return items, statuses
}

func scanFirefoxProfiles(spec browserSpec, profilesDir, exePath string, env PathEnv) ([]models.BackupItem, []models.BrowserAccountStatus) {
	entries, err := os.ReadDir(profilesDir)
	if err != nil {
		return nil, nil
	}

	var items []models.BackupItem
	var statuses []models.BrowserAccountStatus

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		profileDir := filepath.Join(profilesDir, name)
		sz := WalkSizeBounded(profileDir)
		if sz.FileCount == 0 {
			continue
		}

		loginsJSON := filepath.Join(profileDir, "logins.json")
		hasLogin, loginSize, exactCount := inspectFirefoxLogins(loginsJSON)

		statuses = append(statuses, models.BrowserAccountStatus{
			BrowserID:             spec.id,
			BrowserName:           spec.name,
			ExePath:               exePath,
			ProfileName:           name,
			ProfilePath:           profileDir,
			HasLoginData:          hasLogin,
			LoginDBBytes:          loginSize,
			EstimatedAccountCount: exactCount,
			PasswordManagerURL:    spec.managerURL,
		})

		items = append(items, models.BackupItem{
			ID:              stableID("browser", spec.id+"-"+name),
			Name:            fmt.Sprintf("%s (%s)", spec.name, name),
			Category:        models.CategoryBrowser,
			SourcePath:      profileDir,
			LogicalPath:     ToLogicalPath(profileDir, env),
			TotalBytes:      sz.TotalBytes,
			CleanBytes:      sz.CleanBytes,
			CacheBytes:      sz.CacheBytes,
			FileCount:       sz.FileCount,
			SizeApproximate: sz.Approximate,
			LastModified:    sz.LastModified.Format(time.RFC3339),
			Recommend:       models.RecommendMust,
			Selected:        true,
			Encrypt:         true,
			SkipCaches:      true,
			IsDir:           true,
			Description:     "Firefox Profile 可跨系统直接恢复书签、历史、扩展及大部分登录数据，建议启用主密码加密。",
			RiskNote:        "建议备份前先关闭 Firefox，并在「账号与凭据中心」额外导出一次 CSV 做双保险。",
			Tags:            []string{"浏览器", "Firefox"},
		})
	}
	return items, statuses
}

// inspectChromiumLoginData opens Login Data with full share flags strictly to check existence
// and estimate saved URL entry count without ever reading or decrypting password_value blobs.
func inspectChromiumLoginData(path string) (exists bool, size int64, estCount int) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false, 0, 0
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
		return false, 0, 0
	}
	defer windows.CloseHandle(h)

	f := os.NewFile(uintptr(h), path)
	if f == nil {
		return false, 0, 0
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return false, 0, 0
	}
	size = fi.Size()
	if size == 0 {
		return true, 0, 0
	}
	const maxRead = 32 * 1024 * 1024
	data, err := io.ReadAll(io.LimitReader(f, maxRead))
	if err != nil {
		return true, size, 0
	}
	// Heuristic count of http/https origin markers in SQLite page payload (read-only metadata estimate).
	count := bytes.Count(data, []byte("https://")) + bytes.Count(data, []byte("http://"))
	// Each Chromium login record stores origin_url + action_url + signon_realm (~3 refs per entry).
	if count > 0 {
		estCount = (count + 2) / 3
	}
	return true, size, estCount
}

func inspectFirefoxLogins(path string) (exists bool, size int64, count int) {
	fi, err := os.Stat(path)
	if err != nil {
		return false, 0, 0
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return true, fi.Size(), 0
	}
	var payload struct {
		Logins []json.RawMessage `json:"logins"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return true, fi.Size(), 0
	}
	return true, fi.Size(), len(payload.Logins)
}
