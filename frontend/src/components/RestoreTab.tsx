import React, { useEffect, useState } from 'react';
import {
  CheckCircle2,
  CheckSquare,
  ExternalLink,
  FolderOpen,
  KeyRound,
  Loader2,
  Lock,
  RotateCcw,
  Square,
  Trash2,
  Unlock,
} from 'lucide-react';
import { api } from '../api';
import { categoryLabel, formatBytes } from '../format';
import { useI18n } from '../i18n';
import type {
  ConflictPolicy,
  OperationResult,
  ProgressEvent,
  RestorePreview,
} from '../types';

interface RestoreTabProps {
  initialVaultDir: string;
  progress: ProgressEvent | null;
  onOpenPath: (path: string) => void;
}

export const RestoreTab: React.FC<RestoreTabProps> = ({
  initialVaultDir,
  progress,
  onOpenPath,
}) => {
  const { lang, t } = useI18n();
  const [vaultDir, setVaultDir] = useState(initialVaultDir);
  const [preview, setPreview] = useState<RestorePreview | null>(null);
  const [password, setPassword] = useState('');
  const [unlocked, setUnlocked] = useState(false);
  const [selectedIDs, setSelectedIDs] = useState<Set<string>>(new Set());
  const [selectedCSVs, setSelectedCSVs] = useState<Set<string>>(new Set());
  const [restoreUserEnv, setRestoreUserEnv] = useState(false);
  const [restoreWiFi, setRestoreWiFi] = useState(true);
  const [conflictPolicy, setConflictPolicy] = useState<ConflictPolicy>('backup_existing');
  const [loading, setLoading] = useState(false);
  const [restoring, setRestoring] = useState(false);
  const [error, setError] = useState('');
  const [result, setResult] = useState<OperationResult | null>(null);
  const [shredded, setShredded] = useState(false);
  const [csvLaunchTip, setCsvLaunchTip] = useState('');

  const loadVault = async (dir: string) => {
    setError('');
    setUnlocked(false);
    setResult(null);
    setShredded(false);
    setLoading(true);
    try {
      const p = await api.loadVault(dir);
      setPreview(p);
      setSelectedIDs(new Set(p.items.map((i) => i.id)));
      setSelectedCSVs(new Set(p.browserCsvs.map((c) => c.id)));
      if (!p.manifest.hasEncryptedVault) {
        setUnlocked(true);
      }
    } catch (e: any) {
      setError(e?.message || String(e));
      setPreview(null);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (initialVaultDir && !preview) {
      setVaultDir(initialVaultDir);
      void loadVault(initialVaultDir);
    }
  }, [initialVaultDir]);

  const handlePickVault = async () => {
    const dir = await api.selectDirectory(
      t('选择包含 manifest.json 的备份仓目录', 'Select Vault Folder Containing manifest.json'),
    );
    if (dir) {
      setVaultDir(dir);
      await loadVault(dir);
    }
  };

  const handleUnlock = async () => {
    if (!preview) return;
    setError('');
    try {
      const ok = await api.verifyMasterPassword(preview.vaultDir, password);
      if (ok) {
        setUnlocked(true);
      } else {
        setError(t('主密码错误，请核对后重试。', 'Wrong master password. Please try again.'));
      }
    } catch (e: any) {
      setError(e?.message || String(e));
    }
  };

  const toggleID = (id: string) => {
    const next = new Set(selectedIDs);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    setSelectedIDs(next);
  };

  const toggleCSV = (id: string) => {
    const next = new Set(selectedCSVs);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    setSelectedCSVs(next);
  };

  const handleStartRestore = async () => {
    if (!preview) return;
    setError('');
    setResult(null);
    setShredded(false);
    if (preview.manifest.hasEncryptedVault && !unlocked) {
      const needEnc =
        preview.items.some((i) => i.encrypted && selectedIDs.has(i.id)) ||
        selectedCSVs.size > 0;
      if (needEnc) {
        setError(
          t(
            '所选内容包含主密码加密数据，请先输入主密码解锁保险箱。',
            'Selected items require the master password. Please unlock the vault first.',
          ),
        );
        return;
      }
    }

    setRestoring(true);
    try {
      const envToRestore = restoreUserEnv
        ? preview.envVars.filter((v) => v.scope === 'User')
        : [];
      const res = await api.startRestore({
        vaultDir: preview.vaultDir,
        masterPassword: password,
        targetUserProfile: preview.targetUserProfile,
        selectedItemIds: Array.from(selectedIDs),
        selectedBrowserCsvs: Array.from(selectedCSVs),
        restoreEnvVars: envToRestore,
        conflictPolicy,
        restoreWifi: restoreWiFi && selectedIDs.has('wifi-profiles'),
        skipWifiImportCommand: false,
      });
      setResult(res);
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setRestoring(false);
    }
  };

  const handleShredCSVs = async () => {
    if (!result?.extractedCsvs?.length) return;
    try {
      await api.shredFiles(result.extractedCsvs);
      setShredded(true);
    } catch (e: any) {
      setError(e?.message || String(e));
    }
  };

  const userEnvCount = preview?.envVars.filter((v) => v.scope === 'User').length || 0;

  return (
    <div className="h-full overflow-y-auto space-y-4 pr-1">
      {/* Vault Loader */}
      <div className="bg-panel border border-line rounded-xl p-4 space-y-3">
        <div>
          <h2 className="text-sm font-semibold text-ink flex items-center gap-2">
            <RotateCcw className="w-4 h-4" />
            {t(
              '选择备份仓并自动适配当前系统用户路径',
              'Load Backup Vault (Auto Cross-User Path Mapping)',
            )}
          </h2>
          <p className="text-xs text-sub mt-0.5">
            {t(
              '即使重装后更换了 Windows 用户名，ReVault 也会自动将旧路径映射恢复到当前用户的目录。',
              'Even if your Windows username changed after reinstalling, paths are remapped to the current user profile automatically.',
            )}
          </p>
        </div>

        <div className="flex gap-2">
          <input
            value={vaultDir}
            onChange={(e) => setVaultDir(e.target.value)}
            placeholder={t('选择包含 manifest.json 的备份仓文件夹', 'Folder containing manifest.json')}
            className="flex-1 px-3 py-2 bg-field border border-line rounded-lg text-xs font-mono text-ink focus:outline-none focus:border-strong"
          />
          <button
            onClick={handlePickVault}
            className="px-3 py-2 rounded-lg text-xs btn-secondary flex items-center gap-1.5"
          >
            <FolderOpen className="w-3.5 h-3.5" /> {t('选择目录', 'Browse')}
          </button>
          <button
            onClick={() => loadVault(vaultDir)}
            disabled={loading || !vaultDir.trim()}
            className="px-4 py-2 rounded-lg text-xs btn-primary disabled:opacity-50"
          >
            {loading ? t('读取中...', 'Loading...') : t('加载清单', 'Load Vault')}
          </button>
        </div>

        {preview && (
          <div className="flex flex-wrap items-center justify-between gap-3 bg-field border border-line rounded-lg p-3 text-xs">
            <div className="flex flex-wrap gap-4">
              <span>
                {t('源用户：', 'Source User: ')}
                <strong className="text-ink">{preview.manifest.sourceUsername}</strong>
              </span>
              <span>
                {t('目标用户：', 'Target User: ')}
                <strong className="text-ink">{preview.targetUsername}</strong>
              </span>
              <span className="text-muted">
                {t('备份时间：', 'Created: ')}
                {new Date(preview.manifest.createdAt).toLocaleString()}
              </span>
            </div>
            <div className="flex items-center gap-2">
              {preview.manifest.hasEncryptedVault ? (
                unlocked ? (
                  <span className="text-ok flex items-center gap-1 font-medium">
                    <Unlock className="w-3.5 h-3.5" /> {t('加密保险箱已解锁', 'Vault unlocked')}
                  </span>
                ) : (
                  <div className="flex items-center gap-1.5">
                    <input
                      type="password"
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      onKeyDown={(e) => e.key === 'Enter' && handleUnlock()}
                      placeholder={t('输入主密码解锁', 'Master password')}
                      className="px-2.5 py-1 bg-card border border-strong rounded-md text-xs text-ink focus:outline-none"
                    />
                    <button
                      onClick={handleUnlock}
                      className="px-2.5 py-1 rounded-md btn-primary flex items-center gap-1"
                    >
                      <KeyRound className="w-3 h-3" /> {t('解锁', 'Unlock')}
                    </button>
                  </div>
                )
              ) : (
                <span className="text-muted">{t('无加密保险箱', 'No encrypted vault')}</span>
              )}
            </div>
          </div>
        )}
      </div>

      {preview && (
        <>
          <div className="bg-panel border border-line rounded-xl p-4 flex flex-wrap items-center justify-between gap-4 text-xs">
            <div className="flex flex-wrap items-center gap-3">
              <span className="text-muted">{t('冲突策略：', 'Conflict policy:')}</span>
              {(
                [
                  ['backup_existing', t('保留原文件为 .revault.bak (推荐)', 'Backup existing (.revault.bak)')],
                  ['skip', t('跳过已存在', 'Skip existing')],
                  ['overwrite', t('直接覆盖', 'Overwrite')],
                ] as [ConflictPolicy, string][]
              ).map(([k, label]) => (
                <label key={k} className="flex items-center gap-1.5 cursor-pointer text-ink">
                  <input
                    type="radio"
                    checked={conflictPolicy === k}
                    onChange={() => setConflictPolicy(k)}
                    className="accent-current"
                  />
                  {label}
                </label>
              ))}
            </div>

            <div className="flex flex-wrap items-center gap-4">
              {userEnvCount > 0 && (
                <label className="flex items-center gap-1.5 cursor-pointer text-ok">
                  <input
                    type="checkbox"
                    checked={restoreUserEnv}
                    onChange={(e) => setRestoreUserEnv(e.target.checked)}
                    className="accent-current"
                  />
                  {t(
                    `恢复用户环境变量 (${userEnvCount} 项，Path 去重合并)`,
                    `Restore User env vars (${userEnvCount}, merge Path)`,
                  )}
                </label>
              )}
              {preview.items.some((i) => i.id === 'wifi-profiles') && (
                <label className="flex items-center gap-1.5 cursor-pointer text-ink">
                  <input
                    type="checkbox"
                    checked={restoreWiFi}
                    onChange={(e) => setRestoreWiFi(e.target.checked)}
                    className="accent-current"
                  />
                  {t('自动导入 Wi-Fi 密码', 'Import Wi-Fi profiles')}
                </label>
              )}
            </div>
          </div>

          <div className="bg-panel border border-line rounded-xl p-4 space-y-2.5">
            <h3 className="text-sm font-semibold text-ink">
              {t(
                `勾选需要恢复的目录与配置（已选 ${selectedIDs.size} / ${preview.items.length}）`,
                `Select items to restore (${selectedIDs.size} / ${preview.items.length})`,
              )}
            </h3>
            <div className="space-y-1.5 max-h-64 overflow-y-auto pr-1">
              {preview.items.map((it) => {
                const checked = selectedIDs.has(it.id);
                return (
                  <div
                    key={it.id}
                    onClick={() => toggleID(it.id)}
                    className={`cursor-pointer rounded-lg border p-2.5 flex items-center justify-between gap-3 text-xs transition ${
                      checked ? 'bg-card border-strong' : 'bg-field border-line'
                    }`}
                  >
                    <div className="flex items-center gap-2.5 min-w-0">
                      {checked ? (
                        <CheckSquare className="w-4 h-4 text-ink shrink-0" />
                      ) : (
                        <Square className="w-4 h-4 text-muted shrink-0" />
                      )}
                      <div className="min-w-0">
                        <div className="flex items-center gap-2">
                          <span className="font-semibold text-ink truncate">{it.name}</span>
                          <span className="text-[10px] px-1.5 py-0.5 rounded bg-chip text-muted border border-line">
                            {categoryLabel(it.category, lang)}
                          </span>
                          {it.encrypted && (
                            <span className="text-[10px] px-1.5 py-0.5 rounded badge-enc flex items-center gap-0.5">
                              <Lock className="w-2.5 h-2.5" /> {t('加密', 'Enc')}
                            </span>
                          )}
                          {it.hasConflict && (
                            <span className="text-[10px] px-1.5 py-0.5 rounded badge-optional">
                              {t('目标已存在', 'Exists')}
                            </span>
                          )}
                        </div>
                        <div className="text-[11px] text-muted font-mono truncate mt-0.5">
                          {t('恢复至：', 'Target: ')}
                          {it.targetPath}
                        </div>
                      </div>
                    </div>
                    <div className="text-right shrink-0 tabular-nums text-sub">
                      {formatBytes(it.sizeBytes)}
                    </div>
                  </div>
                );
              })}
            </div>
          </div>

          {preview.browserCsvs.length > 0 && (
            <div className="bg-panel border border-line rounded-xl p-4 space-y-3">
              <h3 className="text-sm font-semibold text-ink">
                {t(
                  '已加密的浏览器密码 CSV（解密至桌面供导入，导入后可一键粉碎）',
                  'Encrypted Browser Password CSVs (extract to Desktop, shred after import)',
                )}
              </h3>
              <div className="bg-card border border-line rounded-lg p-3 text-xs text-sub space-y-1">
                <div className="font-semibold text-ink">
                  {t('重装后恢复浏览器密码步骤', 'How to Import Passwords After Reinstall')}
                </div>
                <ol className="list-decimal pl-5 space-y-0.5 text-[11px] leading-relaxed">
                  <li>
                    {t(
                      '输入主密码解锁并点击「开始执行恢复」，加密的 CSV 将解密至桌面 ReVault-browser-import 文件夹。',
                      'Unlock with your master password and click "Start Restore" to extract CSVs to Desktop\\ReVault-browser-import.',
                    )}
                  </li>
                  <li>
                    {t(
                      '点击下方对应浏览器的「唤起浏览器并复制导入地址」，在地址栏按 Ctrl + V 回车，选择「导入密码 / 选择文件」选中桌面上的 CSV。',
                      'Click "Launch & Copy Import URL", press Ctrl+V + Enter in the browser address bar, and choose the decrypted CSV to import.',
                    )}
                  </li>
                  <li>
                    {t(
                      '导入完成后，立即点击下方红色的「粉碎明文 CSV」彻底销毁桌面上的明文密码文件。',
                      'Once imported, click "Shred CSVs" below to securely destroy the plaintext CSV files on your Desktop.',
                    )}
                  </li>
                </ol>
              </div>
              {csvLaunchTip && (
                <div className="text-[11px] alert-ok rounded-lg px-2.5 py-1.5">{csvLaunchTip}</div>
              )}
              <div className="space-y-1.5">
                {preview.browserCsvs.map((c) => {
                  const checked = selectedCSVs.has(c.id);
                  return (
                    <div
                      key={c.id}
                      onClick={() => toggleCSV(c.id)}
                      className="cursor-pointer bg-field border border-line rounded-lg px-3 py-2 flex items-center justify-between text-xs"
                    >
                      <div className="flex items-center gap-2">
                        {checked ? (
                          <CheckSquare className="w-4 h-4 text-ink" />
                        ) : (
                          <Square className="w-4 h-4 text-muted" />
                        )}
                        <span className="text-ink font-medium">
                          {c.browserName} ({c.profileName})
                        </span>
                        <span className="text-muted font-mono">{c.fileName}</span>
                      </div>
                      <button
                        onClick={async (e) => {
                          e.stopPropagation();
                          try {
                            await api.openBrowserPasswordManager(
                              c.browserId,
                              '',
                              c.profileName,
                              c.passwordManagerUrl,
                            );
                            setCsvLaunchTip(
                              t(
                                `已复制 ${c.passwordManagerUrl} 并唤起 ${c.browserName}，请在地址栏按 Ctrl + V 回车后导入解密的 CSV。`,
                                `Copied ${c.passwordManagerUrl} and focused ${c.browserName}. Press Ctrl+V + Enter in the address bar to import the decrypted CSV.`,
                              ),
                            );
                          } catch (err: any) {
                            setError(err?.message || String(err));
                          }
                        }}
                        className="text-sub hover:text-ink flex items-center gap-1"
                      >
                        <ExternalLink className="w-3 h-3" /> {t('唤起浏览器并复制导入地址', 'Launch & Copy Import URL')}
                      </button>
                    </div>
                  );
                })}
              </div>
            </div>
          )}

          <div className="bg-panel border border-line rounded-xl p-4 space-y-3">
            <div className="flex items-center justify-between gap-3">
              <div className="text-xs text-sub">
                {t(
                  '提示：恢复浏览器配置前请先关闭对应浏览器进程。',
                  'Tip: close browsers before restoring their profiles to avoid locked files.',
                )}
              </div>
              <button
                onClick={handleStartRestore}
                disabled={restoring}
                className="px-5 py-2.5 rounded-xl text-sm font-semibold btn-primary disabled:opacity-50 flex items-center gap-2"
              >
                {restoring ? <Loader2 className="w-4 h-4 animate-spin" /> : <RotateCcw className="w-4 h-4" />}
                {restoring ? t('正在恢复...', 'Restoring...') : t('开始执行恢复', 'Start Restore')}
              </button>
            </div>

            {(restoring || progress) && (
              <div className="space-y-1.5">
                <div className="flex justify-between text-xs text-sub">
                  <span>{progress?.message || t('处理中...', 'Working...')}</span>
                  <span className="tabular-nums">{progress?.percent ?? 0}%</span>
                </div>
                <div className="h-2 rounded-full bg-chip overflow-hidden">
                  <div
                    className="h-full bg-accent transition-all"
                    style={{ width: `${progress?.percent ?? 0}%` }}
                  />
                </div>
              </div>
            )}

            {error && <div className="text-xs alert-err rounded-lg p-3">{error}</div>}

            {result && (
              <div className="alert-ok rounded-xl p-3.5 space-y-2">
                <div className="flex items-center gap-2 font-semibold text-sm">
                  <CheckCircle2 className="w-4 h-4" />
                  {result.summary}
                </div>
                {result.extractedCsvs?.length > 0 && !shredded && (
                  <div className="flex flex-wrap items-center justify-between gap-2 alert-warn rounded-lg p-2.5 text-xs">
                    <span>
                      {t(
                        `已解密 ${result.extractedCsvs.length} 个浏览器密码 CSV 到桌面 ReVault-browser-import，导入后请立即粉碎！`,
                        `Decrypted ${result.extractedCsvs.length} CSV(s) to Desktop\\ReVault-browser-import. Shred them once imported.`,
                      )}
                    </span>
                    <div className="flex gap-2">
                      <button
                        onClick={() => onOpenPath(result.extractedCsvs[0])}
                        className="px-2.5 py-1 rounded btn-secondary"
                      >
                        {t('打开文件', 'Open')}
                      </button>
                      <button
                        onClick={handleShredCSVs}
                        className="px-2.5 py-1 rounded bg-rose-600 hover:bg-rose-500 text-white flex items-center gap-1"
                      >
                        <Trash2 className="w-3 h-3" /> {t('粉碎明文 CSV', 'Shred CSVs')}
                      </button>
                    </div>
                  </div>
                )}
                {shredded && (
                  <div className="text-xs">
                    {t('已安全覆写并彻底粉碎解密后的明文 CSV。', 'Plaintext CSV files securely shredded.')}
                  </div>
                )}
                {result.warnings?.length > 0 && (
                  <details className="text-xs text-warn">
                    <summary className="cursor-pointer">
                      {t(`查看 ${result.warnings.length} 条提示`, `${result.warnings.length} warnings`)}
                    </summary>
                    <ul className="mt-1 space-y-0.5 list-disc pl-4 max-h-32 overflow-y-auto">
                      {result.warnings.map((w, i) => (
                        <li key={i}>{w}</li>
                      ))}
                    </ul>
                  </details>
                )}
              </div>
            )}
          </div>
        </>
      )}
    </div>
  );
};
