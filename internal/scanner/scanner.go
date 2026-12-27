package scanner

import (
	"os"
	"strings"
	"time"

	"github.com/imloama/urevault/internal/models"
)

func CurrentUsername() string {
	if u := os.Getenv("USERNAME"); u != "" {
		return u
	}
	return "User"
}

func RunFullScan() *models.ScanReport {
	env := CurrentPathEnv()
	disks := ScanDisks()

	var allItems []models.BackupItem
	browserItems, browsers := ScanBrowsers(env)
	allItems = append(allItems, browserItems...)

	sysAccounts, accountItems, claimedDots := ScanSystemAccounts(env)
	allItems = append(allItems, accountItems...)

	userItems := ScanUserDirsAndAppData(env, claimedDots)
	allItems = append(allItems, userItems...)

	crootItems := ScanCRootCustom(env)
	allItems = append(allItems, crootItems...)

	envVars := ScanEnvVars()
	apps := ScanInstalledApps()
	hostsCustom := IsHostsCustomized()

	// Ensure deterministic order: must -> recommended -> optional -> cache_skip
	rank := func(r models.RecommendLevel) int {
		switch r {
		case models.RecommendMust:
			return 0
		case models.RecommendRecommended:
			return 1
		case models.RecommendOptional:
			return 2
		default:
			return 3
		}
	}
	sortItemsStable(allItems, func(a, b models.BackupItem) bool {
		ra, rb := rank(a.Recommend), rank(b.Recommend)
		if ra != rb {
			return ra < rb
		}
		if a.Category != b.Category {
			return a.Category < b.Category
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})

	return &models.ScanReport{
		ScannedAt:       time.Now().Format(time.RFC3339),
		CurrentUsername: CurrentUsername(),
		UserProfileDir:  env.UserProfile,
		AppDataDir:      env.AppData,
		LocalAppDataDir: env.LocalAppData,
		Disks:           disks,
		Items:           allItems,
		Browsers:        browsers,
		SystemAccounts:  sysAccounts,
		EnvVars:         envVars,
		InstalledApps:   apps,
		HostsCustomized: hostsCustom,
	}
}

func sortItemsStable(items []models.BackupItem, less func(a, b models.BackupItem) bool) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && less(items[j], items[j-1]); j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
}
