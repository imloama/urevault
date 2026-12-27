import React, { createContext, useContext } from 'react';
import type { BackupItem, Language } from './types';

export interface I18nContextValue {
  lang: Language;
  t: (zh: string, en: string) => string;
}

const I18nContext = createContext<I18nContextValue>({
  lang: 'zh',
  t: (zh) => zh,
});

export const I18nProvider: React.FC<{ lang: Language; children: React.ReactNode }> = ({
  lang,
  children,
}) => {
  const t = (zh: string, en: string) => (lang === 'en' ? en : zh);
  return <I18nContext.Provider value={{ lang, t }}>{children}</I18nContext.Provider>;
};

export function useI18n() {
  return useContext(I18nContext);
}

/** Provides localized display text for scanner-generated Chinese metadata when switched to English. */
export function localizeItemText(
  item: BackupItem,
  lang: Language,
): { name: string; description: string; riskNote: string } {
  if (lang === 'zh') {
    return {
      name: item.name,
      description: item.description,
      riskNote: item.riskNote,
    };
  }

  let name = item.name;
  let description = item.description;
  let riskNote = item.riskNote;

  // Common exact name mappings
  const exactNames: Record<string, string> = {
    '已保存的 Wi-Fi 账号与密码': 'Saved Wi-Fi Profiles & Passwords',
    'SSH 密钥与主机配置 (.ssh)': 'SSH Keys & Config (.ssh)',
    'Git 全局配置 (.gitconfig)': 'Git Global Config (.gitconfig)',
    'Git 明文凭据 (.git-credentials)': 'Git Credentials (.git-credentials)',
    'AWS CLI 凭证 (.aws)': 'AWS CLI Credentials (.aws)',
    'Azure CLI 凭证 (.azure)': 'Azure CLI Credentials (.azure)',
    'Kubernetes 配置 (.kube)': 'Kubernetes Config (.kube)',
    'Docker 配置 (.docker)': 'Docker Config (.docker)',
    'npm 配置与 Token (.npmrc)': 'npm Config & Tokens (.npmrc)',
    'PyPI 发布凭证 (.pypirc)': 'PyPI Credentials (.pypirc)',
    'GPG 密钥环 (.gnupg)': 'GPG Keyring (.gnupg)',
    'GitHub CLI 凭证 (gh)': 'GitHub CLI Credentials (gh)',
    '桌面 (Desktop)': 'Desktop',
    '文档 (Documents)': 'Documents',
    '下载 (Downloads)': 'Downloads',
    '图片 (Pictures)': 'Pictures',
    '视频 (Videos)': 'Videos',
    '微信聊天记录 (WeChat Files)': 'WeChat Files',
    '新版微信聊天记录 (xwechat_files)': 'WeChat Files (xwechat_files)',
    'QQ 聊天记录 (Tencent Files)': 'QQ Files (Tencent Files)',
    'VS Code 用户配置 (settings/keybindings/snippets)': 'VS Code User Settings',
    'Cursor 编辑器配置': 'Cursor Editor Settings',
    'JetBrains IDE 配置': 'JetBrains IDE Config',
    'DBeaver 数据库连接配置': 'DBeaver Connections & Workspace',
    'Postman 接口集合与配置': 'Postman Local Data',
    'Apifox 本地数据': 'Apifox Local Data',
    'Sublime Text 配置': 'Sublime Text Config',
    'Obsidian 应用配置': 'Obsidian App Config',
    'Typora 配置与主题': 'Typora Config & Themes',
    'Termius SSH 客户端数据': 'Termius SSH Data',
    'WindTerm 终端配置': 'WindTerm Sessions',
    'MobaXterm 会话配置': 'MobaXterm Sessions',
    'FileZilla 站点配置': 'FileZilla Site Manager',
    '开机自启项 (Startup)': 'Startup Shortcuts',
    'Windows Terminal 配置 (settings.json)': 'Windows Terminal (settings.json)',
    'Navicat 数据库连接注册表配置': 'Navicat Registry Connections',
  };
  if (exactNames[name]) {
    name = exactNames[name];
  }

  // Category-level crisp English fallback descriptions when source string contains CJK
  const hasCJK = (s: string) => /[\u4e00-\u9fff]/.test(s);
  if (hasCJK(description)) {
    if (item.id === 'wifi-profiles') {
      description = `Exports ${item.fileCount} saved Wi-Fi profiles, encrypted with AES-256-GCM; temporary clear XMLs are shredded immediately.`;
    } else if (item.id === 'registry-navicat') {
      description = 'Detected Navicat connection registry entries; exported as an encrypted .reg file.';
    } else if (item.category === 'browser') {
      if (item.name.toLowerCase().includes('firefox')) {
        description = 'Firefox profile preserves bookmarks, history, extensions, and most logins across reinstalls.';
      } else {
        description = 'Preserves bookmarks, history, extensions, and settings (caches skipped by default).';
      }
    } else if (item.category === 'c_root_custom') {
      description = 'Custom folder located at the root of C:. Review and select before formatting.';
    } else if (item.category === 'dev_config') {
      if (item.recommend === 'cache_skip') {
        description = 'Mostly package manager cache or temporary files that can be safely regenerated.';
      } else if (item.recommend === 'recommended') {
        description = 'AI assistant, editor, or CLI configuration directory (rules, plugins, or login state).';
      } else {
        description = 'Hidden configuration or SDK directory in your user profile.';
      }
    } else if (item.category === 'system_account') {
      description = 'Developer, SSH, cloud CLI, or system identity configuration.';
    } else if (item.category === 'user_data') {
      description = 'Personal files or local chat history folder under your Windows user profile.';
    } else if (item.category === 'appdata') {
      description = 'Application configuration stored inside AppData.';
    }
  }

  if (hasCJK(riskNote)) {
    if (item.category === 'browser' && !item.name.toLowerCase().includes('firefox')) {
      riskNote = 'Browser DPAPI-encrypted passwords/cookies break after reinstall. Export CSV in Accounts & Credentials to encrypt with your master password.';
    } else if (item.category === 'browser') {
      riskNote = 'Close Firefox before backing up, and consider exporting a CSV copy for safety.';
    } else if (item.id === 'wifi-profiles') {
      riskNote = 'Contains wireless network keys; master password encryption is mandatory.';
    } else if (item.category === 'c_root_custom') {
      if (item.tags.includes('数据库')) {
        riskNote = 'Possible database folder. If a DB service is running, also export via mysqldump / pg_dump.';
      } else {
        riskNote = 'Not a native Windows directory. Formatting C: will permanently erase it.';
      }
    } else if (item.encrypt) {
      riskNote = 'May contain private keys, tokens, or connection credentials. Master password encryption is enabled.';
    } else if (item.tags.includes('聊天记录')) {
      riskNote = 'Double-check in WeChat/QQ Settings → File Management if your actual storage path is on another drive.';
    } else {
      riskNote = '';
    }
  }

  return { name, description, riskNote };
}
