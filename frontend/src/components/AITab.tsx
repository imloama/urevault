import React, { useMemo, useRef, useState } from 'react';
import {
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  ClipboardCopy,
  Loader2,
  Lock,
  MessageSquare,
  Plus,
  Send,
  Sparkles,
  Trash2,
  Wand2,
} from 'lucide-react';
import { api } from '../api';
import { recommendMeta } from '../format';
import { localizeItemText, useI18n } from '../i18n';
import type {
  AIAnalysisItem,
  AIChatMessage,
  AIChatSession,
  AIConfig,
  BackupItem,
} from '../types';

interface AITabProps {
  items: BackupItem[];
  config: AIConfig;
  sessions: AIChatSession[];
  activeSessionId: string;
  onChangeConfig: (cfg: AIConfig) => void;
  onChangeSessions: (sessions: AIChatSession[], nextActiveId?: string) => void;
  onApplyAIResults: (results: AIAnalysisItem[]) => void;
}

function makeID(prefix: string): string {
  return `${prefix}-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
}

export const AITab: React.FC<AITabProps> = ({
  items,
  config,
  sessions,
  activeSessionId,
  onChangeConfig,
  onChangeSessions,
  onApplyAIResults,
}) => {
  const { lang, t } = useI18n();
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [followUp, setFollowUp] = useState('');
  const [copied, setCopied] = useState(false);
  const [configOpen, setConfigOpen] = useState(true);
  const [appliedMsgID, setAppliedMsgID] = useState('');
  const scrollEndRef = useRef<HTMLDivElement | null>(null);

  const activeSession = useMemo(
    () => sessions.find((s) => s.id === activeSessionId) || null,
    [sessions, activeSessionId],
  );

  const uncertainItems = useMemo(
    () =>
      items.filter(
        (i) =>
          i.recommend === 'optional' ||
          i.category === 'c_root_custom' ||
          i.category === 'dev_config',
      ),
    [items],
  );
  const targetItems = config.scope === 'uncertain' ? uncertainItems : items;

  const ensureSession = (overrideMode?: 'online' | 'offline'): AIChatSession => {
    if (activeSession) return activeSession;
    const now = new Date().toISOString();
    const s: AIChatSession = {
      id: makeID('sess'),
      title: t(
        `目录分析 ${new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}`,
        `Audit ${new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}`,
      ),
      createdAt: now,
      updatedAt: now,
      scope: config.scope,
      mode: overrideMode || config.mode,
      itemCount: targetItems.length,
      messages: [],
    };
    return s;
  };

  const upsertSession = (updated: AIChatSession) => {
    const exists = sessions.some((s) => s.id === updated.id);
    const next = exists
      ? sessions.map((s) => (s.id === updated.id ? updated : s))
      : [updated, ...sessions];
    // Move updated session to top for clarity
    const sorted = [updated, ...next.filter((s) => s.id !== updated.id)];
    onChangeSessions(sorted, updated.id);
  };

  const handleNewChat = () => {
    setError('');
    setFollowUp('');
    setAppliedMsgID('');
    const now = new Date().toISOString();
    const s: AIChatSession = {
      id: makeID('sess'),
      title: t(
        `新对话 ${new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}`,
        `New Chat ${new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}`,
      ),
      createdAt: now,
      updatedAt: now,
      scope: config.scope,
      mode: config.mode,
      itemCount: targetItems.length,
      messages: [],
    };
    onChangeSessions([s, ...sessions], s.id);
    setConfigOpen(true);
  };

  const handleDeleteSession = (id: string, e: React.MouseEvent) => {
    e.stopPropagation();
    const remaining = sessions.filter((s) => s.id !== id);
    const nextActive = activeSessionId === id ? remaining[0]?.id || '' : activeSessionId;
    onChangeSessions(remaining, nextActive);
  };

  const handleRunInitialAudit = async () => {
    setError('');
    setAppliedMsgID('');
    setLoading(true);
    const baseSession = ensureSession('online');
    const now = new Date().toISOString();
    const scopeLabel =
      config.scope === 'uncertain'
        ? t(`待判断目录（${targetItems.length} 项）`, `Uncertain items (${targetItems.length})`)
        : t(`全部扫描项（${targetItems.length} 项）`, `All items (${targetItems.length})`);

    const userMsg: AIChatMessage = {
      id: makeID('msg'),
      role: 'user',
      content: t(`分析范围：${scopeLabel}`, `Run audit on: ${scopeLabel}`),
      timestamp: now,
    };
    const pendingSession: AIChatSession = {
      ...baseSession,
      title:
        baseSession.messages.length === 0
          ? t(
              `${config.scope === 'uncertain' ? '待判断' : '全量'}分析 (${targetItems.length}项)`,
              `${config.scope === 'uncertain' ? 'Uncertain' : 'Full'} audit (${targetItems.length})`,
            )
          : baseSession.title,
      updatedAt: now,
      scope: config.scope,
      mode: 'online',
      itemCount: targetItems.length,
      messages: [...baseSession.messages, userMsg],
    };
    upsertSession(pendingSession);

    try {
      const resp = await api.chatWithAI({
        config,
        language: lang,
        items: targetItems,
        history: pendingSession.messages,
        userMessage: userMsg.content,
        isInitial: true,
      });
      const assistantMsg: AIChatMessage = {
        id: makeID('msg'),
        role: 'assistant',
        content: resp.reply,
        timestamp: new Date().toISOString(),
        recommendations: resp.recommendations,
      };
      upsertSession({
        ...pendingSession,
        updatedAt: assistantMsg.timestamp,
        messages: [...pendingSession.messages, assistantMsg],
        latestRecommendations: resp.recommendations?.length
          ? resp.recommendations
          : pendingSession.latestRecommendations,
      });
      setConfigOpen(false);
      setTimeout(() => scrollEndRef.current?.scrollIntoView({ behavior: 'smooth' }), 50);
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setLoading(false);
    }
  };

  const handleSendFollowUp = async () => {
    const text = followUp.trim();
    if (!text || loading) return;
    setError('');
    setFollowUp('');
    setLoading(true);

    const baseSession = ensureSession('online');
    const now = new Date().toISOString();
    const userMsg: AIChatMessage = {
      id: makeID('msg'),
      role: 'user',
      content: text,
      timestamp: now,
    };
    const nextHistory = [...baseSession.messages];
    const pendingSession: AIChatSession = {
      ...baseSession,
      title: baseSession.messages.length === 0 ? text.slice(0, 22) : baseSession.title,
      updatedAt: now,
      mode: 'online',
      itemCount: targetItems.length,
      messages: [...baseSession.messages, userMsg],
    };
    upsertSession(pendingSession);

    try {
      const resp = await api.chatWithAI({
        config,
        language: lang,
        items: targetItems,
        history: nextHistory,
        userMessage: text,
        isInitial: false,
      });
      const assistantMsg: AIChatMessage = {
        id: makeID('msg'),
        role: 'assistant',
        content: resp.reply,
        timestamp: new Date().toISOString(),
        recommendations: resp.recommendations,
      };
      upsertSession({
        ...pendingSession,
        updatedAt: assistantMsg.timestamp,
        messages: [...pendingSession.messages, assistantMsg],
        latestRecommendations: resp.recommendations?.length
          ? resp.recommendations
          : pendingSession.latestRecommendations,
      });
      setTimeout(() => scrollEndRef.current?.scrollIntoView({ behavior: 'smooth' }), 50);
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setLoading(false);
    }
  };

  const handleBuildOffline = async () => {
    setError('');
    try {
      const prompt = await api.generateOfflineAIPrompt(targetItems, lang);
      const base = ensureSession('offline');
      upsertSession({
        ...base,
        mode: 'offline',
        scope: config.scope,
        itemCount: targetItems.length,
        updatedAt: new Date().toISOString(),
        offlinePrompt: prompt,
      });
    } catch (e: any) {
      setError(e?.message || String(e));
    }
  };

  const handleCopyPrompt = async () => {
    const p = activeSession?.offlinePrompt || '';
    if (!p) return;
    await navigator.clipboard.writeText(p);
    setCopied(true);
    setTimeout(() => setCopied(false), 1800);
  };

  const handleParseOffline = async () => {
    const raw = activeSession?.offlineReply || '';
    if (!raw.trim()) return;
    setError('');
    try {
      const parsed = await api.parseOfflineAIResponse(raw);
      const base = ensureSession('offline');
      const assistantMsg: AIChatMessage = {
        id: makeID('msg'),
        role: 'assistant',
        content: t(
          `已解析离线 JSON，共 ${parsed.length} 条建议。`,
          `Parsed offline JSON with ${parsed.length} recommendations.`,
        ),
        timestamp: new Date().toISOString(),
        recommendations: parsed,
      };
      upsertSession({
        ...base,
        mode: 'offline',
        updatedAt: assistantMsg.timestamp,
        messages: [...base.messages, assistantMsg],
        latestRecommendations: parsed,
      });
    } catch (e: any) {
      setError(e?.message || String(e));
    }
  };

  const handleApply = (recs: AIAnalysisItem[], msgID: string) => {
    onApplyAIResults(recs);
    setAppliedMsgID(msgID);
  };

  return (
    <div className="h-full flex gap-3 min-h-0">
      {/* Left History Sidebar */}
      <div className="w-60 shrink-0 bg-panel border border-line rounded-xl p-3 flex flex-col gap-2.5 min-h-0">
        <button
          onClick={handleNewChat}
          className="w-full px-3 py-2 rounded-lg text-xs font-semibold btn-primary flex items-center justify-center gap-1.5 transition"
        >
          <Plus className="w-3.5 h-3.5" />
          {t('新建对话', 'New Chat')}
        </button>

        <div className="text-[11px] text-muted px-1 pt-1">
          {t(`历史会话 (${sessions.length})`, `History (${sessions.length})`)}
        </div>

        <div className="flex-1 overflow-y-auto space-y-1.5 pr-0.5">
          {sessions.length === 0 ? (
            <div className="text-[11px] text-muted px-2 py-6 text-center leading-relaxed">
              {t(
                '暂无历史对话，点击上方按钮或直接开始分析。',
                'No saved conversations yet. Start an audit or chat on the right.',
              )}
            </div>
          ) : (
            sessions.map((s) => {
              const active = s.id === activeSessionId;
              return (
                <div
                  key={s.id}
                  onClick={() => {
                    onChangeSessions(sessions, s.id);
                    setError('');
                  }}
                  className={`group cursor-pointer rounded-lg border px-2.5 py-2 text-xs transition ${
                    active
                      ? 'bg-card border-strong text-ink'
                      : 'bg-transparent border-transparent text-sub hover:bg-chip hover:text-ink'
                  }`}
                >
                  <div className="flex items-start justify-between gap-1.5">
                    <div className="flex items-center gap-1.5 min-w-0">
                      <MessageSquare className="w-3.5 h-3.5 shrink-0 text-muted" />
                      <span className="truncate font-medium">{s.title}</span>
                    </div>
                    <button
                      onClick={(e) => handleDeleteSession(s.id, e)}
                      className="opacity-0 group-hover:opacity-100 text-muted hover:text-danger shrink-0 p-0.5 transition"
                      title={t('删除此会话', 'Delete session')}
                    >
                      <Trash2 className="w-3 h-3" />
                    </button>
                  </div>
                  <div className="flex items-center justify-between text-[10px] text-muted mt-1 tabular-nums">
                    <span>{new Date(s.updatedAt).toLocaleString([], { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })}</span>
                    <span>{s.messages.length} {t('条', 'msgs')}</span>
                  </div>
                </div>
              );
            })
          )}
        </div>
      </div>

      {/* Right Workspace */}
      <div className="flex-1 min-w-0 flex flex-col gap-3 min-h-0">
        {/* Persistent Config Card */}
        <div className="bg-panel border border-line rounded-xl p-3.5 shrink-0">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <button
              onClick={() => setConfigOpen((v) => !v)}
              className="flex items-center gap-2 text-sm font-semibold text-ink"
            >
              <Sparkles className="w-4 h-4" />
              <span>{t('AI 配置与分析范围（自动记忆）', 'AI Config & Scope (Saved Locally)')}</span>
              {configOpen ? (
                <ChevronUp className="w-4 h-4 text-muted" />
              ) : (
                <ChevronDown className="w-4 h-4 text-muted" />
              )}
            </button>

            <div className="flex bg-field p-1 rounded-lg border border-line text-xs">
              <button
                onClick={() => onChangeConfig({ ...config, mode: 'online' })}
                className={`px-3 py-1 rounded-md transition ${
                  config.mode === 'online' ? 'btn-primary font-medium' : 'text-sub hover:text-ink'
                }`}
              >
                {t('在线对话 / API', 'Online API')}
              </button>
              <button
                onClick={() => onChangeConfig({ ...config, mode: 'offline' })}
                className={`px-3 py-1 rounded-md transition ${
                  config.mode === 'offline' ? 'btn-primary font-medium' : 'text-sub hover:text-ink'
                }`}
              >
                {t('离线导入 / 导出', 'Offline JSON')}
              </button>
            </div>
          </div>

          {configOpen && (
            <div className="mt-3 space-y-3">
              <div className="flex flex-wrap items-center gap-4 text-xs">
                <span className="text-muted">{t('分析范围：', 'Scope:')}</span>
                <label className="flex items-center gap-1.5 cursor-pointer text-ink">
                  <input
                    type="radio"
                    checked={config.scope === 'uncertain'}
                    onChange={() => onChangeConfig({ ...config, scope: 'uncertain' })}
                    className="accent-current"
                  />
                  {t(
                    `待判断目录（${uncertainItems.length} 项）`,
                    `Uncertain items (${uncertainItems.length})`,
                  )}
                </label>
                <label className="flex items-center gap-1.5 cursor-pointer text-ink">
                  <input
                    type="radio"
                    checked={config.scope === 'all'}
                    onChange={() => onChangeConfig({ ...config, scope: 'all' })}
                    className="accent-current"
                  />
                  {t(`全部扫描项（${items.length} 项）`, `All items (${items.length})`)}
                </label>
              </div>

              {config.mode === 'online' ? (
                <div className="space-y-2.5">
                  <div className="grid grid-cols-1 md:grid-cols-3 gap-2.5">
                    <div>
                      <label className="block text-[11px] text-muted mb-1">
                        {t('API Base URL（OpenAI 兼容）', 'API Base URL (OpenAI Compatible)')}
                      </label>
                      <input
                        value={config.baseUrl}
                        onChange={(e) => onChangeConfig({ ...config, baseUrl: e.target.value })}
                        placeholder="https://api.openai.com/v1"
                        className="w-full px-3 py-1.5 bg-field border border-line rounded-lg text-xs text-ink focus:outline-none focus:border-strong"
                      />
                    </div>
                    <div>
                      <label className="block text-[11px] text-muted mb-1">
                        {t('模型名称', 'Model')}
                      </label>
                      <input
                        value={config.model}
                        onChange={(e) => onChangeConfig({ ...config, model: e.target.value })}
                        placeholder="gpt-4o-mini / deepseek-chat"
                        className="w-full px-3 py-1.5 bg-field border border-line rounded-lg text-xs text-ink focus:outline-none focus:border-strong"
                      />
                    </div>
                    <div>
                      <label className="block text-[11px] text-muted mb-1">API Key</label>
                      <input
                        type="password"
                        value={config.apiKey}
                        onChange={(e) => onChangeConfig({ ...config, apiKey: e.target.value })}
                        placeholder="sk-..."
                        className="w-full px-3 py-1.5 bg-field border border-line rounded-lg text-xs text-ink focus:outline-none focus:border-strong"
                      />
                    </div>
                  </div>

                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <label className="flex items-center gap-2 text-xs text-sub cursor-pointer">
                      <input
                        type="checkbox"
                        checked={config.rememberApiKey}
                        onChange={(e) =>
                          onChangeConfig({ ...config, rememberApiKey: e.target.checked })
                        }
                        className="accent-current"
                      />
                      <Lock className="w-3.5 h-3.5 text-ok" />
                      {t(
                        '记住 API Key（使用 Windows DPAPI 本地加密保存）',
                        'Remember API Key (encrypted locally with Windows DPAPI)',
                      )}
                    </label>

                    <button
                      onClick={handleRunInitialAudit}
                      disabled={loading || targetItems.length === 0}
                      className="px-4 py-1.5 rounded-lg text-xs font-semibold btn-primary disabled:opacity-50 flex items-center gap-1.5 transition"
                    >
                      {loading ? (
                        <Loader2 className="w-3.5 h-3.5 animate-spin" />
                      ) : (
                        <Wand2 className="w-3.5 h-3.5" />
                      )}
                      {loading
                        ? t('正在分析...', 'Analyzing...')
                        : t(
                            `一键智能分析目录（${targetItems.length} 项）`,
                            `Run Directory Audit (${targetItems.length})`,
                          )}
                    </button>
                  </div>
                </div>
              ) : (
                <div className="grid grid-cols-1 lg:grid-cols-2 gap-3">
                  <div className="space-y-1.5">
                    <div className="flex items-center justify-between text-xs">
                      <span className="text-sub font-medium">
                        {t('1. 生成脱敏提示词', '1. Generate desensitized prompt')}
                      </span>
                      <div className="flex gap-1.5">
                        <button
                          onClick={handleBuildOffline}
                          className="px-2.5 py-1 rounded-md btn-secondary"
                        >
                          {t('生成', 'Generate')}
                        </button>
                        {activeSession?.offlinePrompt && (
                          <button
                            onClick={handleCopyPrompt}
                            className="px-2.5 py-1 rounded-md btn-primary flex items-center gap-1"
                          >
                            <ClipboardCopy className="w-3 h-3" />
                            {copied ? t('已复制', 'Copied') : t('复制', 'Copy')}
                          </button>
                        )}
                      </div>
                    </div>
                    <textarea
                      readOnly
                      value={activeSession?.offlinePrompt || ''}
                      placeholder={t(
                        '点击「生成」，复制到任意 AI 对话中获取 JSON...',
                        'Click "Generate" and paste into any AI assistant...',
                      )}
                      className="w-full h-32 p-2.5 bg-field border border-line rounded-lg text-xs font-mono text-ink focus:outline-none"
                    />
                  </div>
                  <div className="space-y-1.5">
                    <div className="flex items-center justify-between text-xs">
                      <span className="text-sub font-medium">
                        {t('2. 粘贴 AI 返回的 JSON 数组', '2. Paste JSON array reply')}
                      </span>
                      <button
                        onClick={handleParseOffline}
                        disabled={!activeSession?.offlineReply?.trim()}
                        className="px-2.5 py-1 rounded-md btn-primary disabled:opacity-50"
                      >
                        {t('解析并保存', 'Parse & Save')}
                      </button>
                    </div>
                    <textarea
                      value={activeSession?.offlineReply || ''}
                      onChange={(e) => {
                        const base = ensureSession('offline');
                        upsertSession({
                          ...base,
                          mode: 'offline',
                          updatedAt: new Date().toISOString(),
                          offlineReply: e.target.value,
                        });
                      }}
                      placeholder='[{"id":"...","software_name":"...","recommend":"recommended","encrypt_suggested":false,"rationale":"..."}]'
                      className="w-full h-32 p-2.5 bg-field border border-line rounded-lg text-xs font-mono text-ink focus:outline-none focus:border-strong"
                    />
                  </div>
                </div>
              )}
            </div>
          )}

          {error && <div className="mt-2.5 text-xs alert-err rounded-lg px-3 py-2">{error}</div>}
        </div>

        {/* Multi-turn Conversation Stream */}
        <div className="flex-1 min-h-0 bg-panel border border-line rounded-xl flex flex-col overflow-hidden">
          <div className="flex-1 overflow-y-auto p-4 space-y-4">
            {!activeSession || activeSession.messages.length === 0 ? (
              <div className="h-full flex flex-col items-center justify-center text-center gap-2 text-muted px-6">
                <Sparkles className="w-7 h-7 opacity-40" />
                <div className="text-sm font-medium text-sub">
                  {t(
                    '所有配置与对话记录都会自动保存，切换目录或重启后仍可随时回看',
                    'Config and conversations persist automatically across tabs and restarts',
                  )}
                </div>
                <div className="text-xs max-w-md">
                  {t(
                    '仅发送目录名、占位路径（不含真实用户名）、体积与前 8 个子项名，绝不读取任何文件内容。',
                    'Only directory names, tokenized paths, sizes, and top 8 child names are sent. File contents are never read.',
                  )}
                </div>
              </div>
            ) : (
              activeSession.messages.map((m) => (
                <div
                  key={m.id}
                  className={`flex flex-col ${m.role === 'user' ? 'items-end' : 'items-start'}`}
                >
                  <div
                    className={`max-w-[90%] rounded-xl px-3.5 py-2.5 text-xs leading-relaxed whitespace-pre-wrap ${
                      m.role === 'user'
                        ? 'btn-primary'
                        : 'bg-card border border-line text-ink'
                    }`}
                  >
                    {m.content}
                  </div>
                  <div className="text-[10px] text-muted mt-1 px-1 tabular-nums">
                    {m.role === 'user' ? t('我', 'You') : 'AI'} ·{' '}
                    {new Date(m.timestamp).toLocaleTimeString([], {
                      hour: '2-digit',
                      minute: '2-digit',
                    })}
                  </div>

                  {m.recommendations && m.recommendations.length > 0 && (
                    <div className="mt-2 w-full bg-card border border-line rounded-xl p-3 space-y-2.5">
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <span className="text-xs font-semibold text-ink">
                          {t(
                            `结构化备份建议（${m.recommendations.length} 条）`,
                            `Actionable Recommendations (${m.recommendations.length})`,
                          )}
                        </span>
                        <button
                          onClick={() => handleApply(m.recommendations!, m.id)}
                          className="px-3 py-1 rounded-lg text-xs font-medium btn-primary flex items-center gap-1.5 transition"
                        >
                          <CheckCircle2 className="w-3.5 h-3.5" />
                          {appliedMsgID === m.id
                            ? t('已应用', 'Applied')
                            : t('应用此推荐方案', 'Apply Recommendations')}
                        </button>
                      </div>
                      <div className="space-y-1.5 max-h-64 overflow-y-auto pr-1">
                        {m.recommendations.map((r) => {
                          const rec = recommendMeta(r.recommend, lang);
                          const orig = items.find((i) => i.id === r.id);
                          const displayName = orig
                            ? localizeItemText(orig, lang).name
                            : r.id;
                          return (
                            <div
                              key={`${m.id}-${r.id}`}
                              className="bg-field border border-line rounded-lg px-3 py-2 text-xs space-y-1"
                            >
                              <div className="flex flex-wrap items-center gap-2">
                                <span className="font-semibold text-ink">{displayName}</span>
                                {r.softwareName && (
                                  <span className="text-muted">→ {r.softwareName}</span>
                                )}
                                <span className={`text-[10px] px-2 py-0.5 rounded-full ${rec.cls}`}>
                                  {rec.label}
                                </span>
                                {r.encryptSuggested && (
                                  <span className="text-[10px] px-2 py-0.5 rounded-full badge-enc flex items-center gap-1">
                                    <Lock className="w-2.5 h-2.5" />
                                    {t('建议加密', 'Encrypt')}
                                  </span>
                                )}
                              </div>
                              <p className="text-sub">{r.rationale}</p>
                            </div>
                          );
                        })}
                      </div>
                    </div>
                  )}
                </div>
              ))
            )}
            <div ref={scrollEndRef} />
          </div>

          {/* Follow-up Input */}
          {config.mode === 'online' && (
            <div className="shrink-0 border-t border-line p-3 bg-header flex items-end gap-2">
              <textarea
                rows={2}
                value={followUp}
                onChange={(e) => setFollowUp(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && !e.shiftKey) {
                    e.preventDefault();
                    void handleSendFollowUp();
                  }
                }}
                placeholder={t(
                  '继续追问（例如：.codex 是什么？或把所有 SDK 目录改成按需）… Enter 发送',
                  'Ask a follow-up (e.g., "What is .codex?" or "Mark SDK folders optional")… Enter to send',
                )}
                className="flex-1 resize-none px-3 py-2 bg-field border border-line rounded-lg text-xs text-ink placeholder:text-muted focus:outline-none focus:border-strong"
              />
              <button
                onClick={() => void handleSendFollowUp()}
                disabled={loading || !followUp.trim()}
                className="px-4 py-2 h-[54px] rounded-lg text-xs font-semibold btn-primary disabled:opacity-50 flex items-center gap-1.5 shrink-0 transition"
              >
                {loading ? <Loader2 className="w-4 h-4 animate-spin" /> : <Send className="w-4 h-4" />}
                {t('发送', 'Send')}
              </button>
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
