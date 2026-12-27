package scanner

import (
	"os"
	"testing"
)

func TestPathVarsLongestPrefixRoundtrip(t *testing.T) {
	oldEnv := PathEnv{
		UserProfile:  `C:\Users\Alice`,
		AppData:      `C:\Users\Alice\AppData\Roaming`,
		LocalAppData: `C:\Users\Alice\AppData\Local`,
		CRoot:        `C:\`,
	}
	newEnv := PathEnv{
		UserProfile:  `C:\Users\NewDev`,
		AppData:      `C:\Users\NewDev\AppData\Roaming`,
		LocalAppData: `C:\Users\NewDev\AppData\Local`,
		CRoot:        `C:\`,
	}

	cases := []struct {
		in      string
		logical string
		mapped  string
	}{
		{
			in:      `C:\Users\Alice\AppData\Local\Google\Chrome\User Data\Default`,
			logical: `{{LOCALAPPDATA}}\Google\Chrome\User Data\Default`,
			mapped:  `C:\Users\NewDev\AppData\Local\Google\Chrome\User Data\Default`,
		},
		{
			in:      `C:\Users\Alice\AppData\Roaming\Code\User`,
			logical: `{{APPDATA}}\Code\User`,
			mapped:  `C:\Users\NewDev\AppData\Roaming\Code\User`,
		},
		{
			in:      `C:\Users\Alice\.ssh`,
			logical: `{{USERPROFILE}}\.ssh`,
			mapped:  `C:\Users\NewDev\.ssh`,
		},
		{
			in:      `C:\Projects`,
			logical: `{{C_ROOT}}\Projects`,
			mapped:  `C:\Projects`,
		},
	}

	for _, tc := range cases {
		gotLogical := ToLogicalPath(tc.in, oldEnv)
		if gotLogical != tc.logical {
			t.Errorf("ToLogicalPath(%q) = %q, want %q", tc.in, gotLogical, tc.logical)
		}
		gotMapped := ResolveLogicalPath(gotLogical, newEnv)
		if gotMapped != tc.mapped {
			t.Errorf("ResolveLogicalPath(%q) = %q, want %q", gotLogical, gotMapped, tc.mapped)
		}
	}
}

func TestParseCmdkeyLocalized(t *testing.T) {
	enOut := `
Currently stored credentials:

    Target: LegacyGeneric:target=git:https://github.com
    Type: Generic
    User: alice

    Target: TERMSRV/192.0.2.10
    Type: Domain Password
    User: DOMAIN\bob
`
	enAssets := ParseCmdkeyOutput(enOut)
	if len(enAssets) != 2 {
		t.Fatalf("expected 2 EN assets, got %d", len(enAssets))
	}
	if enAssets[0].Username != "alice" || enAssets[1].Target != "TERMSRV/192.0.2.10" {
		t.Fatalf("unexpected EN parse result: %+v", enAssets)
	}

	zhOut := `
当前保存的凭据:

    目标: LegacyGeneric:target=vscode.github
    类型: 普通
    用户: zhangsan

    目标: Domain:target=198.51.100.20
    类型: 域密码
    用户名: WORK\lisi
`
	zhAssets := ParseCmdkeyOutput(zhOut)
	if len(zhAssets) != 2 {
		t.Fatalf("expected 2 ZH assets, got %d", len(zhAssets))
	}
	if zhAssets[0].Username != "zhangsan" || zhAssets[1].Username != `WORK\lisi` {
		t.Fatalf("unexpected ZH parse result: %+v", zhAssets)
	}
}

func TestParseNetshWlanProfilesLocalized(t *testing.T) {
	raw := `
Interfaces on interface Wi-Fi:
    All User Profile     : HomeWiFi-5G
    All User Profile     : Office_Net
接口 WLAN 上的配置文件:
    所有用户配置文件 : CafeWiFi
    所有用户配置文件 : HomeWiFi-5G
`
	got := ParseNetshWlanProfiles(raw)
	if len(got) != 3 {
		t.Fatalf("expected 3 unique profiles, got %v", got)
	}
}

func TestCRootFiltering(t *testing.T) {
	if !IsStandardCRootEntry("Windows") || !IsStandardCRootEntry("Program Files (x86)") || !IsStandardCRootEntry("pagefile.sys") {
		t.Fatalf("expected Windows system entries to be filtered")
	}
	if IsStandardCRootEntry("Projects") || IsStandardCRootEntry("CustomApp") || IsStandardCRootEntry("Workspace") {
		t.Fatalf("expected custom user folders to NOT be filtered")
	}
}

func TestRunFullScanSmoke(t *testing.T) {
	if os.Getenv("REVAULT_LIVE_SCAN_TEST") != "1" {
		t.Skip("set REVAULT_LIVE_SCAN_TEST=1 to run live host scan")
	}
	report := RunFullScan()
	if report == nil {
		t.Fatalf("RunFullScan returned nil")
	}
	if len(report.Disks) == 0 {
		t.Fatalf("expected at least 1 disk volume")
	}
	var cRootCount int
	for _, it := range report.Items {
		if it.Category == "c_root_custom" {
			cRootCount++
		}
	}
	// Log only aggregate counts (no usernames, targets, or credentials).
	t.Logf("disks=%d items=%d browsers=%d sys_accounts=%d env_vars=%d apps=%d c_root_custom=%d hosts_custom=%v",
		len(report.Disks),
		len(report.Items),
		len(report.Browsers),
		len(report.SystemAccounts),
		len(report.EnvVars),
		len(report.InstalledApps),
		cRootCount,
		report.HostsCustomized,
	)
}
