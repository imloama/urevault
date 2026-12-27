package models

type ItemCategory string

const (
	CategoryBrowser       ItemCategory = "browser"
	CategorySystemAccount ItemCategory = "system_account"
	CategoryDevConfig     ItemCategory = "dev_config"
	CategoryUserData      ItemCategory = "user_data"
	CategoryAppData       ItemCategory = "appdata"
	CategoryCRootCustom   ItemCategory = "c_root_custom"
	CategoryEnvProgram    ItemCategory = "env_program"
)

type RecommendLevel string

const (
	RecommendMust        RecommendLevel = "must"
	RecommendRecommended RecommendLevel = "recommended"
	RecommendOptional    RecommendLevel = "optional"
	RecommendCacheSkip   RecommendLevel = "cache_skip"
)

type DiskVolume struct {
	DriveLetter   string `json:"driveLetter"`
	Label         string `json:"label"`
	FileSystem    string `json:"fileSystem"`
	TotalBytes    uint64 `json:"totalBytes"`
	FreeBytes     uint64 `json:"freeBytes"`
	IsSystemDrive bool   `json:"isSystemDrive"`
}

type BackupItem struct {
	ID              string         `json:"id"`
	Name            string         `json:"name"`
	Category        ItemCategory   `json:"category"`
	SourcePath      string         `json:"sourcePath"`
	LogicalPath     string         `json:"logicalPath"`
	TotalBytes      int64          `json:"totalBytes"`
	CleanBytes      int64          `json:"cleanBytes"`
	CacheBytes      int64          `json:"cacheBytes"`
	FileCount       int            `json:"fileCount"`
	SizeApproximate bool           `json:"sizeApproximate"`
	LastModified    string         `json:"lastModified"`
	Recommend       RecommendLevel `json:"recommend"`
	Selected        bool           `json:"selected"`
	Encrypt         bool           `json:"encrypt"`
	SkipCaches      bool           `json:"skipCaches"`
	IsVirtual       bool           `json:"isVirtual"`
	IsDir           bool           `json:"isDir"`
	Description     string         `json:"description"`
	RiskNote        string         `json:"riskNote"`
	Tags            []string       `json:"tags"`
	AIRationale     string         `json:"aiRationale"`
}

type BrowserAccountStatus struct {
	BrowserID             string `json:"browserId"`
	BrowserName           string `json:"browserName"`
	ExePath               string `json:"exePath"`
	ProfileName           string `json:"profileName"`
	ProfilePath           string `json:"profilePath"`
	HasLoginData          bool   `json:"hasLoginData"`
	LoginDBBytes          int64  `json:"loginDbBytes"`
	EstimatedAccountCount int    `json:"estimatedAccountCount"`
	PasswordManagerURL    string `json:"passwordManagerUrl"`
	ImportedCSVPath       string `json:"importedCsvPath"`
}

type SystemAccountAsset struct {
	Kind           string `json:"kind"`
	Target         string `json:"target"`
	Username       string `json:"username"`
	Detail         string `json:"detail"`
	CanAutoRestore bool   `json:"canAutoRestore"`
	RestoreHint    string `json:"restoreHint"`
}

type EnvVarEntry struct {
	Scope             string `json:"scope"`
	Name              string `json:"name"`
	Value             string `json:"value"`
	Kind              string `json:"kind"`
	PointsToNonCDrive bool   `json:"pointsToNonCDrive"`
}

type InstalledAppEntry struct {
	Name            string `json:"name"`
	Version         string `json:"version"`
	Publisher       string `json:"publisher"`
	InstallLocation string `json:"installLocation"`
	OnCDrive        bool   `json:"onCDrive"`
}

type ScanReport struct {
	ScannedAt       string                 `json:"scannedAt"`
	CurrentUsername string                 `json:"currentUsername"`
	UserProfileDir  string                 `json:"userProfileDir"`
	AppDataDir      string                 `json:"appDataDir"`
	LocalAppDataDir string                 `json:"localAppDataDir"`
	Disks           []DiskVolume           `json:"disks"`
	Items           []BackupItem           `json:"items"`
	Browsers        []BrowserAccountStatus `json:"browsers"`
	SystemAccounts  []SystemAccountAsset   `json:"systemAccounts"`
	EnvVars         []EnvVarEntry          `json:"envVars"`
	InstalledApps   []InstalledAppEntry    `json:"installedApps"`
	HostsCustomized bool                   `json:"hostsCustomized"`
}

