package scanner

import (
	"os"
	"sort"
	"strings"

	"github.com/imloama/urevault/internal/models"
	"golang.org/x/sys/windows/registry"
)

func ScanEnvVars() []models.EnvVarEntry {
	var out []models.EnvVarEntry
	out = append(out, readEnvKey(registry.CURRENT_USER, `Environment`, "User")...)
	out = append(out, readEnvKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`, "System")...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Scope != out[j].Scope {
			return out[i].Scope == "User"
		}
		if out[i].PointsToNonCDrive != out[j].PointsToNonCDrive {
			return out[i].PointsToNonCDrive
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func readEnvKey(root registry.Key, path string, scope string) []models.EnvVarEntry {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return nil
	}
	defer k.Close()

	names, err := k.ReadValueNames(-1)
	if err != nil {
		return nil
	}
	var out []models.EnvVarEntry
	for _, name := range names {
		val, valType, err := k.GetStringValue(name)
		if err != nil {
			continue
		}
		kind := "REG_SZ"
		if valType == registry.EXPAND_SZ {
			kind = "REG_EXPAND_SZ"
		}
		out = append(out, models.EnvVarEntry{
			Scope:             scope,
			Name:              name,
			Value:             val,
			Kind:              kind,
			PointsToNonCDrive: valuePointsToNonCDrive(val),
		})
	}
	return out
}

func valuePointsToNonCDrive(val string) bool {
	upper := strings.ToUpper(val)
	for letter := byte('D'); letter <= byte('Z'); letter++ {
		if strings.Contains(upper, string(letter)+`:\`) || strings.Contains(upper, string(letter)+`:/`) {
			return true
		}
	}
	return false
}

func ScanInstalledApps() []models.InstalledAppEntry {
	type regLoc struct {
		root registry.Key
		path string
	}
	locs := []regLoc{
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.CURRENT_USER, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
	}

	seen := map[string]bool{}
	var apps []models.InstalledAppEntry
	for _, loc := range locs {
		k, err := registry.OpenKey(loc.root, loc.path, registry.ENUMERATE_SUB_KEYS)
		if err != nil {
			continue
		}
		subNames, _ := k.ReadSubKeyNames(-1)
		_ = k.Close()
		for _, sub := range subNames {
			sk, err := registry.OpenKey(loc.root, loc.path+`\`+sub, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			name, _, _ := sk.GetStringValue("DisplayName")
			ver, _, _ := sk.GetStringValue("DisplayVersion")
			pub, _, _ := sk.GetStringValue("Publisher")
			instLoc, _, _ := sk.GetStringValue("InstallLocation")
			_ = sk.Close()

			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			key := strings.ToLower(name)
			if seen[key] {
				continue
			}
			seen[key] = true
			onC := true
			trimmedLoc := strings.ToUpper(strings.TrimSpace(instLoc))
			if len(trimmedLoc) >= 2 && trimmedLoc[1] == ':' && trimmedLoc[0] != 'C' {
				onC = false
			}
			apps = append(apps, models.InstalledAppEntry{
				Name:            name,
				Version:         strings.TrimSpace(ver),
				Publisher:       strings.TrimSpace(pub),
				InstallLocation: strings.TrimSpace(instLoc),
				OnCDrive:        onC,
			})
		}
	}

	sort.Slice(apps, func(i, j int) bool {
		return strings.ToLower(apps[i].Name) < strings.ToLower(apps[j].Name)
	})
	return apps
}

func IsHostsCustomized() bool {
	const hostsPath = `C:\Windows\System32\drivers\etc\hosts`
	data, err := os.ReadFile(hostsPath)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		s := strings.TrimSpace(line)
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		if strings.Contains(s, "localhost") {
			continue
		}
		return true
	}
	return false
}
