import type {
  AIAnalysisItem,
  AIChatRequest,
  AIChatResponse,
  AIChatSession,
  AIConfig,
  BackupItem,
  BackupRequest,
  Language,
  OperationResult,
  ProgressEvent,
  RestorePreview,
  RestoreRequest,
  ScanReport,
  ThemeMode,
  UserPreferences,
} from './types';

interface WailsAppAPI {
  LoadPreferences(): Promise<UserPreferences>;
  SavePreferences(prefs: UserPreferences): Promise<void>;
  LoadAISessions(): Promise<AIChatSession[]>;
  SaveAISessions(sessions: AIChatSession[]): Promise<void>;
  ApplyWindowAppearance(theme: ThemeMode, lang: Language): Promise<void>;
  CheckStartupVault(): Promise<string>;
  RunFullScan(): Promise<ScanReport>;
  SelectDirectory(title: string): Promise<string>;
  SelectCSVFile(title: string): Promise<string>;
  OpenBrowserPasswordManager(browserID: string, exePath: string, profileName: string, managerURL: string): Promise<void>;
  OpenWindowsCredWiz(): Promise<void>;
  OpenPathInExplorer(path: string): Promise<void>;
  AnalyzeItemsWithAI(cfg: AIConfig, items: BackupItem[]): Promise<AIAnalysisItem[]>;
  ChatWithAI(req: AIChatRequest): Promise<AIChatResponse>;
  GenerateOfflineAIPrompt(items: BackupItem[]): Promise<string>;
  GenerateOfflineAIPromptLang(items: BackupItem[], lang: Language): Promise<string>;
  ParseOfflineAIResponse(raw: string): Promise<AIAnalysisItem[]>;
  StartBackup(req: BackupRequest): Promise<OperationResult>;
  LoadVault(vaultDir: string): Promise<RestorePreview>;
  VerifyMasterPassword(vaultDir: string, password: string): Promise<boolean>;
  StartRestore(req: RestoreRequest): Promise<OperationResult>;
  ShredFiles(paths: string[]): Promise<void>;
}

declare global {
  interface Window {
    go?: {
      main?: {
        App?: WailsAppAPI;
      };
    };
    runtime?: {
      EventsOn(eventName: string, callback: (...data: any[]) => void): () => void;
    };
  }
}

function getApp(): WailsAppAPI {
  const api = window.go?.main?.App;
  if (!api) {
    throw new Error('Desktop host is not ready. Please launch via ReVault.exe.');
  }
  return api;
}

export const api = {
  loadPreferences: () => getApp().LoadPreferences(),
  savePreferences: (prefs: UserPreferences) => getApp().SavePreferences(prefs),
  loadAISessions: () => getApp().LoadAISessions(),
  saveAISessions: (sessions: AIChatSession[]) => getApp().SaveAISessions(sessions),
  applyWindowAppearance: (theme: ThemeMode, lang: Language) =>
    getApp().ApplyWindowAppearance(theme, lang),
  checkStartupVault: () => getApp().CheckStartupVault(),
  runFullScan: () => getApp().RunFullScan(),
  selectDirectory: (title: string) => getApp().SelectDirectory(title),
  selectCSVFile: (title: string) => getApp().SelectCSVFile(title),
  openBrowserPasswordManager: (browserID: string, exePath: string, profileName: string, managerURL: string) =>
    getApp().OpenBrowserPasswordManager(browserID, exePath, profileName, managerURL),
  openWindowsCredWiz: () => getApp().OpenWindowsCredWiz(),
  openPathInExplorer: (path: string) => getApp().OpenPathInExplorer(path),
  analyzeItemsWithAI: (cfg: AIConfig, items: BackupItem[]) => getApp().AnalyzeItemsWithAI(cfg, items),
  chatWithAI: (req: AIChatRequest) => getApp().ChatWithAI(req),
  generateOfflineAIPrompt: (items: BackupItem[], lang: Language) =>
    getApp().GenerateOfflineAIPromptLang(items, lang),
  parseOfflineAIResponse: (raw: string) => getApp().ParseOfflineAIResponse(raw),
  startBackup: (req: BackupRequest) => getApp().StartBackup(req),
  loadVault: (vaultDir: string) => getApp().LoadVault(vaultDir),
  verifyMasterPassword: (vaultDir: string, password: string) =>
    getApp().VerifyMasterPassword(vaultDir, password),
  startRestore: (req: RestoreRequest) => getApp().StartRestore(req),
  shredFiles: (paths: string[]) => getApp().ShredFiles(paths),
  onProgress: (eventName: 'backup:progress' | 'restore:progress', cb: (evt: ProgressEvent) => void) => {
    if (!window.runtime?.EventsOn) {
      return () => {};
    }
    return window.runtime.EventsOn(eventName, (evt: ProgressEvent) => cb(evt));
  },
};
