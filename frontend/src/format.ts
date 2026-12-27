import type { ItemCategory, Language, RecommendLevel } from './types';

export function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let val = bytes;
  let idx = 0;
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024;
    idx++;
  }
  return `${val >= 10 || idx === 0 ? val.toFixed(0) : val.toFixed(2)} ${units[idx]}`;
}

export function categoryLabel(cat: ItemCategory, lang: Language): string {
  const zh: Record<ItemCategory, string> = {
    browser: '浏览器',
    system_account: '账号与密钥',
    dev_config: 'AI/开发配置',
    user_data: '用户与聊天',
    appdata: 'AppData 配置',
    c_root_custom: 'C盘根目录自建',
    env_program: '环境与软件',
  };
  const en: Record<ItemCategory, string> = {
    browser: 'Browser',
    system_account: 'Accounts & Keys',
    dev_config: 'AI / Dev Config',
    user_data: 'User & Chat',
    appdata: 'AppData',
    c_root_custom: 'C:\\ Custom',
    env_program: 'Env & Apps',
  };
  return (lang === 'en' ? en : zh)[cat];
}

export function recommendMeta(rec: RecommendLevel, lang: Language): { label: string; cls: string } {
  const labels: Record<RecommendLevel, { zh: string; en: string }> = {
    must: { zh: '必选', en: 'Must' },
    recommended: { zh: '推荐', en: 'Recommended' },
    optional: { zh: '按需', en: 'Optional' },
    cache_skip: { zh: '缓存可跳过', en: 'Cache / Skip' },
  };
  return {
    label: labels[rec][lang],
    cls: `badge-${rec}`,
  };
}

export function passwordStrength(pwd: string, lang: Language): { score: number; label: string; color: string } {
  if (!pwd) return { score: 0, label: lang === 'en' ? 'Not set' : '未设置', color: 'bg-line' };
  let score = 0;
  if (pwd.length >= 6) score++;
  if (pwd.length >= 10) score++;
  if (/[A-Z]/.test(pwd) && /[a-z]/.test(pwd)) score++;
  if (/\d/.test(pwd)) score++;
  if (/[^A-Za-z0-9]/.test(pwd)) score++;
  if (score <= 2) {
    return {
      score: 1,
      label: lang === 'en' ? 'Weak (add length & symbols)' : '弱（建议增加长度与字符种类）',
      color: 'bg-rose-500',
    };
  }
  if (score <= 3) {
    return { score: 2, label: lang === 'en' ? 'Medium' : '中', color: 'bg-amber-500' };
  }
  return { score: 3, label: lang === 'en' ? 'Strong' : '强', color: 'bg-emerald-500' };
}
