import React, { useMemo, useState } from 'react';
import {
  AlertTriangle,
  CheckSquare,
  FolderOpen,
  Lock,
  Search,
  Sparkles,
  Square,
  Trash2,
  Unlock,
} from 'lucide-react';
import type { BackupItem, ItemCategory } from '../types';
import { categoryLabel, formatBytes, recommendMeta } from '../format';
import { localizeItemText, useI18n } from '../i18n';

interface ScanTabProps {
  items: BackupItem[];
  onToggleSelect: (id: string) => void;
  onToggleEncrypt: (id: string) => void;
  onToggleSkipCaches: (id: string) => void;
  onBatchAction: (action: 'skip_all_caches' | 'encrypt_sensitive' | 'select_recommended' | 'clear_all') => void;
  onOpenPath: (path: string) => void;
}

type FilterKey = 'all' | 'must' | 'selected' | ItemCategory;

export const ScanTab: React.FC<ScanTabProps> = ({
  items,
  onToggleSelect,
  onToggleEncrypt,
  onToggleSkipCaches,
  onBatchAction,
  onOpenPath,
}) => {
  const { lang, t } = useI18n();
  const [filter, setFilter] = useState<FilterKey>('all');
  const [query, setQuery] = useState('');

  const filters: { key: FilterKey; label: string }[] = [
    { key: 'all', label: t('全部', 'All') },
    { key: 'must', label: t('必选', 'Must') },
    { key: 'selected', label: t('已勾选', 'Selected') },
    { key: 'browser', label: categoryLabel('browser', lang) },
    { key: 'system_account', label: categoryLabel('system_account', lang) },
    { key: 'dev_config', label: categoryLabel('dev_config', lang) },
    { key: 'user_data', label: categoryLabel('user_data', lang) },
    { key: 'appdata', label: categoryLabel('appdata', lang) },
    { key: 'c_root_custom', label: categoryLabel('c_root_custom', lang) },
  ];

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return items.filter((it) => {
      if (filter === 'must' && it.recommend !== 'must') return false;
      if (filter === 'selected' && !it.selected) return false;
      if (
        filter !== 'all' &&
        filter !== 'must' &&
        filter !== 'selected' &&
        it.category !== filter
      ) {
        return false;
      }
      if (!q) return true;
      const loc = localizeItemText(it, lang);
      return (
        loc.name.toLowerCase().includes(q) ||
        it.name.toLowerCase().includes(q) ||
        it.logicalPath.toLowerCase().includes(q) ||
        loc.description.toLowerCase().includes(q) ||
        it.tags.some((tg) => tg.toLowerCase().includes(q))
      );
    });
  }, [items, filter, query, lang]);

  return (
    <div className="flex flex-col h-full gap-3">
      {/* Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-2 bg-panel border border-line rounded-xl p-3">
        <div className="flex flex-wrap items-center gap-1.5">
          {filters.map((f) => {
            const active = filter === f.key;
            return (
              <button
                key={f.key}
                onClick={() => setFilter(f.key)}
                className={`px-2.5 py-1 rounded-lg text-xs font-medium transition ${
                  active ? 'btn-primary' : 'bg-chip text-sub border border-line hover:text-ink'
                }`}
              >
                {f.label}
              </button>
            );
          })}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div className="relative">
            <Search className="w-3.5 h-3.5 text-muted absolute left-2.5 top-1/2 -translate-y-1/2" />
            <input
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder={t('搜索目录、软件或路径...', 'Search folder, app, or path...')}
              className="pl-8 pr-3 py-1.5 w-52 bg-field border border-line rounded-lg text-xs text-ink placeholder:text-muted focus:outline-none focus:border-strong"
            />
          </div>
          <button
            onClick={() => onBatchAction('select_recommended')}
            className="px-2.5 py-1.5 rounded-lg text-xs btn-secondary transition"
          >
            {t('勾选必选+推荐', 'Select Recommended')}
          </button>
          <button
            onClick={() => onBatchAction('skip_all_caches')}
            className="px-2.5 py-1.5 rounded-lg text-xs btn-secondary flex items-center gap-1 transition"
          >
            <Trash2 className="w-3 h-3" /> {t('剔除缓存', 'Skip Caches')}
          </button>
          <button
            onClick={() => onBatchAction('encrypt_sensitive')}
            className="px-2.5 py-1.5 rounded-lg text-xs badge-enc flex items-center gap-1 transition"
          >
            <Lock className="w-3 h-3" /> {t('敏感全加密', 'Encrypt Sensitive')}
          </button>
          <button
            onClick={() => onBatchAction('clear_all')}
            className="px-2 py-1.5 rounded-lg text-xs btn-secondary text-muted transition"
          >
            {t('清空', 'Clear')}
          </button>
        </div>
      </div>

      {/* Item List */}
      <div className="flex-1 overflow-y-auto space-y-2 pr-1">
        {filtered.length === 0 ? (
          <div className="text-center text-muted py-16 text-sm">
            {t('没有匹配的备份项', 'No matching items')}
          </div>
        ) : (
          filtered.map((it) => {
            const rec = recommendMeta(it.recommend, lang);
            const loc = localizeItemText(it, lang);
            const effectiveSize = it.skipCaches ? it.cleanBytes : it.totalBytes;
            return (
              <div
                key={it.id}
                className={`rounded-xl border p-3.5 transition ${
                  it.selected
                    ? 'bg-card border-strong'
                    : 'bg-panel border-line hover:border-strong'
                }`}
              >
                <div className="flex items-start justify-between gap-3">
                  <div className="flex items-start gap-3 min-w-0 flex-1">
                    <button
                      onClick={() => onToggleSelect(it.id)}
                      className="mt-0.5 text-ink shrink-0"
                    >
                      {it.selected ? (
                        <CheckSquare className="w-5 h-5" />
                      ) : (
                        <Square className="w-5 h-5 text-muted" />
                      )}
                    </button>

                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-semibold text-sm text-ink truncate">{loc.name}</span>
                        <span className={`text-[11px] px-2 py-0.5 rounded-full ${rec.cls}`}>
                          {rec.label}
                        </span>
                        <span className="text-[11px] px-2 py-0.5 rounded-full bg-chip text-sub border border-line">
                          {categoryLabel(it.category, lang)}
                        </span>
                        {it.encrypt && (
                          <span className="text-[11px] px-2 py-0.5 rounded-full badge-enc flex items-center gap-1">
                            <Lock className="w-3 h-3" /> {t('主密码加密', 'Encrypted')}
                          </span>
                        )}
                      </div>

                      <div className="text-xs text-muted font-mono mt-1 truncate">
                        {it.logicalPath}
                      </div>

                      <p className="text-xs text-sub mt-1.5 leading-relaxed">{loc.description}</p>

                      {it.aiRationale && (
                        <div className="mt-2 flex items-start gap-1.5 text-xs alert-ai rounded-lg px-2.5 py-1.5">
                          <Sparkles className="w-3.5 h-3.5 shrink-0 mt-0.5" />
                          <span>
                            {t('AI 分析：', 'AI: ')}
                            {it.aiRationale}
                          </span>
                        </div>
                      )}

                      {loc.riskNote && (
                        <div className="mt-2 flex items-start gap-1.5 text-xs alert-warn rounded-lg px-2.5 py-1.5">
                          <AlertTriangle className="w-3.5 h-3.5 shrink-0 mt-0.5" />
                          <span>{loc.riskNote}</span>
                        </div>
                      )}
                    </div>
                  </div>

                  {/* Right controls */}
                  <div className="flex flex-col items-end gap-2 shrink-0 min-w-[165px]">
                    <div className="text-right">
                      <div className="text-sm font-semibold text-ink tabular-nums">
                        {it.sizeApproximate ? '≈ ' : ''}
                        {formatBytes(effectiveSize)}
                      </div>
                      {it.cacheBytes > 0 && (
                        <div className="text-[11px] text-ok tabular-nums">
                          {it.skipCaches
                            ? t(
                                `已剔除缓存 ${formatBytes(it.cacheBytes)}`,
                                `Skipped ${formatBytes(it.cacheBytes)} cache`,
                              )
                            : t(
                                `含缓存 ${formatBytes(it.cacheBytes)}`,
                                `Includes ${formatBytes(it.cacheBytes)} cache`,
                              )}
                        </div>
                      )}
                      <div className="text-[11px] text-muted tabular-nums">
                        {it.fileCount} {t('个文件', 'files')}
                      </div>
                    </div>

                    <div className="flex items-center gap-1.5">
                      {it.cacheBytes > 0 && !it.isVirtual && (
                        <button
                          onClick={() => onToggleSkipCaches(it.id)}
                          className={`text-[11px] px-2 py-1 rounded-md transition ${
                            it.skipCaches ? 'badge-enc' : 'btn-secondary'
                          }`}
                        >
                          {it.skipCaches ? t('去缓存 ✓', 'No Cache ✓') : t('含缓存', 'With Cache')}
                        </button>
                      )}

                      <button
                        onClick={() => onToggleEncrypt(it.id)}
                        className={`text-[11px] px-2 py-1 rounded-md flex items-center gap-1 transition ${
                          it.encrypt ? 'badge-enc' : 'btn-secondary'
                        }`}
                      >
                        {it.encrypt ? (
                          <>
                            <Lock className="w-3 h-3" /> {t('加密', 'Enc')}
                          </>
                        ) : (
                          <>
                            <Unlock className="w-3 h-3" /> {t('明文', 'Plain')}
                          </>
                        )}
                      </button>

                      {!it.isVirtual && (
                        <button
                          onClick={() => onOpenPath(it.sourcePath)}
                          className="p-1 rounded-md btn-secondary"
                          title={t('在资源管理器中打开', 'Open in Explorer')}
                        >
                          <FolderOpen className="w-3.5 h-3.5" />
                        </button>
                      )}
                    </div>
                  </div>
                </div>
              </div>
            );
          })
        )}
      </div>
    </div>
  );
};
