package scanner

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/imloama/urevault/internal/models"
	"golang.org/x/sys/windows/registry"
)

func runCommandUTF8(cmdLine string, timeout time.Duration) string {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "cmd", "/c", "chcp 65001 >nul & "+cmdLine)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = nil
	_ = cmd.Run()
	return out.String()
}

// ParseCmdkeyOutput supports both English and Simplified Chinese Windows localized cmdkey output.
func ParseCmdkeyOutput(raw string) []models.SystemAccountAsset {
	var assets []models.SystemAccountAsset
	var curTarget, curType, curUser string
	flush := func() {
		if curTarget == "" {
			return
		}
		target := strings.TrimSpace(curTarget)
		if strings.EqualFold(target, "*NONE*") || target == "" {
			curTarget, curType, curUser = "", "", ""
			return
		}
		assets = append(assets, models.SystemAccountAsset{
			Kind:           "windows_credential",
			Target:         target,
			Username:       strings.TrimSpace(curUser),
			Detail:         strings.TrimSpace(curType),
			CanAutoRestore: false,
			RestoreHint:    "Windows 凭据受 DPAPI 绑定；可对照此清单重新登录，或使用系统自带 credwiz 向导备份。",
		})
		curTarget, curType, curUser = "", "", ""
	}

	for _, line := range strings.Split(raw, "\n") {
		s := strings.TrimSpace(line)
		if s == "" {
			continue
		}
		lower := strings.ToLower(s)
		switch {
		case strings.HasPrefix(lower, "target:"):
			flush()
			curTarget = strings.TrimSpace(s[len("target:"):])
		case strings.HasPrefix(s, "目标:") || strings.HasPrefix(s, "目标："):
			flush()
			curTarget = trimAfterColon(s)
		case strings.HasPrefix(lower, "type:"):
			curType = strings.TrimSpace(s[len("type:"):])
		case strings.HasPrefix(s, "类型:") || strings.HasPrefix(s, "类型："):
			curType = trimAfterColon(s)
		case strings.HasPrefix(lower, "user:"):
			curUser = strings.TrimSpace(s[len("user:"):])
		case strings.HasPrefix(s, "用户:") || strings.HasPrefix(s, "用户：") || strings.HasPrefix(s, "用户名:") || strings.HasPrefix(s, "用户名："):
			curUser = trimAfterColon(s)
		}
	}
	flush()
	return assets
}

// ParseNetshWlanProfiles supports both English and Simplified Chinese Windows localized netsh output.
func ParseNetshWlanProfiles(raw string) []string {
	var profiles []string
	seen := map[string]bool{}
	for _, line := range strings.Split(raw, "\n") {
		s := strings.TrimSpace(line)
		var name string
		switch {
		case strings.HasPrefix(s, "All User Profile"):
			name = trimAfterColon(s)
		case strings.HasPrefix(s, "所有用户配置文件"):
			name = trimAfterColon(s)
		}
		name = strings.TrimSpace(name)
		if name != "" && !seen[name] {
			seen[name] = true
			profiles = append(profiles, name)
		}
	}
	return profiles
}

func trimAfterColon(s string) string {
	if idx := strings.Index(s, ":"); idx >= 0 {
		return strings.TrimSpace(s[idx+1:])
	}
	if idx := strings.Index(s, "："); idx >= 0 {
		return strings.TrimSpace(s[idx+len("："):])
	}
	return ""
}

