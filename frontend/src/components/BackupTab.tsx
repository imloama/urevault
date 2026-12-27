import React, { useMemo, useState } from 'react';
import {
  AlertTriangle,
  CheckCircle2,
  FolderOpen,
  HardDrive,
  Loader2,
  Lock,
  ShieldCheck,
} from 'lucide-react';
import { api } from '../api';
import { formatBytes, passwordStrength } from '../format';
import { useI18n } from '../i18n';
import type {
  BackupItem,
  BrowserAccountStatus,
  DiskVolume,
  EnvVarEntry,
  InstalledAppEntry,
  OperationResult,
  ProgressEvent,
  SystemAccountAsset,
} from '../types';

interface BackupTabProps {
  items: BackupItem[];
  browsers: BrowserAccountStatus[];
  disks: DiskVolume[];
  envVars: EnvVarEntry[];
  systemAccounts: SystemAccountAsset[];
  installedApps: InstalledAppEntry[];
  sourceUsername: string;
  sourceProfile: string;
  shredSourceCSVs: boolean;
  destDir: string;
  onChangeDestDir: (dir: string) => void;
  progress: ProgressEvent | null;
  onOpenPath: (path: string) => void;
}

export const BackupTab: React.FC<BackupTabProps> = ({
  items,
  browsers,
  disks,
  envVars,
  systemAccounts,
  installedApps,
  sourceUsername,
  sourceProfile,
  shredSourceCSVs,
  destDir,
  onChangeDestDir,
  progress,
  onOpenPath,
}) => {
  const { lang, t } = useI18n();
  const [password, setPassword] = useState('');
  const [confirmPwd, setConfirmPwd] = useState('');
  const [includeWinget, setIncludeWinget] = useState(true);
  const [includeHosts, setIncludeHosts] = useState(true);
  const [running, setRunning] = useState(false);
  const [error, setError] = useState('');
  const [result, setResult] = useState<OperationResult | null>(null);

  const selectedItems = useMemo(() => items.filter((i) => i.selected), [items]);
  const plainItems = useMemo(() => selectedItems.filter((i) => !i.encrypt), [selectedItems]);
  const encItems = useMemo(() => selectedItems.filter((i) => i.encrypt), [selectedItems]);
  const attachedCSVs = useMemo(
    () =>
      browsers
        .filter((b) => Boolean(b.importedCsvPath))
        .map((b) => ({
          browserId: b.browserId,
          browserName: b.browserName,
          profileName: b.profileName,
          csvPath: b.importedCsvPath,
        })),
    [browsers],
  );

  const plainBytes = plainItems.reduce((s, i) => s + (i.skipCaches ? i.cleanBytes : i.totalBytes), 0);
  const encBytes = encItems.reduce((s, i) => s + (i.skipCaches ? i.cleanBytes : i.totalBytes), 0);
  const totalBytes = plainBytes + encBytes;
  const needEncryption = encItems.length > 0 || attachedCSVs.length > 0;

  const strength = passwordStrength(password, lang);

  const targetDisk = useMemo(() => {
    if (!destDir) return null;
    const drive = destDir.slice(0, 2).toUpperCase();
    return disks.find((d) => d.driveLetter.toUpperCase() === drive) || null;
  }, [destDir, disks]);

  const isOnSystemDisk = Boolean(targetDisk?.isSystemDrive);
  const isSpaceLow = Boolean(targetDisk && totalBytes + 128 * 1024 * 1024 > targetDisk.freeBytes);

  const handlePickDest = async () => {
    const dir = await api.selectDirectory(
      t('选择备份仓存放目录（建议非系统盘或移动硬盘）', 'Select Backup Vault Directory (non-system drive)'),
    );
    if (dir) onChangeDestDir(dir);
  };

  const handleStart = async () => {
    setError('');
    setResult(null);
    if (!destDir.trim()) {
      setError(t('请先选择备份存放目录。', 'Please select a destination folder first.'));
      return;
    }
    if (isOnSystemDisk) {
      setError(
        t(
          '安全限制：不能将备份仓放到系统盘（C 盘），否则重装格式化时会一起丢失。',
          'Safety block: Cannot store the backup vault on the system drive (C:).',
        ),
      );
      return;
    }
    if (selectedItems.length === 0 && attachedCSVs.length === 0) {
      setError(t('请至少勾选一项要备份的内容。', 'Please select at least one item to back up.'));
      return;
    }
    if (needEncryption) {
      if (password.length < 6) {
        setError(
          t(
            '存在需要加密保护的敏感项或浏览器密码 CSV，请设置至少 6 位主密码。',
            'Encrypted items or browser CSVs are selected. Please set a master password (min 6 chars).',
          ),
        );
        return;
      }
      if (password !== confirmPwd) {
        setError(t('两次输入的主密码不一致。', 'Master passwords do not match.'));
        return;
      }
    }

    setRunning(true);
    try {
      const res = await api.startBackup({
        destDir,
        masterPassword: password,
        items,
        browserCsvs: attachedCSVs,
        shredSourceCsvs: shredSourceCSVs,
        envVars,
        systemAccounts,
        installedApps,
        sourceUsername,
        sourceProfile,
        includeWinget,
        includeHosts,
        allowSystemDisk: false,
      });
      setResult(res);
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setRunning(false);
    }
  };

  return (
    <div className="h-full overflow-y-auto space-y-4 pr-1">
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        {/* Destination */}
        <div className="bg-panel border border-line rounded-xl p-4 space-y-3">
          <h2 className="text-sm font-semibold text-ink flex items-center gap-2">
            <HardDrive className="w-4 h-4" />
            {t('1. 选择备份仓存放目录', '1. Choose Vault Destination')}
          </h2>
          <div className="flex gap-2">
            <input
              value={destDir}
              onChange={(e) => onChangeDestDir(e.target.value)}
              placeholder={t('例如：D:\\ReVault-Backup 或移动硬盘', 'e.g. D:\\ReVault-Backup or external drive')}
              className="flex-1 px-3 py-2 bg-field border border-line rounded-lg text-xs font-mono text-ink focus:outline-none focus:border-strong"
            />
            <button
              onClick={handlePickDest}
              className="px-3 py-2 rounded-lg text-xs btn-secondary flex items-center gap-1.5 shrink-0"
            >
              <FolderOpen className="w-3.5 h-3.5" /> {t('浏览', 'Browse')}
            </button>
          </div>

          {targetDisk && (
            <div
              className={`text-xs rounded-lg p-2.5 ${
                isOnSystemDisk || isSpaceLow
                  ? 'alert-err'
                  : 'bg-field border border-line text-sub'
              }`}
            >
              <div className="flex justify-between mb-1">
                <span>
                  {t('目标分区：', 'Drive: ')}
                  {targetDisk.driveLetter} {targetDisk.label && `(${targetDisk.label})`}
                </span>
                <span className="tabular-nums">
                  {t('剩余', 'Free')} {formatBytes(targetDisk.freeBytes)} / {formatBytes(targetDisk.totalBytes)}
                </span>
              </div>
              {isOnSystemDisk && (
                <div className="text-[11px]">
                  {t('禁止放在系统盘！请选择其他分区或外置硬盘。', 'Cannot save to system drive. Pick another volume.')}
                </div>
              )}
              {!isOnSystemDisk && isSpaceLow && (
                <div className="text-[11px]">
                  {t('目标盘空间不足，请精简勾选或更换移动硬盘。', 'Not enough free space on the target drive.')}
                </div>
              )}
            </div>
          )}

          <div className="grid grid-cols-3 gap-2 text-center pt-1">
            <div className="bg-field border border-line rounded-lg p-2.5">
              <div className="text-[11px] text-muted">{t('明文镜像', 'Plain Mirror')}</div>
              <div className="text-sm font-semibold text-ink mt-0.5 tabular-nums">
                {formatBytes(plainBytes)}
              </div>
              <div className="text-[10px] text-muted">
                {plainItems.length} {t('项', 'items')}
              </div>
            </div>
            <div className="bg-field border border-line rounded-lg p-2.5">
              <div className="text-[11px] text-ok">{t('加密保险箱', 'Encrypted Vault')}</div>
              <div className="text-sm font-semibold text-ink mt-0.5 tabular-nums">
                {formatBytes(encBytes)}
              </div>
              <div className="text-[10px] text-muted">
                {encItems.length} + {attachedCSVs.length} CSV
              </div>
            </div>
            <div className="bg-field border border-line rounded-lg p-2.5">
              <div className="text-[11px] text-sub">{t('总预计占用', 'Total Est.')}</div>
              <div className="text-sm font-semibold text-ink mt-0.5 tabular-nums">
                {formatBytes(totalBytes)}
              </div>
              <div className="text-[10px] text-muted">ReVault.exe</div>
            </div>
          </div>

          <div className="flex flex-wrap gap-4 pt-1 text-xs text-sub">
            <label className="flex items-center gap-1.5 cursor-pointer">
              <input
                type="checkbox"
                checked={includeWinget}
                onChange={(e) => setIncludeWinget(e.target.checked)}
                className="accent-current"
              />
              {t('导出 winget 软件列表', 'Export winget packages')}
            </label>
            <label className="flex items-center gap-1.5 cursor-pointer">
              <input
                type="checkbox"
                checked={includeHosts}
                onChange={(e) => setIncludeHosts(e.target.checked)}
                className="accent-current"
              />
              {t('备份 hosts 文件', 'Backup hosts file')}
            </label>
          </div>
        </div>

        {/* Master Password Setup */}
        <div className="bg-panel border border-line rounded-xl p-4 space-y-3">
          <h2 className="text-sm font-semibold text-ink flex items-center gap-2">
            <Lock className="w-4 h-4 text-ok" />
            {t('2. 设置保险箱主密码（Argon2id + AES-256-GCM）', '2. Master Password (Argon2id + AES-256-GCM)')}
          </h2>

          <p className="text-xs text-sub leading-relaxed">
            {t(
              '所有标记为「加密」的敏感资产（SSH 私钥、AI/云 Token、Wi-Fi 密码、浏览器导出的密码 CSV）都将通过主密码分块认证加密存入 vault/secrets.revault.enc。',
              'Items marked Encrypted (SSH keys, tokens, Wi-Fi profiles, browser password CSVs) are chunk-encrypted into vault/secrets.revault.enc using your master password.',
            )}
          </p>

          <div className="space-y-2.5">
            <div>
              <label className="block text-[11px] text-muted mb-1">
                {t('主密码', 'Master Password')}{' '}
                {needEncryption
                  ? t('(必填，至少 6 位)', '(required, min 6 chars)')
                  : t('(当前无加密项，可选)', '(optional)')}
              </label>
              <input
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder={t('输入高强度主密码', 'Enter a strong master password')}
                className="w-full px-3 py-2 bg-field border border-line rounded-lg text-xs text-ink focus:outline-none focus:border-strong"
              />
              {password && (
                <div className="mt-1.5 flex items-center gap-2">
                  <div className="flex-1 h-1.5 rounded-full bg-chip overflow-hidden">
                    <div
                      className={`h-full transition-all ${strength.color}`}
                      style={{ width: `${(strength.score / 3) * 100}%` }}
                    />
                  </div>
                  <span className="text-[11px] text-muted">{strength.label}</span>
                </div>
              )}
            </div>
            <div>
              <label className="block text-[11px] text-muted mb-1">
                {t('确认主密码', 'Confirm Master Password')}
              </label>
              <input
                type="password"
                value={confirmPwd}
                onChange={(e) => setConfirmPwd(e.target.value)}
                placeholder={t('再次输入主密码', 'Re-enter master password')}
                className="w-full px-3 py-2 bg-field border border-line rounded-lg text-xs text-ink focus:outline-none focus:border-strong"
              />
            </div>
          </div>

          <div className="flex items-start gap-2 text-[11px] alert-warn rounded-lg p-2.5">
            <AlertTriangle className="w-3.5 h-3.5 shrink-0 mt-0.5" />
            <span>
              {t(
                '零知识本地加密：主密码不保存于任何位置，一旦忘记无法找回加密保险箱数据，请务必妥善记忆。',
                'Zero-knowledge local encryption: your master password is never stored anywhere and cannot be recovered if forgotten.',
              )}
            </span>
          </div>
        </div>
      </div>

      {/* Action & Progress */}
      <div className="bg-panel border border-line rounded-xl p-4 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="text-xs text-sub">
            {t(
              '备份完成后会自动把 ReVault.exe 复制到备份仓根目录，重装系统后直接双击即可恢复。',
              'ReVault.exe is bundled into the vault root so you can launch it directly on a freshly installed Windows system.',
            )}
          </div>
          <button
            onClick={handleStart}
            disabled={running}
            className="px-5 py-2.5 rounded-xl text-sm font-semibold btn-primary disabled:opacity-50 flex items-center gap-2 transition"
          >
            {running ? <Loader2 className="w-4 h-4 animate-spin" /> : <ShieldCheck className="w-4 h-4" />}
            {running ? t('正在执行备份...', 'Backing up...') : t('开始执行备份', 'Start Backup')}
          </button>
        </div>

        {(running || progress) && (
          <div className="space-y-1.5 pt-1">
            <div className="flex justify-between text-xs text-sub">
              <span>{progress?.message || t('准备中...', 'Preparing...')}</span>
              <span className="tabular-nums">{progress?.percent ?? 0}%</span>
            </div>
            <div className="h-2 rounded-full bg-chip overflow-hidden">
              <div
                className="h-full bg-accent transition-all duration-200"
                style={{ width: `${progress?.percent ?? 0}%` }}
              />
            </div>
          </div>
        )}

        {error && <div className="text-xs alert-err rounded-lg p-3">{error}</div>}

        {result && (
          <div className="alert-ok rounded-xl p-3.5 space-y-2">
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2 font-semibold text-sm">
                <CheckCircle2 className="w-4 h-4" />
                {result.summary}
              </div>
              <button
                onClick={() => onOpenPath(result.vaultDir)}
                className="px-3 py-1 rounded-lg text-xs btn-secondary flex items-center gap-1"
              >
                <FolderOpen className="w-3.5 h-3.5" /> {t('打开目录', 'Open Folder')}
              </button>
            </div>
            <div className="text-xs flex flex-wrap gap-4 tabular-nums">
              <span>
                {t('总写入：', 'Written: ')}
                {formatBytes(result.bytesProcessed)}
              </span>
              <span>
                {t('加密区：', 'Encrypted: ')}
                {formatBytes(result.encryptedBytes)}
              </span>
              <span>
                {t('文件数：', 'Files: ')}
                {result.filesProcessed}
              </span>
            </div>
            {result.warnings?.length > 0 && (
              <details className="text-xs text-warn pt-1">
                <summary className="cursor-pointer">
                  {t(
                    `有 ${result.warnings.length} 条提示/被跳过文件（点击展开）`,
                    `${result.warnings.length} warnings / skipped files`,
                  )}
                </summary>
                <ul className="mt-1.5 space-y-0.5 max-h-32 overflow-y-auto pl-4 list-disc">
                  {result.warnings.map((w, idx) => (
                    <li key={idx}>{w}</li>
                  ))}
                </ul>
              </details>
            )}
          </div>
        )}
      </div>
    </div>
  );
};