type AIConfig struct {
	BaseURL        string `json:"baseUrl"`
	APIKey         string `json:"apiKey"`
	Model          string `json:"model"`
	RememberAPIKey bool   `json:"rememberApiKey"`
	Scope          string `json:"scope"`
	Mode           string `json:"mode"`
}

type AIChatMessage struct {
	ID              string           `json:"id"`
	Role            string           `json:"role"`
	Content         string           `json:"content"`
	Timestamp       string           `json:"timestamp"`
	Recommendations []AIAnalysisItem `json:"recommendations,omitempty"`
}

type AIChatSession struct {
	ID                    string           `json:"id"`
	Title                 string           `json:"title"`
	CreatedAt             string           `json:"createdAt"`
	UpdatedAt             string           `json:"updatedAt"`
	Scope                 string           `json:"scope"`
	Mode                  string           `json:"mode"`
	ItemCount             int              `json:"itemCount"`
	Messages              []AIChatMessage  `json:"messages"`
	LatestRecommendations []AIAnalysisItem `json:"latestRecommendations,omitempty"`
	OfflinePrompt         string           `json:"offlinePrompt,omitempty"`
	OfflineReply          string           `json:"offlineReply,omitempty"`
}

type UserPreferences struct {
	Language        string   `json:"language"`
	Theme           string   `json:"theme"`
	AIConfig        AIConfig `json:"aiConfig"`
	ActiveSessionID string   `json:"activeSessionId"`
}

type AIChatRequest struct {
	Config      AIConfig        `json:"config"`
	Language    string          `json:"language"`
	Items       []BackupItem    `json:"items"`
	History     []AIChatMessage `json:"history"`
	UserMessage string          `json:"userMessage"`
	IsInitial   bool            `json:"isInitial"`
}

type AIChatResponse struct {
	Reply           string           `json:"reply"`
	Recommendations []AIAnalysisItem `json:"recommendations,omitempty"`
}

type AIAnalysisItem struct {
	ID               string         `json:"id"`
	SoftwareName     string         `json:"softwareName"`
	Recommend        RecommendLevel `json:"recommend"`
	EncryptSuggested bool           `json:"encryptSuggested"`
	Rationale        string         `json:"rationale"`
}

type BrowserCSVAttachment struct {
	BrowserID   string `json:"browserId"`
	BrowserName string `json:"browserName"`
	ProfileName string `json:"profileName"`
	CSVPath     string `json:"csvPath"`
}

type BackupRequest struct {
	DestDir         string                 `json:"destDir"`
	MasterPassword  string                 `json:"masterPassword"`
	Items           []BackupItem           `json:"items"`
	BrowserCSVs     []BrowserCSVAttachment `json:"browserCsvs"`
	ShredSourceCSVs bool                   `json:"shredSourceCsvs"`
	EnvVars         []EnvVarEntry          `json:"envVars"`
	SystemAccounts  []SystemAccountAsset   `json:"systemAccounts"`
	InstalledApps   []InstalledAppEntry    `json:"installedApps"`
	SourceUsername  string                 `json:"sourceUsername"`
	SourceProfile   string                 `json:"sourceProfile"`
	IncludeWinget   bool                   `json:"includeWinget"`
	IncludeHosts    bool                   `json:"includeHosts"`
	AllowSystemDisk bool                   `json:"allowSystemDisk"`
}

type ManifestItem struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Category    ItemCategory `json:"category"`
	LogicalPath string       `json:"logicalPath"`
	IsDir       bool         `json:"isDir"`
	IsVirtual   bool         `json:"isVirtual"`
	Encrypted   bool         `json:"encrypted"`
	SkipCaches  bool         `json:"skipCaches"`
	SizeBytes   int64        `json:"sizeBytes"`
	FileCount   int          `json:"fileCount"`
	StorageRel  string       `json:"storageRel"`
	Description string       `json:"description"`
	RiskNote    string       `json:"riskNote"`
}