func ScanSystemAccounts(env PathEnv) ([]models.SystemAccountAsset, []models.BackupItem, map[string]bool) {
	var assets []models.SystemAccountAsset
	var items []models.BackupItem
	claimed := map[string]bool{}

	// 1. Windows Credential Manager
	cmdkeyOut := runCommandUTF8("cmdkey /list", 6*time.Second)
	assets = append(assets, ParseCmdkeyOutput(cmdkeyOut)...)

	// 2. Saved RDP Servers & usernames
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Terminal Server Client\Servers`, registry.ENUMERATE_SUB_KEYS); err == nil {
		names, _ := k.ReadSubKeyNames(-1)
		_ = k.Close()
		for _, server := range names {
			sk, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Terminal Server Client\Servers\`+server, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			user, _, _ := sk.GetStringValue("UsernameHint")
			_ = sk.Close()
			assets = append(assets, models.SystemAccountAsset{
				Kind:           "rdp_server",
				Target:         server,
				Username:       user,
				Detail:         "远程桌面连接记录",
				CanAutoRestore: false,
				RestoreHint:    "重装后按主机地址和用户名重新发起 RDP 连接即可。",
			})
		}
	}

	// 3. Mapped SMB/NAS Network Drives
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Network`, registry.ENUMERATE_SUB_KEYS); err == nil {
		letters, _ := k.ReadSubKeyNames(-1)
		_ = k.Close()
		for _, letter := range letters {
			nk, err := registry.OpenKey(registry.CURRENT_USER, `Network\`+letter, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			remote, _, _ := nk.GetStringValue("RemotePath")
			user, _, _ := nk.GetStringValue("UserName")
			_ = nk.Close()
			if remote != "" {
				assets = append(assets, models.SystemAccountAsset{
					Kind:           "mapped_drive",
					Target:         strings.ToUpper(letter) + ": -> " + remote,
					Username:       user,
					Detail:         "网络映射盘",
					CanAutoRestore: false,
					RestoreHint:    "重装后可执行 net use 挂载该共享路径。",
				})
			}
		}
	}

	// 4. Wi-Fi Profiles (auto-restorable via encrypted XML export)
	wlanOut := runCommandUTF8("netsh wlan show profiles", 6*time.Second)
	wifiNames := ParseNetshWlanProfiles(wlanOut)
	for _, ssid := range wifiNames {
		assets = append(assets, models.SystemAccountAsset{
			Kind:           "wifi_profile",
			Target:         ssid,
			Username:       "",
			Detail:         "Wi-Fi 网络配置（含密钥）",
			CanAutoRestore: true,
			RestoreHint:    "备份时将通过主密码加密打包，新系统恢复后免输密码自动连网。",
		})
	}
	if len(wifiNames) > 0 {
		items = append(items, models.BackupItem{
			ID:           "wifi-profiles",
			Name:         "已保存的 Wi-Fi 账号与密码",
			Category:     models.CategorySystemAccount,
			SourcePath:   "netsh://wlan/profiles",
			LogicalPath:  "system://wifi-profiles",
			TotalBytes:   int64(len(wifiNames) * 2048),
			CleanBytes:   int64(len(wifiNames) * 2048),
			FileCount:    len(wifiNames),
			LastModified: time.Now().Format(time.RFC3339),
			Recommend:    models.RecommendMust,
			Selected:     true,
			Encrypt:      true,
			SkipCaches:   false,
			IsVirtual:    true,
			IsDir:        false,
			Description:  "导出本机保存的 " + itoa(len(wifiNames)) + " 个 Wi-Fi 配置并强制使用主密码 AES-256-GCM 加密，临时明文自动粉碎。",
			RiskNote:     "包含无线网络明文密钥，必须使用主密码加密保存。",
			Tags:         []string{"Wi-Fi", "网络账号", "加密"},
		})
	}

	// 5. Dev & Cloud CLI account files/directories
	type devSecretSpec struct {
		rel      string
		base     string
		name     string
		kind     string
		desc     string
		encrypt  bool
		must     bool
		isSecret bool
	}
	specs := []devSecretSpec{
		{rel: ".ssh", base: env.UserProfile, name: "SSH 密钥与主机配置 (.ssh)", kind: "ssh_key", desc: "SSH 私钥、公钥、config 与 known_hosts，重装后免重配 Git 与服务器免密。", encrypt: true, must: true, isSecret: true},
		{rel: ".gitconfig", base: env.UserProfile, name: "Git 全局配置 (.gitconfig)", kind: "git_identity", desc: "Git 用户名、邮箱、别名与代理配置。", encrypt: false, must: true},
		{rel: ".git-credentials", base: env.UserProfile, name: "Git 明文凭据 (.git-credentials)", kind: "git_identity", desc: "Git HTTP Token/账号凭据，强烈建议主密码加密。", encrypt: true, must: true, isSecret: true},
		{rel: ".aws", base: env.UserProfile, name: "AWS CLI 凭证 (.aws)", kind: "cloud_cli", desc: "AWS AccessKey 与 Profile 配置。", encrypt: true, must: true, isSecret: true},
		{rel: ".azure", base: env.UserProfile, name: "Azure CLI 凭证 (.azure)", kind: "cloud_cli", desc: "Azure CLI 登录状态与配置。", encrypt: true, must: false, isSecret: true},
		{rel: ".kube", base: env.UserProfile, name: "Kubernetes 配置 (.kube)", kind: "cloud_cli", desc: "kubectl 集群访问凭证 kubeconfig。", encrypt: true, must: true, isSecret: true},
		{rel: ".docker", base: env.UserProfile, name: "Docker 配置 (.docker)", kind: "cloud_cli", desc: "Docker 镜像仓库凭证与上下文配置。", encrypt: true, must: false, isSecret: true},
		{rel: ".npmrc", base: env.UserProfile, name: "npm 配置与 Token (.npmrc)", kind: "cloud_cli", desc: "npm 私有源地址与认证 Token。", encrypt: true, must: false, isSecret: true},
		{rel: ".pypirc", base: env.UserProfile, name: "PyPI 发布凭证 (.pypirc)", kind: "cloud_cli", desc: "Python 包仓库认证配置。", encrypt: true, must: false, isSecret: true},
		{rel: ".gnupg", base: env.UserProfile, name: "GPG 密钥环 (.gnupg)", kind: "ssh_key", desc: "GPG 签名与加密私钥。", encrypt: true, must: true, isSecret: true},
		{rel: `GitHub CLI`, base: env.AppData, name: "GitHub CLI 凭证 (gh)", kind: "cloud_cli", desc: "gh CLI 登录配置与 hosts.yml。", encrypt: true, must: false, isSecret: true},
	}

	for _, sp := range specs {
		full := filepath.Join(sp.base, sp.rel)
		fi, err := os.Stat(full)
		if err != nil {
			continue
		}
		if sp.base == env.UserProfile {
			claimed[strings.ToLower(sp.rel)] = true
		}
		sz := WalkSizeBounded(full)
		rec := models.RecommendRecommended
		if sp.must {
			rec = models.RecommendMust
		}
		risk := ""
		if sp.isSecret {
			risk = "包含敏感私钥或认证 Token，默认开启主密码 AES-256-GCM 加密。"
		}
		items = append(items, models.BackupItem{
			ID:              stableID("acct", sp.rel),
			Name:            sp.name,
			Category:        models.CategorySystemAccount,
			SourcePath:      full,
			LogicalPath:     ToLogicalPath(full, env),
			TotalBytes:      sz.TotalBytes,
			CleanBytes:      sz.CleanBytes,
			CacheBytes:      sz.CacheBytes,
			FileCount:       sz.FileCount,
			SizeApproximate: sz.Approximate,
			LastModified:    sz.LastModified.Format(time.RFC3339),
			Recommend:       rec,
			Selected:        true,
			Encrypt:         sp.encrypt,
			SkipCaches:      true,
			IsDir:           fi.IsDir(),
			Description:     sp.desc,
			RiskNote:        risk,
			Tags:            []string{"账号与密钥"},
		})

		detail := sp.desc
		if sp.rel == ".ssh" {
			assets = append(assets, models.SystemAccountAsset{
				Kind:           sp.kind,
				Target:         full,
				Username:       "",
				Detail:         "SSH 密钥目录（" + itoa(sz.FileCount) + " 个文件）",
				CanAutoRestore: true,
				RestoreHint:    "支持主密码加密备份与跨用户名自动恢复。",
			})
		} else {
			assets = append(assets, models.SystemAccountAsset{
				Kind:           sp.kind,
				Target:         sp.name,
				Username:       "",
				Detail:         detail,
				CanAutoRestore: true,
				RestoreHint:    "支持随备份仓一键无损恢复。",
			})
		}
	}

	return assets, items, claimed
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
