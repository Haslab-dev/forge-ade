import { useEffect, useRef, useState } from 'preact/hooks';
import type {
  AgentSessionSummary,
  AgentSummary,
  BotSummary,
  ChatMessage,
  ModelSummary,
  PairingCredentials,
  Role,
} from '../lib/types';
import { AgentPickerModal } from './AgentPickerModal';
import { CpuIcon, SparkleIcon, TerminalIcon } from './ChatIcons';
import { ModelPickerModal } from './ModelPickerModal';
import { SessionDrawer } from './SessionDrawer';
import { WorkedTimeline } from './WorkedTimeline';

interface ChatViewProps {
  creds?: PairingCredentials;
  bots?: BotSummary[];
  messages: ChatMessage[];
  sessions: AgentSessionSummary[];
  projects?: string[];
  models: ModelSummary[];
  agents: AgentSummary[];
  activeSessionId: string;
  activeModel: string;
  activeAgent: string;
  historyLoading: boolean;
  role: Role;
  connected: boolean;
  isStreaming: boolean;
  onSendPrompt: (text: string) => Promise<void>;
  onCancelTurn: () => Promise<void>;
  onSelectSession: (id: string) => Promise<void>;
  onNewSession: (projectName?: string) => Promise<void>;
  onDeleteSession: (id: string) => Promise<void>;
  onStopSession: (id: string) => Promise<void>;
  onSetModel: (id: string) => Promise<void>;
  onSetAgent: (id: string) => Promise<void>;
  onOpenSessions: () => void;
  onFetchModelsForAgent?: (agentId: string) => Promise<ModelSummary[]>;
  onOpenProviders?: () => void;
  desktopMode?: boolean;
}

function CodeBlock({ code, lang }: { code: string; lang: string }) {
  const [copied, setCopied] = useState(false);
  const copy = () => {
    void navigator.clipboard?.writeText(code).then(() => {
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1200);
    });
  };
  return (
    <div class="code-wrap">
      <div class="code-head">
        <span>{lang || 'code'}</span>
        <button type="button" class="btn btn-sm" onClick={copy}>{copied ? 'Copied' : 'Copy'}</button>
      </div>
      <pre class="code-block"><code>{code}</code></pre>
    </div>
  );
}

function renderBoldItalic(text: string, keyPrefix: string) {
  return text.split(/(\*\*[^*\n]+\*\*|\*[^*\n]+\*)/g).map((seg, j) => {
    if (seg.length > 4 && seg.startsWith('**') && seg.endsWith('**')) {
      return <strong key={`${keyPrefix}b${j}`}>{seg.slice(2, -2)}</strong>;
    }
    if (seg.length > 2 && seg.startsWith('*') && seg.endsWith('*')) {
      return <em key={`${keyPrefix}i${j}`}>{seg.slice(1, -1)}</em>;
    }
    return <span key={`${keyPrefix}s${j}`}>{seg}</span>;
  });
}

