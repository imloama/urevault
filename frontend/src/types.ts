export type Language = 'zh' | 'en';
export type ThemeMode = 'black' | 'white';

export type ItemCategory =
  | 'browser'
  | 'system_account'
  | 'dev_config'
  | 'user_data'
  | 'appdata'
  | 'c_root_custom'
  | 'env_program';

export type RecommendLevel = 'must' | 'recommended' | 'optional' | 'cache_skip';

export interface DiskVolume {
  driveLetter: string;
  label: string;
  fileSystem: string;
  totalBytes: number;
  freeBytes: number;
  isSystemDrive: boolean;
}

export interface BackupItem {
  id: string;
  name: string;
  category: ItemCategory;
  sourcePath: string;
  logicalPath: string;
  totalBytes: number;
  cleanBytes: number;
  cacheBytes: number;
  fileCount: number;
  sizeApproximate: boolean;
  lastModified: string;
  recommend: RecommendLevel;
  selected: boolean;
  encrypt: boolean;
  skipCaches: boolean;
  isVirtual: boolean;
  isDir: boolean;
  description: string;
  riskNote: string;
  tags: string[];
  aiRationale: string;
}

export interface BrowserAccountStatus {
  browserId: string;
  browserName: string;
  exePath: string;
  profileName: string;
  profilePath: string;
  hasLoginData: boolean;
  loginDbBytes: number;
  estimatedAccountCount: number;
  passwordManagerUrl: string;
  importedCsvPath: string;
}

export interface SystemAccountAsset {
  kind: string;
  target: string;
  username: string;
  detail: string;
  canAutoRestore: boolean;
  restoreHint: string;
}

export interface EnvVarEntry {
  scope: string;
  name: string;
  value: string;
  kind: string;
  pointsToNonCDrive: boolean;
}

export interface InstalledAppEntry {
  name: string;
  version: string;
  publisher: string;
  installLocation: string;
  onCDrive: boolean;
}

export interface ScanReport {
  scannedAt: string;
  currentUsername: string;
  userProfileDir: string;
  appDataDir: string;
  localAppDataDir: string;
  disks: DiskVolume[];
  items: BackupItem[];
  browsers: BrowserAccountStatus[];
  systemAccounts: SystemAccountAsset[];
  envVars: EnvVarEntry[];
  installedApps: InstalledAppEntry[];
  hostsCustomized: boolean;
}

export interface AIConfig {
  baseUrl: string;
  apiKey: string;
  model: string;
  rememberApiKey: boolean;
  scope: 'uncertain' | 'all';
  mode: 'online' | 'offline';
}

export interface AIAnalysisItem {
  id: string;
  softwareName: string;
  recommend: RecommendLevel;
  encryptSuggested: boolean;
  rationale: string;
}

export interface AIChatMessage {
  id: string;
  role: 'user' | 'assistant';
  content: string;
  timestamp: string;
  recommendations?: AIAnalysisItem[];
}

export interface AIChatSession {
  id: string;
  title: string;
  createdAt: string;
  updatedAt: string;
  scope: string;
  mode: string;
  itemCount: number;
  messages: AIChatMessage[];
  latestRecommendations?: AIAnalysisItem[];
  offlinePrompt?: string;
  offlineReply?: string;
}

export interface UserPreferences {
  language: Language;
  theme: ThemeMode;
  aiConfig: AIConfig;
  activeSessionId: string;
}

export interface AIChatRequest {
  config: AIConfig;
  language: Language;
  items: BackupItem[];
  history: AIChatMessage[];
  userMessage: string;
  isInitial: boolean;
}

export interface AIChatResponse {
  reply: string;
  recommendations?: AIAnalysisItem[];
}

export interface BrowserCSVAttachment {
  browserId: string;
  browserName: string;
  profileName: string;
  csvPath: string;
}

export interface BackupRequest {
  destDir: string;
  masterPassword: string;
  items: BackupItem[];
  browserCsvs: BrowserCSVAttachment[];
  shredSourceCsvs: boolean;
  envVars: EnvVarEntry[];
  systemAccounts: SystemAccountAsset[];
  installedApps: InstalledAppEntry[];
  sourceUsername: string;
  sourceProfile: string;
  includeWinget: boolean;
  includeHosts: boolean;
  allowSystemDisk: boolean;
}

export interface ManifestItem {
  id: string;
  name: string;
  category: ItemCategory;
  logicalPath: string;
  isDir: boolean;
  isVirtual: boolean;
  encrypted: boolean;
  skipCaches: boolean;
  sizeBytes: number;
  fileCount: number;
  storageRel: string;
  description: string;
  riskNote: string;
}

export interface ManifestBrowserCSV {
  id: string;
  browserId: string;
  browserName: string;
  profileName: string;
  fileName: string;
  tarPath: string;
  passwordManagerUrl: string;
}

export interface VaultManifest {
  version: string;
  createdAt: string;
  sourceUsername: string;
  sourceProfile: string;
  hasEncryptedVault: boolean;
  encryptedSha256: string;
  encryptedBytes: number;
  plainBytes: number;
  items: ManifestItem[];
  browserCsvs: ManifestBrowserCSV[];
  hasEnvSnapshot: boolean;
  hasHostsBackup: boolean;
  hasSystemAccounts: boolean;
  hasInstalledApps: boolean;
  hasWingetExport: boolean;
}

export interface RestoreItemPreview {
  id: string;
  name: string;
  category: ItemCategory;
  logicalPath: string;
  targetPath: string;
  encrypted: boolean;
  isVirtual: boolean;
  sizeBytes: number;
  fileCount: number;
  hasConflict: boolean;
  selected: boolean;
  description: string;
}

export interface RestorePreview {
  vaultDir: string;
  manifest: VaultManifest;
  targetUsername: string;
  targetUserProfile: string;
  items: RestoreItemPreview[];
  envVars: EnvVarEntry[];
  systemAccounts: SystemAccountAsset[];
  installedApps: InstalledAppEntry[];
  browserCsvs: ManifestBrowserCSV[];
}

export type ConflictPolicy = 'backup_existing' | 'skip' | 'overwrite';

export interface RestoreRequest {
  vaultDir: string;
  masterPassword: string;
  targetUserProfile: string;
  selectedItemIds: string[];
  selectedBrowserCsvs: string[];
  restoreEnvVars: EnvVarEntry[];
  conflictPolicy: ConflictPolicy;
  restoreWifi: boolean;
  skipWifiImportCommand: boolean;
}

export interface ProgressEvent {
  phase: string;
  currentItem: string;
  current: number;
  total: number;
  percent: number;
  message: string;
}

export interface OperationResult {
  success: boolean;
  vaultDir: string;
  itemsProcessed: number;
  filesProcessed: number;
  bytesProcessed: number;
  encryptedBytes: number;
  extractedCsvs: string[];
  warnings: string[];
  summary: string;
  durationSeconds: number;
}
