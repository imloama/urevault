import React, { useState } from 'react';
import {
  BookOpen,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  ClipboardCopy,
  ExternalLink,
  FileKey2,
  Globe,
  HardDrive,
  KeyRound,
  Monitor,
  ShieldAlert,
  Terminal,
  Trash2,
  Upload,
  Wifi,
} from 'lucide-react';
import type {
  BrowserAccountStatus,
  EnvVarEntry,
  InstalledAppEntry,
  SystemAccountAsset,
} from '../types';
import { formatBytes } from '../format';
import { useI18n } from '../i18n';

interface AccountsTabProps {
  browsers: BrowserAccountStatus[];
  systemAccounts: SystemAccountAsset[];
  envVars: EnvVarEntry[];
  installedApps: InstalledAppEntry[];
  shredSourceCSVs: boolean;
  onToggleShredCSVs: () => void;
  onAttachBrowserCSV: (browserIndex: number) => void;
  onRemoveBrowserCSV: (browserIndex: number) => void;
  onOpenBrowserPasswords: (b: BrowserAccountStatus) => Promise<void>;
  onOpenCredWiz: () => void;
}

export const AccountsTab: React.FC<AccountsTabProps> = ({
  browsers,
  systemAccounts,
  envVars,
  installedApps,
  shredSourceCSVs,
  onToggleShredCSVs,
  onAttachBrowserCSV,
  onRemoveBrowserCSV,
  onOpenBrowserPasswords,
  onOpenCredWiz,
}) => {
  const { t } = useI18n();
  const [guideOpen, setGuideOpen] = useState(true);
  const [guideBrowser, setGuideBrowser] = useState<'chrome' | 'edge' | 'firefox' | 'other'>('chrome');
  const [launchFeedback, setLaunchFeedback] = useState<Record<string, { ok: boolean; msg: string }>>({});
  const nonCEnvVars = envVars.filter((v) => v.pointsToNonCDrive);
  const nonCApps = installedApps.filter((a) => !a.onCDrive);

  const guideSteps: Record<'chrome' | 'edge' | 'firefox' | 'other', { label: string; url: string; shortcut: string; menuPath: string; note: string }> = {
    chrome: {
      label: 'Chrome',
      url: 'chrome://password-manager/settings',
      shortcut: t(
        '地址栏粘贴 chrome://password-manager/settings 回车 → 找到「导出密码」→ 点击「下载文件」（输入 Windows PIN/开机密码验证）→ 保存 .csv 到下载目录。',
        'Paste chrome://password-manager/settings into the address bar and press Enter → find "Export passwords" → click "Download file" (confirm Windows PIN/password) → save .csv to Downloads.',
      ),
      menuPath: t(
        '右上角 ⋮ → 密码和自动填充 → Google 密码管理工具 → 左侧「设置」→ 导出密码（下载文件）',
        'Top-right ⋮ → Passwords and autofill → Google Password Manager → Settings → Export passwords (Download file)',
      ),
      note: t(
        '如果有多个 Chrome 账号配置（Default / Profile 1 等），请分别导出并挂载到对应卡片。',
        'If you have multiple Chrome profiles (Default / Profile 1, etc.), export each one and attach it to the matching card.',
      ),
    },
    edge: {
      label: 'Edge',
      url: 'edge://wallet/passwords',
      shortcut: t(
        '地址栏粘贴 edge://wallet/passwords 回车 → 在「已保存的密码」列表右侧点击「…」→ 选择「导出密码」→ 验证 Windows 密码后保存 .csv。',
        'Paste edge://wallet/passwords into the address bar and press Enter → click "…" next to Saved passwords → "Export passwords" → verify Windows password and save .csv.',
      ),
      menuPath: t(
        '右上角 … → 设置 → 个人资料 → 密码 → 列表右上角 … → 导出密码',
        'Top-right … → Settings → Profiles → Passwords → … above list → Export passwords',
      ),
      note: t(
        'Edge 若已开启微软账号云同步，仍建议额外导出 CSV 双重保险。',
        'Even if Microsoft Account sync is enabled, exporting a CSV provides an extra offline backup.',
      ),
    },
    firefox: {
      label: 'Firefox',
      url: 'about:logins',
      shortcut: t(
        '地址栏粘贴 about:logins 回车 → 点击页面右上角「⋯」→ 选择「导出登录信息…」→ 确认并保存 .csv。',
        'Paste about:logins into the address bar and press Enter → click "⋯" at top right → "Export Logins…" → confirm and save .csv.',
      ),
      menuPath: t(
        '右上角 ≡ 菜单 → 密码 → 页面右上角 ⋯ → 导出登录信息…',
        'Top-right ≡ menu → Passwords → ⋯ at top right → Export Logins…',
      ),
      note: t(
        'Firefox Profile 在「智能盘点」中已默认加密备份，额外导出 CSV 可用于跨浏览器迁移。',
        'Firefox profiles are already backed up in Smart Scan; exporting CSV is useful as a portable backup.',
      ),
    },
    other: {
      label: 'Brave / Vivaldi',
      url: 'brave://password-manager/settings',
      shortcut: t(
        'Brave 粘贴 brave://password-manager/settings（Vivaldi 粘贴 vivaldi://settings/passwords）回车 → 设置 → 点击「导出密码」保存 .csv。',
        'Paste brave://password-manager/settings (or vivaldi://settings/passwords) and press Enter → Settings → "Export passwords" to save .csv.',
      ),
      menuPath: t(
        '设置 → 自动填充与密码 → 密码管理器 → 设置 → 导出密码',
        'Settings → Autofill and passwords → Password Manager → Settings → Export passwords',
      ),
      note: t(
        '所有 Chromium 系浏览器均拦截外部程序直接打开内部设置页，请使用 Ctrl + V 粘贴访问。',
        'All Chromium-based browsers block external CLI launches of internal settings URLs — use Ctrl+V to navigate.',
      ),
    },
  };

  const handleLaunch = async (b: BrowserAccountStatus) => {
    const key = `${b.browserId}-${b.profileName}`;
    try {
      await onOpenBrowserPasswords(b);
      setLaunchFeedback((prev) => ({
        ...prev,
        [key]: {
          ok: true,
          msg: t(
            `已复制 ${b.passwordManagerUrl} 并唤起 ${b.browserName} (${b.profileName})。请在地址栏按 Ctrl + V 回车打开密码设置，导出 CSV 后再挂载到下方。`,
            `Copied ${b.passwordManagerUrl} and focused ${b.browserName} (${b.profileName}). Press Ctrl+V then Enter in the address bar, export CSV, and attach it below.`,
          ),
        },
      }));
    } catch (e: any) {
      setLaunchFeedback((prev) => ({
        ...prev,
        [key]: {
          ok: false,
          msg: t(`唤起浏览器失败：${e?.message || e}。请手动复制地址打开。`, `Launch failed: ${e?.message || e}. Copy the URL manually.`),
        },
      }));
    }
  };

  const handleCopyOnly = async (b: BrowserAccountStatus) => {
    const key = `${b.browserId}-${b.profileName}`;
    try {
      await navigator.clipboard.writeText(b.passwordManagerUrl);
      setLaunchFeedback((prev) => ({
        ...prev,
        [key]: {
          ok: true,
          msg: t(
            `已复制 ${b.passwordManagerUrl}，请粘贴到浏览器地址栏并回车。`,
            `Copied ${b.passwordManagerUrl}. Paste it into your browser address bar and press Enter.`,
          ),
        },
      }));
    } catch {
      // ignore clipboard errors
    }
  };

  const kindMeta: Record<string, { label: string; icon: React.ReactNode }> = {
    windows_credential: {
      label: t('Windows 凭据', 'Windows Credential'),
      icon: <KeyRound className="w-3.5 h-3.5 text-warn" />,
    },
    rdp_server: {
      label: t('远程桌面 (RDP)', 'Remote Desktop (RDP)'),
      icon: <Monitor className="w-3.5 h-3.5 text-ink" />,
    },
    mapped_drive: {
      label: t('网络映射盘', 'Mapped Drive'),
      icon: <HardDrive className="w-3.5 h-3.5 text-sub" />,
    },
    wifi_profile: {
      label: t('Wi-Fi 网络', 'Wi-Fi Profile'),
      icon: <Wifi className="w-3.5 h-3.5 text-ok" />,
    },
    ssh_key: {
      label: t('SSH / GPG 密钥', 'SSH / GPG Key'),
      icon: <FileKey2 className="w-3.5 h-3.5 text-danger" />,
    },
    git_identity: {
      label: t('Git 凭据', 'Git Identity'),
      icon: <Terminal className="w-3.5 h-3.5 text-ink" />,
    },
    cloud_cli: {
      label: t('云 / CLI Token', 'Cloud / CLI Token'),
      icon: <KeyRound className="w-3.5 h-3.5 text-ok" />,
    },
  };

  return (
    <div className="h-full overflow-y-auto space-y-5 pr-1">
      {/* Browser Password Safe Migration */}
      <section className="bg-panel border border-line rounded-xl p-4 space-y-3">
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div>
            <h2 className="text-sm font-semibold text-ink flex items-center gap-2">
              <Globe className="w-4 h-4" />
              {t('浏览器已存账号与密码（合规加密迁移）', 'Saved Browser Passwords (Encrypted Migration)')}
            </h2>
            <p className="text-xs text-sub mt-1">
              {t(
                '受 Windows DPAPI 保护，直接拷贝密文到新系统后密码会失效。请打开浏览器官方密码页导出 CSV，挂载到 ReVault 后用主密码 AES-256-GCM 加密保存。',
                'Because Windows DPAPI binds encrypted passwords to the old OS user, export a CSV from each browser and attach it here to encrypt with your master password (AES-256-GCM).',
              )}
            </p>
          </div>
          <label className="flex items-center gap-2 text-xs badge-enc px-3 py-1.5 rounded-lg cursor-pointer">
            <input
              type="checkbox"
              checked={shredSourceCSVs}
              onChange={onToggleShredCSVs}
              className="accent-current"
            />
            <Trash2 className="w-3.5 h-3.5" />
            {t('加密后自动粉碎原明文 CSV', 'Shred plaintext CSV after encrypting')}
          </label>
        </div>

        {browsers.length === 0 ? (
          <div className="text-xs text-muted py-4">
            {t('未检测到主流浏览器 Profile', 'No browser profiles detected')}
          </div>
        ) : (
          <>
            <div className="bg-card border border-line rounded-xl overflow-hidden">
              <button
                type="button"
                onClick={() => setGuideOpen((v) => !v)}
                className="w-full px-3.5 py-2.5 flex items-center justify-between gap-2 text-left hover:bg-chip transition"
              >
                <span className="flex items-center gap-2 text-xs font-semibold text-ink">
                  <BookOpen className="w-4 h-4" />
                  {t('浏览器密码导出操作说明（请按以下 4 步完成）', 'How to Export Browser Passwords (4 Steps)')}
                </span>
                <span className="flex items-center gap-1 text-[11px] text-muted">
                  {guideOpen ? t('收起', 'Collapse') : t('展开', 'Expand')}
                  {guideOpen ? <ChevronUp className="w-3.5 h-3.5" /> : <ChevronDown className="w-3.5 h-3.5" />}
                </span>
              </button>

              {guideOpen && (
                <div className="px-3.5 pb-3.5 pt-2 border-t border-line space-y-3 text-xs">
                  {/* 4-step workflow cards */}
                  <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-2">
                    {[
                      {
                        step: '1',
                        title: t('唤起浏览器 & 复制地址', 'Launch & Copy URL'),
                        desc: t(
                          '点击下方对应卡片的「1. 唤起浏览器并复制地址」，ReVault 会自动复制密码页地址并在对应配置中打开新标签页。',
                          'Click "1. Launch Browser & Copy URL" on a card below. ReVault copies the settings URL and opens a tab in that profile.',
                        ),
                      },
                      {
                        step: '2',
                        title: t('粘贴直达并导出 CSV', 'Paste & Export CSV'),
                        desc: t(
                          '在浏览器地址栏按 Ctrl + V 回车 → 点击「导出密码」→ 输入 Windows PIN/开机密码验证 → 保存 .csv（默认在下载目录）。',
                          'Press Ctrl+V then Enter in the address bar → click "Export passwords" → confirm Windows PIN/password → save .csv to Downloads.',
                        ),
                      },
                      {
                        step: '3',
                        title: t('挂载 CSV 到卡片', 'Attach CSV'),
                        desc: t(
                          '回到本页点击「2. 添加导出的 CSV」，选择刚才保存的 .csv 文件（对话框默认定位到下载目录）。',
                          'Return here and click "2. Attach CSV" on the matching card to select the exported .csv file.',
                        ),
                      },
                      {
                        step: '4',
                        title: t('加密备份 & 粉碎明文', 'Encrypt & Shred'),
                        desc: t(
                          '前往左侧「加密备份」设置主密码并开始备份 — ReVault 会以 AES-256-GCM 加密入库并自动覆写粉碎原明文 .csv。',
                          'Go to "Export Vault", set your Master Password, and back up — ReVault encrypts the CSV and shreds the plaintext file.',
                        ),
                      },
                    ].map((s) => (
                      <div key={s.step} className="bg-field border border-line rounded-lg p-2.5 space-y-1">
                        <div className="flex items-center gap-1.5 font-semibold text-ink">
                          <span className="w-4 h-4 rounded-full btn-primary text-[10px] flex items-center justify-center shrink-0">
                            {s.step}
                          </span>
                          <span>{s.title}</span>
                        </div>
                        <p className="text-[11px] text-sub leading-relaxed">{s.desc}</p>
                      </div>
                    ))}
                  </div>

                  {/* Interactive browser-specific menu guide */}
                  <div className="bg-field border border-line rounded-lg p-3 space-y-2">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <span className="text-[11px] font-medium text-sub">
                        {t('各浏览器详细导出路径（含菜单备用方式）：', 'Browser-specific paths (including menu fallback):')}
                      </span>
                      <div className="flex flex-wrap gap-1">
                        {(['chrome', 'edge', 'firefox', 'other'] as const).map((bk) => (
                          <button
                            key={bk}
                            type="button"
                            onClick={() => setGuideBrowser(bk)}
                            className={`px-2 py-0.5 rounded text-[11px] font-medium transition ${
                              guideBrowser === bk ? 'btn-primary' : 'btn-secondary'
                            }`}
                          >
                            {guideSteps[bk].label}
                          </button>
                        ))}
                      </div>
                    </div>

                    <div className="text-[11px] space-y-1 text-sub leading-relaxed">
                      <div>
                        <strong className="text-ink">{t('快捷方式：', 'Direct URL: ')}</strong>
                        {guideSteps[guideBrowser].shortcut}
                      </div>
                      <div>
                        <strong className="text-ink">{t('菜单路径：', 'Menu path: ')}</strong>
                        {guideSteps[guideBrowser].menuPath}
                      </div>
                      <div className="text-muted">{guideSteps[guideBrowser].note}</div>
                    </div>
                  </div>
                </div>
              )}
            </div>

            <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
              {browsers.map((b, idx) => {
                const key = `${b.browserId}-${b.profileName}`;
                const fb = launchFeedback[key];
                return (
                  <div
                    key={key}
                    className="bg-card border border-line rounded-xl p-3.5 space-y-2.5"
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div>
                        <div className="text-sm font-semibold text-ink">
                          {b.browserName} <span className="text-xs text-muted">({b.profileName})</span>
                        </div>
                        <div className="text-xs text-sub mt-0.5">
                          {b.hasLoginData ? (
                            <>
                              {t(
                                `检测到本地登录库 (${formatBytes(b.loginDbBytes)})`,
                                `Login DB found (${formatBytes(b.loginDbBytes)})`,
                              )}
                              {b.estimatedAccountCount > 0 && (
                                <span className="text-warn ml-1">
                                  ·{' '}
                                  {t(
                                    `估算约 ${b.estimatedAccountCount} 条站点记录`,
                                    `~${b.estimatedAccountCount} entries`,
                                  )}
                                </span>
                              )}
                            </>
                          ) : (
                            t('未检测到保存的登录库', 'No login database found')
                          )}
                        </div>
                      </div>
                      {b.importedCsvPath ? (
                        <span className="text-[11px] px-2 py-0.5 rounded-full badge-enc flex items-center gap-1 shrink-0">
                          <CheckCircle2 className="w-3 h-3" /> {t('已挂载待加密', 'Attached')}
                        </span>
                      ) : b.hasLoginData ? (
                        <span className="text-[11px] px-2 py-0.5 rounded-full badge-optional flex items-center gap-1 shrink-0">
                          <ShieldAlert className="w-3 h-3" /> {t('待导出 CSV', 'Needs CSV')}
                        </span>
                      ) : null}
                    </div>

                    <div className="flex items-center justify-between gap-2 bg-field border border-line rounded-lg px-2.5 py-1.5 text-[11px]">
                      <code className="text-sub font-mono truncate">{b.passwordManagerUrl}</code>
                      <button
                        onClick={() => void handleCopyOnly(b)}
                        className="text-muted hover:text-ink flex items-center gap-1 shrink-0"
                        title={t('复制地址', 'Copy URL')}
                      >
                        <ClipboardCopy className="w-3 h-3" /> {t('复制', 'Copy')}
                      </button>
                    </div>

                    {fb && (
                      <div className={`text-[11px] rounded-lg px-2.5 py-1.5 ${fb.ok ? 'alert-ok' : 'alert-err'}`}>
                        {fb.msg}
                      </div>
                    )}

                    {b.importedCsvPath && (
                      <div className="space-y-1.5">
                        <div className="flex items-center justify-between gap-2 text-xs alert-ok rounded-lg px-2.5 py-1.5">
                          <span className="truncate font-mono">{b.importedCsvPath}</span>
                          <button
                            onClick={() => onRemoveBrowserCSV(idx)}
                            className="text-danger hover:underline shrink-0"
                          >
                            {t('移除', 'Remove')}
                          </button>
                        </div>
                        <div className="text-[11px] text-ok">
                          {t(
                            '已就绪：前往左侧「加密备份」设置主密码并开始备份，即可加密入库（并自动粉碎原明文 CSV）。',
                            'Ready: go to "Export Vault", set your Master Password, and start backup to encrypt and shred the plaintext CSV.',
                          )}
                        </div>
                      </div>
                    )}

                    <div className="flex flex-wrap gap-2">
                      <button
                        onClick={() => void handleLaunch(b)}
                        className="px-2.5 py-1.5 rounded-lg text-xs btn-secondary flex items-center gap-1.5 transition"
                      >
                        <ExternalLink className="w-3.5 h-3.5" />
                        {t('1. 唤起浏览器并复制地址', '1. Launch Browser & Copy URL')}
                      </button>
                      <button
                        onClick={() => onAttachBrowserCSV(idx)}
                        className="px-2.5 py-1.5 rounded-lg text-xs btn-primary flex items-center gap-1.5 transition"
                      >
                        <Upload className="w-3.5 h-3.5" />
                        {b.importedCsvPath
                          ? t('2. 更换 CSV 文件', '2. Replace CSV')
                          : t('2. 添加导出的 CSV', '2. Attach CSV')}
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
          </>
        )}
      </section>

      {/* System Loaded Accounts */}
      <section className="bg-panel border border-line rounded-xl p-4 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-sm font-semibold text-ink flex items-center gap-2">
              <KeyRound className="w-4 h-4" />
              {t(
                `系统已加载的账号与网络凭据（共 ${systemAccounts.length} 项）`,
                `System Accounts & Credentials (${systemAccounts.length})`,
              )}
            </h2>
            <p className="text-xs text-sub mt-0.5">
              {t(
                '包含 Windows 凭据管理器、RDP 远程桌面、SMB 映射盘、Wi-Fi、SSH/Git/云 CLI 凭证。备份时将生成《系统账号迁移清单.md》。',
                'Includes Windows Credential Manager, RDP, mapped SMB drives, Wi-Fi, and SSH/Git/Cloud identities. A guide markdown file is exported with your vault.',
              )}
            </p>
          </div>
          <button
            onClick={onOpenCredWiz}
            className="px-3 py-1.5 rounded-lg text-xs btn-secondary flex items-center gap-1.5 transition"
          >
            <ExternalLink className="w-3.5 h-3.5" />
            {t('调起系统凭据备份向导 (credwiz)', 'Open credwiz Wizard')}
          </button>
        </div>

        <div className="max-h-72 overflow-y-auto border border-line rounded-lg bg-field">
          <table className="w-full text-xs text-left">
            <thead className="bg-header text-muted sticky top-0 border-b border-line">
              <tr>
                <th className="py-2 px-3">{t('类型', 'Type')}</th>
                <th className="py-2 px-3">{t('目标 / 主机 / SSID', 'Target / Host / SSID')}</th>
                <th className="py-2 px-3">{t('账号', 'User')}</th>
                <th className="py-2 px-3">{t('恢复方式', 'Restore Mode')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line">
              {systemAccounts.length === 0 ? (
                <tr>
                  <td colSpan={4} className="py-6 text-center text-muted">
                    {t('未检测到额外系统凭据', 'No system credentials detected')}
                  </td>
                </tr>
              ) : (
                systemAccounts.map((a, i) => {
                  const meta = kindMeta[a.kind] || {
                    label: a.kind,
                    icon: <KeyRound className="w-3.5 h-3.5 text-muted" />,
                  };
                  return (
                    <tr key={`${a.kind}-${a.target}-${i}`} className="hover:bg-chip">
                      <td className="py-2 px-3 whitespace-nowrap">
                        <span className="flex items-center gap-1.5 text-ink">
                          {meta.icon} {meta.label}
                        </span>
                      </td>
                      <td className="py-2 px-3 font-mono text-sub max-w-xs truncate" title={a.target}>
                        {a.target}
                      </td>
                      <td className="py-2 px-3 text-ink">{a.username || '—'}</td>
                      <td className="py-2 px-3 whitespace-nowrap">
                        {a.canAutoRestore ? (
                          <span className="px-2 py-0.5 rounded-full badge-enc text-[11px]">
                            {t('加密自动恢复', 'Auto (Encrypted)')}
                          </span>
                        ) : (
                          <span className="px-2 py-0.5 rounded-full bg-chip text-muted border border-line text-[11px]">
                            {t('清单对照 / credwiz', 'Reference / credwiz')}
                          </span>
                        )}
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
      </section>

      {/* Cross-drive Environment Variables & Programs */}
      <section className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        <div className="bg-panel border border-line rounded-xl p-4 space-y-2.5">
          <h3 className="text-sm font-semibold text-ink flex items-center gap-2">
            <Terminal className="w-4 h-4" />
            {t(
              `环境变量快照（${nonCEnvVars.length} 项指向非 C 盘）`,
              `Environment Variables (${nonCEnvVars.length} on non-C: drives)`,
            )}
          </h3>
          <p className="text-xs text-sub">
            {t(
              '重装 C 盘后一键写回用户环境变量，装在 D/E/F 盘的工具链无需重装。',
              'Restore User env vars after reinstalling Windows so toolchains on D:/E:/F: keep working.',
            )}
          </p>
          <div className="max-h-56 overflow-y-auto border border-line rounded-lg bg-field divide-y divide-line">
            {envVars.map((v, i) => (
              <div key={`${v.scope}-${v.name}-${i}`} className="px-3 py-2 text-xs flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <div className="flex items-center gap-1.5">
                    <span className="font-mono font-semibold text-ink">{v.name}</span>
                    <span className="text-[10px] px-1.5 rounded bg-chip text-muted border border-line">
                      {v.scope}
                    </span>
                    {v.pointsToNonCDrive && (
                      <span className="text-[10px] px-1.5 rounded badge-enc">
                        {t('非 C 盘', 'Non-C:')}
                      </span>
                    )}
                  </div>
                  <div className="text-muted font-mono truncate mt-0.5" title={v.value}>
                    {v.value}
                  </div>
                </div>
              </div>
            ))}
          </div>
        </div>

        <div className="bg-panel border border-line rounded-xl p-4 space-y-2.5">
          <h3 className="text-sm font-semibold text-ink flex items-center gap-2">
            <HardDrive className="w-4 h-4" />
            {t(
              `已安装程序清单（${installedApps.length} 款，非 C 盘 ${nonCApps.length} 款）`,
              `Installed Apps (${installedApps.length}, ${nonCApps.length} off C:)`,
            )}
          </h3>
          <p className="text-xs text-sub">
            {t(
              '备份时自动导出软件清单 JSON 与 winget 导出文件，重装后可对照补装。',
              'Saved as installed_apps.json and winget_packages.json for quick reinstall reference.',
            )}
          </p>
          <div className="max-h-56 overflow-y-auto border border-line rounded-lg bg-field divide-y divide-line">
            {installedApps.map((a, i) => (
              <div key={`${a.name}-${i}`} className="px-3 py-2 text-xs flex items-center justify-between gap-2">
                <div className="min-w-0">
                  <div className="text-ink truncate">{a.name}</div>
                  {a.installLocation && (
                    <div className="text-muted font-mono truncate text-[11px]">
                      {a.installLocation}
                    </div>
                  )}
                </div>
                <span className="text-[11px] text-muted shrink-0 tabular-nums">
                  {a.version || '—'}
                </span>
              </div>
            ))}
          </div>
        </div>
      </section>
    </div>
  );
};