function renderInline(text: string, keyPrefix: string) {
  return text.split(/(`[^`\n]+`)/g).map((part, i) =>
    part.length > 2 && part.startsWith('`') && part.endsWith('`') ? (
      <code key={`${keyPrefix}${i}`} class="inline-code">{part.slice(1, -1)}</code>
    ) : (
      <span key={`${keyPrefix}${i}`}>{renderBoldItalic(part, `${keyPrefix}${i}_`)}</span>
    )
  );
}

function RichText({ text }: { text: string }) {
  const out = [];
  const re = /```([^\n`]*)\n?([\s\S]*?)(```|$)/g;
  let last = 0;
  let m: RegExpExecArray | null;
  let n = 0;
  while ((m = re.exec(text)) !== null) {
    if (m.index > last) out.push(<div key={`t${n}`} class="txt">{renderInline(text.slice(last, m.index), `i${n}`)}</div>);
    out.push(<CodeBlock key={`c${n}`} lang={m[1].trim()} code={m[2].replace(/\n$/, '')} />);
    last = m.index + m[0].length;
    n++;
    if (m[0].length === 0) break;
  }
  if (last < text.length) out.push(<div key="tend" class="txt">{renderInline(text.slice(last), 'e')}</div>);
  return <>{out}</>;
}

export function ChatView(props: ChatViewProps) {
  const { messages, sessions, models, agents, activeSessionId, activeModel, activeAgent, historyLoading, role, connected, isStreaming } = props;
  const [draft, setDraft] = useState('');
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [showSessions, setShowSessions] = useState(false);
  const [showModels, setShowModels] = useState(false);
  const [showAgents, setShowAgents] = useState(false);
  const [atBottom, setAtBottom] = useState(true);
  const paneRef = useRef<HTMLDivElement>(null);
  const endRef = useRef<HTMLDivElement>(null);

  const last = messages[messages.length - 1];
  useEffect(() => {
    if (atBottom) endRef.current?.scrollIntoView({ block: 'end' });
  }, [messages.length, last?.content, last?.thinking, last?.toolCalls?.length]);

  useEffect(() => {
    endRef.current?.scrollIntoView({ block: 'end' });
    setAtBottom(true);
  }, [activeSessionId, historyLoading]);

  const onScroll = () => {
    const el = paneRef.current;
    if (!el) return;
    setAtBottom(el.scrollHeight - el.scrollTop - el.clientHeight < 80);
  };

  const isReadOnly = role === 'view_only';
  const active = sessions.find((s) => s.id === activeSessionId);
  const currentAgentId = active?.agentId || activeAgent || 'internal';
  const currentAgentObj = agents.find((a) => a.id === currentAgentId);
  const agentLabel = currentAgentObj?.name || (currentAgentId === 'internal' ? 'Built-in' : currentAgentId);
  const isBuiltInAgent = currentAgentId === 'internal' || currentAgentObj?.kind === 'internal' || currentAgentObj?.kind === 'builtin';
  const rawModelId = active?.model || activeModel || '';
  const activeModelObj = models.find((m) => m.id === rawModelId || m.active);
  const rawModelLabel = activeModelObj?.name || rawModelId || 'Model';
  const modelLabel = rawModelLabel.includes('/')
    ? rawModelLabel.split('/').pop() || rawModelLabel
    : rawModelLabel;

  const handleSend = async (e: Event) => {
    e.preventDefault();
    const text = draft.trim();
    if (!text || isReadOnly || !connected || sending) return;
    setSending(true);
    setError(null);
    try {
      await props.onSendPrompt(text);
      setDraft('');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to send prompt');
    } finally {
      setSending(false);
    }
  };

  const guard = async (fn: () => Promise<void>) => {
    setError(null);
    try {
      await fn();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Action failed');
    }
  };

  const selectorPills = (
    <>
      <button
        type="button"
        class={`selector-pill agent-pill ${isBuiltInAgent ? 'is-builtin' : 'is-acp'}`}
        onClick={() => setShowAgents(true)}
        title="Switch Agent / ACP"
      >
        <span class="pill-icon">
          {isBuiltInAgent ? <SparkleIcon size={12} /> : <TerminalIcon size={12} />}
        </span>
        <span class="pill-text">{agentLabel}</span>
        <span class="pill-chev">▾</span>
      </button>
      <button
        type="button"
        class="selector-pill model-pill"
        onClick={() => setShowModels(true)}
        title="Switch Model"
      >
        <span class="pill-icon">
          <CpuIcon size={12} />
        </span>
        <span class="pill-text">{modelLabel}</span>
        <span class="pill-chev">▾</span>
      </button>
    </>
  );

  return (
    <div style={{ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0, position: 'relative' }}>
      {!props.desktopMode && (
        <>
          <div class="chat-bar">
            <button class="chat-title" onClick={() => { props.onOpenSessions(); setShowSessions(true); }}>
              <span class="chat-title-text">
                <span class="chat-project">{active?.projectName || 'General'} · </span>
                {active?.title || 'New chat'}
              </span>
              <span class="chev">▾</span>
            </button>
            {!isReadOnly && (
              <button class="btn btn-sm" disabled={!connected} onClick={() => void guard(() => props.onNewSession())}>+ New</button>
            )}
          </div>
          <div class="chat-toolbar">{selectorPills}</div>
        </>
      )}

      <div class="scroll-pane" ref={paneRef} onScroll={onScroll}>
        {historyLoading && messages.length === 0 ? (
          <div class="muted-center">Loading history…</div>
        ) : messages.length === 0 ? (
          <div class="muted-center">
            <div style={{ fontSize: '15px', fontWeight: 600, marginBottom: '6px' }}>
              {activeSessionId ? 'No messages yet' : 'No session selected'}
            </div>
            <div style={{ fontSize: '13px' }}>
              {isReadOnly ? 'Pick a session to view its history.' : 'Send a prompt to start.'}
            </div>
          </div>
        ) : (
          <div class="msg-list">
            {messages.map((m) => (
              <div
                key={m.id}
                class={`msg msg-enter ${m.role === 'user' ? 'msg-user' : m.role === 'system' ? 'msg-system' : 'msg-assistant'}`}
              >
                {m.role === 'assistant' && <WorkedTimeline message={m} />}
                {m.content ? (
                  <div class="msg-content">
                    <RichText text={m.content} />
                    {m.streaming && <span class="stream-cursor" aria-hidden="true" />}
                  </div>
                ) : m.streaming && !m.thinking && (!m.toolCalls || m.toolCalls.length === 0) ? (
                  <div class="working-placeholder">
                    <span class="spinner-ring" />
                    <span>Working</span>
                    <span class="working-dots" aria-hidden="true">
                      <span>.</span>
                      <span>.</span>
                      <span>.</span>
                    </span>
                  </div>
                ) : null}
              </div>
            ))}
            <div ref={endRef} />
          </div>
        )}
        {!atBottom && messages.length > 0 && (
          <button
            class="scroll-bottom"
            aria-label="Scroll to bottom"
            onClick={() => endRef.current?.scrollIntoView({ behavior: 'smooth', block: 'end' })}
          >
            ↓
          </button>
        )}
      </div>

      {error && (
        <div class="banner banner-error">
          <span>{error}</span>
          <button class="btn btn-sm" onClick={() => setError(null)}>Dismiss</button>
        </div>
      )}

      {props.desktopMode ? (
        <div class="dt-composer-wrap">
          <form class="dt-composer-card" onSubmit={handleSend}>
            <textarea
              class="textarea"
              rows={2}
              placeholder={
                isReadOnly
                  ? 'Read-only (view_only role)'
                  : connected
                  ? 'Ask anything, @ threads or files, $ skills, or / commands'
                  : 'Waiting for connection…'
              }
              value={draft}
              disabled={isReadOnly || !connected}
              onInput={(e) => setDraft((e.target as HTMLTextAreaElement).value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter' && !e.shiftKey) {
                  e.preventDefault();
                  void handleSend(e);
                }
              }}
              style={{ resize: 'none', maxHeight: '140px' }}
            />
            <div class="dt-composer-bar">
              <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                <button
                  type="button"
                  class="dt-ghost-pill"
                  style={{ width: '24px', padding: 0, justifyContent: 'center' }}
                  title="New chat"
                  onClick={() => void guard(() => props.onNewSession())}
                >
                  +
                </button>
                <span
                  style={{
                    fontSize: '12px',
                    color: role === 'full_control' ? 'var(--amber)' : 'var(--text-muted)',
                    fontWeight: 500,
                    display: 'inline-flex',
                    alignItems: 'center',
                    gap: '4px',
                  }}
                >
                  {role === 'full_control' ? 'Full access' : 'View only'}
                </span>
              </div>
              <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                <button
                  type="button"
                  class="dt-ghost-pill"
                  onClick={() => setShowModels(true)}
                  title="Switch Model or Harness"
                >
                  <span style={{ color: 'var(--accent)', fontSize: '12px' }}>✦</span>
                  <span style={{ color: 'var(--text)' }}>{modelLabel}</span>
                  <span style={{ opacity: 0.6 }}>▾</span>
                </button>
                {isStreaming && !isReadOnly ? (
                  <button
                    type="button"
                    class="dt-send-circle stop"
                    title="Stop"
                    onClick={() => void guard(props.onCancelTurn)}
                  >
                    ■
                  </button>
                ) : (
                  <button
                    type="submit"
                    class="dt-send-circle"
                    title="Send (Enter)"
                    disabled={isReadOnly || !connected || sending || !draft.trim()}
                  >
                    ↑
                  </button>
                )}
              </div>
            </div>
          </form>
        </div>
      ) : (
        <form class="composer" onSubmit={handleSend}>
          <textarea
            class="textarea"
            rows={1}
            placeholder={isReadOnly ? 'Read-only (view_only role)' : connected ? 'Send a prompt to the agent…' : 'Waiting for connection…'}
            value={draft}
            disabled={isReadOnly || !connected}
            onInput={(e) => setDraft((e.target as HTMLTextAreaElement).value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !e.shiftKey) {
                e.preventDefault();
                void handleSend(e);
              }
            }}
            style={{ resize: 'none', maxHeight: '110px' }}
          />
          {isStreaming && !isReadOnly ? (
            <button type="button" class="btn btn-danger" onClick={() => void guard(props.onCancelTurn)}>Stop</button>
          ) : (
            <button type="submit" class="btn btn-primary" disabled={isReadOnly || !connected || sending || !draft.trim()}>Send</button>
          )}
        </form>
      )}

      {showSessions && (
        <SessionDrawer
          creds={props.creds}
          sessions={sessions}
          projects={props.projects}
          bots={props.bots}
          activeSessionId={activeSessionId}
          role={role}
          onClose={() => setShowSessions(false)}
          onSelect={props.onSelectSession}
          onNew={props.onNewSession}
          onDelete={props.onDeleteSession}
          onStop={props.onStopSession}
        />
      )}
      {showModels && (
        <ModelPickerModal
          models={models}
          agents={agents}
          activeModel={active?.model || activeModel}
          activeAgent={currentAgentId}
          role={role}
          desktopMode={props.desktopMode}
          onClose={() => setShowModels(false)}
          onSelect={props.onSetModel}
          onSelectAgent={props.onSetAgent}
          onFetchModelsForAgent={props.onFetchModelsForAgent}
          onOpenProviders={props.onOpenProviders}
        />
      )}
      {showAgents && (
        <AgentPickerModal
          agents={agents}
          activeAgent={currentAgentId}
          role={role}
          onClose={() => setShowAgents(false)}
          onSelect={props.onSetAgent}
        />
      )}
    </div>
  );
}
