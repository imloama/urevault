package scanner

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	TokenLocalAppData = "{{LOCALAPPDATA}}"
	TokenAppData      = "{{APPDATA}}"
	TokenUserProfile  = "{{USERPROFILE}}"
	TokenCRoot        = "{{C_ROOT}}"
)

type PathEnv struct {
	UserProfile  string
	AppData      string
	LocalAppData string
	CRoot        string
}

func CurrentPathEnv() PathEnv {
	profile := os.Getenv("USERPROFILE")
	if profile == "" {
		profile, _ = os.UserHomeDir()
	}
	appData := os.Getenv("APPDATA")
	if appData == "" && profile != "" {
		appData = filepath.Join(profile, "AppData", "Roaming")
	}
	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" && profile != "" {
		localAppData = filepath.Join(profile, "AppData", "Local")
	}
	sysDrive := os.Getenv("SystemDrive")
	if sysDrive == "" {
		sysDrive = "C:"
	}
	return PathEnv{
		UserProfile:  filepath.Clean(profile),
		AppData:      filepath.Clean(appData),
		LocalAppData: filepath.Clean(localAppData),
		CRoot:        strings.TrimSuffix(sysDrive, `\`) + `\`,
	}
}

func PathEnvForProfile(userProfile string) PathEnv {
	p := filepath.Clean(userProfile)
	vol := filepath.VolumeName(p)
	if vol == "" {
		vol = "C:"
	}
	return PathEnv{
		UserProfile:  p,
		AppData:      filepath.Join(p, "AppData", "Roaming"),
		LocalAppData: filepath.Join(p, "AppData", "Local"),
		CRoot:        vol + `\`,
	}
}

// ToLogicalPath always matches longest known prefix first (LOCALAPPDATA / APPDATA before USERPROFILE).
func ToLogicalPath(physical string, env PathEnv) string {
	clean := filepath.Clean(physical)
	lower := strings.ToLower(clean)

	type pair struct {
		prefix string
		token  string
	}
	pairs := []pair{
		{strings.ToLower(filepath.Clean(env.LocalAppData)), TokenLocalAppData},
		{strings.ToLower(filepath.Clean(env.AppData)), TokenAppData},
		{strings.ToLower(filepath.Clean(env.UserProfile)), TokenUserProfile},
	}
	for _, p := range pairs {
		if p.prefix == "" || p.prefix == "." {
			continue
		}
		if lower == p.prefix {
			return p.token
		}
		sepPrefix := strings.TrimSuffix(p.prefix, `\`) + `\`
		if strings.HasPrefix(lower, sepPrefix) {
			rest := clean[len(sepPrefix):]
			return p.token + `\` + rest
		}
	}

	cRootLower := strings.ToLower(strings.TrimSuffix(env.CRoot, `\`) + `\`)
	if strings.HasPrefix(lower, cRootLower) {
		rest := clean[len(cRootLower):]
		return TokenCRoot + `\` + rest
	}
	return clean
}

func ResolveLogicalPath(logical string, env PathEnv) string {
	switch {
	case logical == TokenLocalAppData:
		return env.LocalAppData
	case strings.HasPrefix(logical, TokenLocalAppData+`\`):
		return filepath.Join(env.LocalAppData, strings.TrimPrefix(logical, TokenLocalAppData+`\`))
	case logical == TokenAppData:
		return env.AppData
	case strings.HasPrefix(logical, TokenAppData+`\`):
		return filepath.Join(env.AppData, strings.TrimPrefix(logical, TokenAppData+`\`))
	case logical == TokenUserProfile:
		return env.UserProfile
	case strings.HasPrefix(logical, TokenUserProfile+`\`):
		return filepath.Join(env.UserProfile, strings.TrimPrefix(logical, TokenUserProfile+`\`))
	case logical == TokenCRoot:
		return env.CRoot
	case strings.HasPrefix(logical, TokenCRoot+`\`):
		return filepath.Join(env.CRoot, strings.TrimPrefix(logical, TokenCRoot+`\`))
	default:
		return logical
	}
}

func lookupEnv(key string) (string, bool) {
	return os.LookupEnv(key)
}
