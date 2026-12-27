import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  AlertTriangle,
  Archive,
  KeyRound,
  Languages,
  Layers,
  Loader2,
  Moon,
  RefreshCw,
  RotateCcw,
  Shield,
  Sparkles,
  Sun,
} from 'lucide-react';
import { api } from './api';
import { formatBytes } from './format';
import { I18nProvider } from './i18n';
import { AccountsTab } from './components/AccountsTab';
import { AITab } from './components/AITab';
import { BackupTab } from './components/BackupTab';
import { RestoreTab } from './components/RestoreTab';
import { ScanTab } from './components/ScanTab';
import type {
  AIAnalysisItem,
  AIChatSession,
  AIConfig,
  BrowserAccountStatus,
  Language,
  ProgressEvent,
  ScanReport,
  ThemeMode,
  UserPreferences,
} from './types';

type TabKey = 'scan' | 'accounts' | 'ai' | 'backup' | 'restore';

const DEFAULT_AI_CONFIG: AIConfig = {
  baseUrl: 'https://api.openai.com/v1',
  apiKey: '',
  model: 'gpt-4o-mini',
  rememberApiKey: false,
  scope: 'uncertain',
  mode: 'online',
};

export default function App() {
  const [tab, setTab] = useState<TabKey>('scan');
  const [lang, setLang] = useState<Language>('zh');
  const [theme, setTheme] = useState<ThemeMode>('black');
  const [aiConfig, setAIConfig] = useState<AIConfig>(DEFAULT_AI_CONFIG);
  const [aiSessions, setAISessions] = useState<AIChatSession[]>([]);
  const [activeSessionId, setActiveSessionId] = useState('');
  const [prefsLoaded, setPrefsLoaded] = useState(false);

  const [report, setReport] = useState<ScanReport | null>(null);
  const [scanning, setScanning] = useState(false);
  const [scanError, setScanError] = useState('');
  const [destDir, setDestDir] = useState('');
  const [shredSourceCSVs, setShredSourceCSVs] = useState(true);
  const [startupVaultDir, setStartupVaultDir] = useState('');
  const [backupProgress, setBackupProgress] = useState<ProgressEvent | null>(null);
  const [restoreProgress, setRestoreProgress] = useState<ProgressEvent | null>(null);

  const t = (zh: string, en: string) => (lang === 'en' ? en : zh);
  const saveTimerRef = useRef<number | null>(null);

  const persistPrefs = useCallback(
    (next: UserPreferences, immediate = false) => {
      if (!prefsLoaded) return;
      if (saveTimerRef.current) {
        window.clearTimeout(saveTimerRef.current);
        saveTimerRef.current = null;
      }
      const doSave = () => {
        void api.savePreferences(next).catch(() => {});
      };
      if (immediate) {
        doSave();
      } else {
        saveTimerRef.current = window.setTimeout(doSave, 250);
      }
    },
    [prefsLoaded],
  );

  // Sync theme & lang to DOM and native window frame
  useEffect(() => {
    document.documentElement.dataset.theme = theme;
    document.documentElement.lang = lang === 'en' ? 'en' : 'zh-CN';
    document.title = lang === 'en' ? 'ReVault' : 'ReVault · 重装保险箱';
    if (prefsLoaded) {
      void api.applyWindowAppearance(theme, lang).catch(() => {});
    }
  }, [theme, lang, prefsLoaded]);

  const runScan = async () => {
    setScanning(true);
    setScanError('');
    try {
      const r = await api.runFullScan();
      setReport(r);
      if (!destDir) {
        const nonC = r.disks
          .filter((d) => !d.isSystemDrive)
          .sort((a, b) => b.freeBytes - a.freeBytes);
        if (nonC.length > 0) {
          setDestDir(`${nonC[0].driveLetter}\\ReVault-Backup`);
        }
      }
    } catch (e: any) {
      setScanError(e?.message || String(e));
    } finally {
      setScanning(false);
    }
  };

  useEffect(() => {
    const offBackup = api.onProgress('backup:progress', (evt) => setBackupProgress(evt));
    const offRestore = api.onProgress('restore:progress', (evt) => setRestoreProgress(evt));

    (async () => {
      try {
        const [prefs, sessions, vDir] = await Promise.all([
          api.loadPreferences().catch(() => null),
          api.loadAISessions().catch(() => [] as AIChatSession[]),
          api.checkStartupVault().catch(() => ''),
        ]);
        if (prefs) {
          const loadedLang: Language = prefs.language === 'en' ? 'en' : 'zh';
          const loadedTheme: ThemeMode = prefs.theme === 'white' ? 'white' : 'black';
          setLang(loadedLang);
          setTheme(loadedTheme);
          setAIConfig({
            ...DEFAULT_AI_CONFIG,
            ...prefs.aiConfig,
          });
          setActiveSessionId(prefs.activeSessionId || (sessions[0]?.id ?? ''));
          document.documentElement.dataset.theme = loadedTheme;
          void api.applyWindowAppearance(loadedTheme, loadedLang).catch(() => {});
        } else if (sessions.length > 0) {
          setActiveSessionId(sessions[0].id);
        }
        setAISessions(sessions || []);
        setPrefsLoaded(true);

        if (vDir) {
          setStartupVaultDir(vDir);
          setTab('restore');
        }
      } catch {
        setPrefsLoaded(true);
      }
      await runScan();
    })();

    return () => {
      offBackup();
      offRestore();
      if (saveTimerRef.current) {
        window.clearTimeout(saveTimerRef.current);
      }
    };
  }, []);

  const handleToggleTheme = () => {
    const next: ThemeMode = theme === 'black' ? 'white' : 'black';
    setTheme(next);
    persistPrefs(
      { language: lang, theme: next, aiConfig, activeSessionId },
      true,
    );
  };

  const handleToggleLanguage = () => {
    const next: Language = lang === 'zh' ? 'en' : 'zh';
    setLang(next);
    persistPrefs(
      { language: next, theme, aiConfig, activeSessionId },
      true,
    );
  };

  const handleChangeAIConfig = (nextCfg: AIConfig) => {
    setAIConfig(nextCfg);
    persistPrefs({ language: lang, theme, aiConfig: nextCfg, activeSessionId });
  };

  const handleChangeSessions = (nextSessions: AIChatSession[], nextActiveId?: string) => {
    setAISessions(nextSessions);
    const activeId = nextActiveId !== undefined ? nextActiveId : activeSessionId;
    if (nextActiveId !== undefined) {
      setActiveSessionId(nextActiveId);
    }
    void api.saveAISessions(nextSessions).catch(() => {});
    if (nextActiveId !== undefined) {
      persistPrefs({ language: lang, theme, aiConfig, activeSessionId: activeId }, true);
    }
  };

  const sysDisk = useMemo(() => report?.disks.find((d) => d.isSystemDrive) || null, [report]);
  const selectedStats = useMemo(() => {
    const items = report?.items || [];
    let count = 0;
    let cleanSum = 0;
    let cacheSaved = 0;
    let encCount = 0;
    for (const it of items) {
      if (!it.selected) continue;
      count++;
      cleanSum += it.skipCaches ? it.cleanBytes : it.totalBytes;
      if (it.skipCaches) cacheSaved += it.cacheBytes;
      if (it.encrypt) encCount++;
    }
    return { count, cleanSum, cacheSaved, encCount };
  }, [report]);

  const handleToggleSelect = (id: string) => {
    setReport((prev) =>
      prev
        ? {
            ...prev,
            items: prev.items.map((it) => (it.id === id ? { ...it, selected: !it.selected } : it)),
          }
        : prev,
    );
  };

  const handleToggleEncrypt = (id: string) => {
    setReport((prev) =>
      prev
        ? {
            ...prev,
            items: prev.items.map((it) => (it.id === id ? { ...it, encrypt: !it.encrypt } : it)),
          }
        : prev,
    );
  };

  const handleToggleSkipCaches = (id: string) => {
    setReport((prev) =>
      prev
        ? {
            ...prev,
            items: prev.items.map((it) =>
              it.id === id ? { ...it, skipCaches: !it.skipCaches } : it,
            ),
          }
        : prev,
    );
  };

  const handleBatchAction = (
    action: 'skip_all_caches' | 'encrypt_sensitive' | 'select_recommended' | 'clear_all',
  ) => {
    setReport((prev) => {
      if (!prev) return prev;
      return {
        ...prev,
        items: prev.items.map((it) => {
          switch (action) {
            case 'skip_all_caches':
              return { ...it, skipCaches: true };
            case 'encrypt_sensitive':
              if (
                it.category === 'system_account' ||
                it.tags.includes('AI/开发配置') ||
                it.tags.includes('数据库') ||
                it.name.toLowerCase().includes('firefox')
              ) {
                return { ...it, encrypt: true };
              }
              return it;
            case 'select_recommended':
              return {
                ...it,
                selected: it.recommend === 'must' || it.recommend === 'recommended',
              };
            case 'clear_all':
              return { ...it, selected: false };
          }
        }),
      };
    });
  };

  const handleAttachBrowserCSV = async (idx: number) => {
    const csvPath = await api.selectCSVFile(
      t('选择浏览器导出的密码 CSV 文件', 'Select Exported Browser Password CSV'),
    );
    if (!csvPath) return;
    setReport((prev) => {
      if (!prev) return prev;
      const next = [...prev.browsers];
      next[idx] = { ...next[idx], importedCsvPath: csvPath };
      return { ...prev, browsers: next };
    });
  };

  const handleRemoveBrowserCSV = (idx: number) => {
    setReport((prev) => {
      if (!prev) return prev;
      const next = [...prev.browsers];
      next[idx] = { ...next[idx], importedCsvPath: '' };
      return { ...prev, browsers: next };
    });
  };

  const handleOpenBrowserPasswords = (b: BrowserAccountStatus): Promise<void> => {
    return api.openBrowserPasswordManager(b.browserId, b.exePath, b.profileName, b.passwordManagerUrl);
  };

  const handleApplyAI = (results: AIAnalysisItem[]) => {
    const map = new Map(results.map((r) => [r.id, r]));
    setReport((prev) => {
      if (!prev) return prev;
      return {
        ...prev,
        items: prev.items.map((it) => {
          const r = map.get(it.id);
          if (!r) return it;
          return {
            ...it,
            recommend: r.recommend,
            selected: r.recommend === 'must' || r.recommend === 'recommended',
            encrypt: r.encryptSuggested ? true : it.encrypt,
            aiRationale: r.rationale,
          };
        }),
      };
    });
    setTab('scan');
  };

  const navItems: { key: TabKey; label: string; icon: React.ReactNode; badge?: string }[] = [
    {
      key: 'scan',
      label: t('智能盘点', 'Smart Scan'),
      icon: <Layers className="w-4 h-4" />,
      badge: report ? `${selectedStats.count}` : undefined,
    },
    {
      key: 'accounts',
      label: t('账号与凭据', 'Accounts & Keys'),
      icon: <KeyRound className="w-4 h-4" />,
      badge: report ? `${report.browsers.length + report.systemAccounts.length}` : undefined,
    },
    {
      key: 'ai',
      label: t('AI 智能顾问', 'AI Advisor'),
      icon: <Sparkles className="w-4 h-4" />,
      badge: aiSessions.length > 0 ? `${aiSessions.length}` : undefined,
    },
    { key: 'backup', label: t('加密备份', 'Export Vault'), icon: <Archive className="w-4 h-4" /> },
    { key: 'restore', label: t('恢复中心', 'Restore'), icon: <RotateCcw className="w-4 h-4" /> },
  ];

  const sysLow = Boolean(sysDisk && sysDisk.freeBytes < 10 * 1024 * 1024 * 1024);

  return (
    <I18nProvider lang={lang}>
      <div className="h-screen flex flex-col bg-app text-ink overflow-hidden">
        {/* Top Header */}
        <header className="shrink-0 bg-header border-b border-line px-5 py-3 flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-3">
            <div className="w-9 h-9 rounded-xl btn-primary flex items-center justify-center shrink-0">
              <Shield className="w-5 h-5" />
            </div>
            <div>
              <div className="flex items-center gap-2">
                <h1 className="text-base font-bold tracking-tight text-ink">ReVault</h1>
                {lang === 'zh' && (
                  <span className="text-xs text-muted font-medium">重装保险箱</span>
                )}
                {startupVaultDir && (
                  <span className="text-[10px] px-2 py-0.5 rounded-full badge-enc">
                    {t('已检测到同目录备份仓', 'Vault detected in app folder')}
                  </span>
                )}
              </div>
              <p className="text-[11px] text-muted">
                {t(
                  '系统重装资产盘点 · 加密迁移 · 跨用户名恢复',
                  'Windows reinstall audit · Encrypted migration · Cross-user restore',
                )}
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2 text-xs">
            {sysDisk && (
              <div
                className={`px-2.5 py-1.5 rounded-lg flex items-center gap-1.5 tabular-nums ${
                  sysLow ? 'alert-err' : 'bg-panel border border-line text-sub'
                }`}
              >
                {sysLow && <AlertTriangle className="w-3.5 h-3.5" />}
                <span>
                  {sysDisk.driveLetter} {t('剩余', 'Free')}{' '}
                  <strong>{formatBytes(sysDisk.freeBytes)}</strong> / {formatBytes(sysDisk.totalBytes)}
                </span>
              </div>
            )}

            {report && (
              <div className="px-3 py-1.5 rounded-lg bg-panel border border-line flex items-center gap-3 tabular-nums">
                <span className="text-sub">
                  {t('已选', 'Selected')} <strong className="text-ink">{selectedStats.count}</strong>
                </span>
                <span className="text-sub">
                  {t('预计', 'Size')} <strong className="text-ink">{formatBytes(selectedStats.cleanSum)}</strong>
                </span>
                {selectedStats.cacheSaved > 0 && (
                  <span className="text-ok">
                    {t('省缓存', 'Saved')} {formatBytes(selectedStats.cacheSaved)}
                  </span>
                )}
                <span className="text-ok">
                  {t('加密', 'Enc')} {selectedStats.encCount}
                </span>
              </div>
            )}

            {/* Theme switcher: Pure Black / Pure White */}
            <button
              onClick={handleToggleTheme}
              className="px-2.5 py-1.5 rounded-lg btn-secondary flex items-center gap-1.5 transition"
              title={t('切换纯黑 / 纯白主题', 'Toggle Pure Black / Pure White theme')}
            >
              {theme === 'black' ? (
                <>
                  <Sun className="w-3.5 h-3.5" />
                  <span>{t('纯白', 'White')}</span>
                </>
              ) : (
                <>
                  <Moon className="w-3.5 h-3.5" />
                  <span>{t('纯黑', 'Black')}</span>
                </>
              )}
            </button>

            {/* Language switcher: ZH / EN */}
            <button
              onClick={handleToggleLanguage}
              className="px-2.5 py-1.5 rounded-lg btn-secondary flex items-center gap-1.5 transition font-medium"
              title={t('切换语言 / Switch language', 'Switch language / 切换语言')}
            >
              <Languages className="w-3.5 h-3.5" />
              <span>{lang === 'zh' ? 'EN' : '中文'}</span>
            </button>

            <button
              onClick={runScan}
              disabled={scanning}
              className="px-3 py-1.5 rounded-lg btn-secondary disabled:opacity-50 flex items-center gap-1.5 transition"
            >
              {scanning ? (
                <Loader2 className="w-3.5 h-3.5 animate-spin" />
              ) : (
                <RefreshCw className="w-3.5 h-3.5" />
              )}
              {t('重新扫描', 'Rescan')}
            </button>
          </div>
        </header>

        {/* Main Body */}
        <div className="flex-1 flex min-h-0">
          {/* Sidebar */}
          <aside className="w-52 shrink-0 bg-panel border-r border-line p-3 flex flex-col gap-1.5">
            {navItems.map((n) => {
              const active = tab === n.key;
              return (
                <button
                  key={n.key}
                  onClick={() => setTab(n.key)}
                  className={`w-full px-3 py-2.5 rounded-xl text-xs font-medium flex items-center justify-between transition ${
                    active
                      ? 'btn-nav-active'
                      : 'text-sub hover:bg-chip hover:text-ink border border-transparent'
                  }`}
                >
                  <span className="flex items-center gap-2.5">
                    {n.icon}
                    {n.label}
                  </span>
                  {n.badge !== undefined && (
                    <span
                      className={`text-[10px] px-1.5 py-0.5 rounded-full tabular-nums ${
                        active ? 'opacity-80 border border-current' : 'bg-chip text-muted'
                      }`}
                    >
                      {n.badge}
                    </span>
                  )}
                </button>
              );
            })}

            {report && (
              <div className="mt-auto pt-3 border-t border-line text-[11px] text-muted space-y-1 px-1">
                <div>
                  {t('当前用户：', 'User: ')}
                  <span className="text-sub">{report.currentUsername}</span>
                </div>
                <div className="truncate font-mono" title={report.userProfileDir}>
                  {report.userProfileDir}
                </div>
                <div>
                  {t('磁盘分区：', 'Disks: ')}
                  {report.disks.length}
                </div>
              </div>
            )}
          </aside>

          {/* Keep all tabs mounted so switching views never loses state or AI history */}
          <main className="flex-1 min-w-0 p-4 overflow-hidden bg-app">
            {scanError && (
              <div className="mb-3 text-xs alert-err rounded-lg px-3 py-2">
                {t('扫描失败：', 'Scan failed: ')}
                {scanError}
              </div>
            )}

            {scanning && !report ? (
              <div className="h-full flex flex-col items-center justify-center gap-3 text-sub">
                <Loader2 className="w-8 h-8 animate-spin text-ink" />
                <div className="text-sm">
                  {t(
                    '正在盘点磁盘、浏览器、系统凭据、隐藏工具目录与 C 盘根目录...',
                    'Scanning disks, browsers, credentials, dev configs, and C:\\ root...',
                  )}
                </div>
              </div>
            ) : (
              <>
                <div className={tab === 'scan' ? 'h-full' : 'hidden'}>
                  {report ? (
                    <ScanTab
                      items={report.items}
                      onToggleSelect={handleToggleSelect}
                      onToggleEncrypt={handleToggleEncrypt}
                      onToggleSkipCaches={handleToggleSkipCaches}
                      onBatchAction={handleBatchAction}
                      onOpenPath={(p) => void api.openPathInExplorer(p)}
                    />
                  ) : (
                    <div className="h-full flex items-center justify-center text-muted text-sm">
                      {t('点击右上角「重新扫描」开始盘点', 'Click "Rescan" to start')}
                    </div>
                  )}
                </div>

                <div className={tab === 'accounts' ? 'h-full' : 'hidden'}>
                  {report && (
                    <AccountsTab
                      browsers={report.browsers}
                      systemAccounts={report.systemAccounts}
                      envVars={report.envVars}
                      installedApps={report.installedApps}
                      shredSourceCSVs={shredSourceCSVs}
                      onToggleShredCSVs={() => setShredSourceCSVs((v) => !v)}
                      onAttachBrowserCSV={(i) => void handleAttachBrowserCSV(i)}
                      onRemoveBrowserCSV={handleRemoveBrowserCSV}
                      onOpenBrowserPasswords={handleOpenBrowserPasswords}
                      onOpenCredWiz={() => void api.openWindowsCredWiz()}
                    />
                  )}
                </div>

                <div className={tab === 'ai' ? 'h-full' : 'hidden'}>
                  <AITab
                    items={report?.items || []}
                    config={aiConfig}
                    sessions={aiSessions}
                    activeSessionId={activeSessionId}
                    onChangeConfig={handleChangeAIConfig}
                    onChangeSessions={handleChangeSessions}
                    onApplyAIResults={handleApplyAI}
                  />
                </div>

                <div className={tab === 'backup' ? 'h-full' : 'hidden'}>
                  {report && (
                    <BackupTab
                      items={report.items}
                      browsers={report.browsers}
                      disks={report.disks}
                      envVars={report.envVars}
                      systemAccounts={report.systemAccounts}
                      installedApps={report.installedApps}
                      sourceUsername={report.currentUsername}
                      sourceProfile={report.userProfileDir}
                      shredSourceCSVs={shredSourceCSVs}
                      destDir={destDir}
                      onChangeDestDir={setDestDir}
                      progress={backupProgress}
                      onOpenPath={(p) => void api.openPathInExplorer(p)}
                    />
                  )}
                </div>

                <div className={tab === 'restore' ? 'h-full' : 'hidden'}>
                  <RestoreTab
                    initialVaultDir={startupVaultDir}
                    progress={restoreProgress}
                    onOpenPath={(p) => void api.openPathInExplorer(p)}
                  />
                </div>
              </>
            )}
          </main>
        </div>
      </div>
    </I18nProvider>
  );
}