type ManifestBrowserCSV struct {
	ID                 string `json:"id"`
	BrowserID          string `json:"browserId"`
	BrowserName        string `json:"browserName"`
	ProfileName        string `json:"profileName"`
	FileName           string `json:"fileName"`
	TarPath            string `json:"tarPath"`
	PasswordManagerURL string `json:"passwordManagerUrl"`
}

type VaultManifest struct {
	Version           string               `json:"version"`
	CreatedAt         string               `json:"createdAt"`
	SourceUsername    string               `json:"sourceUsername"`
	SourceProfile     string               `json:"sourceProfile"`
	HasEncryptedVault bool                 `json:"hasEncryptedVault"`
	EncryptedSHA256   string               `json:"encryptedSha256"`
	EncryptedBytes    int64                `json:"encryptedBytes"`
	PlainBytes        int64                `json:"plainBytes"`
	Items             []ManifestItem       `json:"items"`
	BrowserCSVs       []ManifestBrowserCSV `json:"browserCsvs"`
	HasEnvSnapshot    bool                 `json:"hasEnvSnapshot"`
	HasHostsBackup    bool                 `json:"hasHostsBackup"`
	HasSystemAccounts bool                 `json:"hasSystemAccounts"`
	HasInstalledApps  bool                 `json:"hasInstalledApps"`
	HasWingetExport   bool                 `json:"hasWingetExport"`
}

type RestoreItemPreview struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Category    ItemCategory `json:"category"`
	LogicalPath string       `json:"logicalPath"`
	TargetPath  string       `json:"targetPath"`
	Encrypted   bool         `json:"encrypted"`
	IsVirtual   bool         `json:"isVirtual"`
	SizeBytes   int64        `json:"sizeBytes"`
	FileCount   int          `json:"fileCount"`
	HasConflict bool         `json:"hasConflict"`
	Selected    bool         `json:"selected"`
	Description string       `json:"description"`
}

type RestorePreview struct {
	VaultDir          string               `json:"vaultDir"`
	Manifest          VaultManifest        `json:"manifest"`
	TargetUsername    string               `json:"targetUsername"`
	TargetUserProfile string               `json:"targetUserProfile"`
	Items             []RestoreItemPreview `json:"items"`
	EnvVars           []EnvVarEntry        `json:"envVars"`
	SystemAccounts    []SystemAccountAsset `json:"systemAccounts"`
	InstalledApps     []InstalledAppEntry  `json:"installedApps"`
	BrowserCSVs       []ManifestBrowserCSV `json:"browserCsvs"`
}

type ConflictPolicy string

const (
	ConflictBackupExisting ConflictPolicy = "backup_existing"
	ConflictSkip           ConflictPolicy = "skip"
	ConflictOverwrite      ConflictPolicy = "overwrite"
)

type RestoreRequest struct {
	VaultDir              string         `json:"vaultDir"`
	MasterPassword        string         `json:"masterPassword"`
	TargetUserProfile     string         `json:"targetUserProfile"`
	SelectedItemIDs       []string       `json:"selectedItemIds"`
	SelectedBrowserCSVs   []string       `json:"selectedBrowserCsvs"`
	RestoreEnvVars        []EnvVarEntry  `json:"restoreEnvVars"`
	ConflictPolicy        ConflictPolicy `json:"conflictPolicy"`
	RestoreWiFi           bool           `json:"restoreWifi"`
	SkipWiFiImportCommand bool           `json:"skipWifiImportCommand"`
}

type ProgressEvent struct {
	Phase       string `json:"phase"`
	CurrentItem string `json:"currentItem"`
	Current     int    `json:"current"`
	Total       int    `json:"total"`
	Percent     int    `json:"percent"`
	Message     string `json:"message"`
}

type OperationResult struct {
	Success         bool     `json:"success"`
	VaultDir        string   `json:"vaultDir"`
	ItemsProcessed  int      `json:"itemsProcessed"`
	FilesProcessed  int      `json:"filesProcessed"`
	BytesProcessed  int64    `json:"bytesProcessed"`
	EncryptedBytes  int64    `json:"encryptedBytes"`
	ExtractedCSVs   []string `json:"extractedCsvs"`
	Warnings        []string `json:"warnings"`
	Summary         string   `json:"summary"`
	DurationSeconds float64  `json:"durationSeconds"`
}
