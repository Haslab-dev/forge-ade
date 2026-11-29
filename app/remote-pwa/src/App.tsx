import { useCallback, useEffect, useRef, useState } from 'preact/hooks';
import { ApprovalBannerAndModal } from './components/ApprovalModal';
import { BoardSettingsView } from './components/BoardSettingsView';
import { ChatView } from './components/ChatView';
import { DesktopShell } from './components/DesktopShell';
import { FilesGitView } from './components/FilesGitView';
import { PairingView } from './components/PairingView';
import { PetWidget } from './components/PetWidget';
import { TerminalView } from './components/TerminalView';
import {
  fetchBackgroundImageUrl,
  fetchBots,
  fetchInfo,
  fetchModelsForAgent,
  fetchPetConfig,
  fetchTheme,
} from './lib/api';
import {
  clearCredentials,
  loadAndStripHashCredentials,
  saveCredentials,
} from './lib/auth';
import { applyThemeToDocument, resetThemeOnDocument, withAlpha } from './lib/theme';
import {
  EXPECTED_PROTOCOL_VERSION,
  type AgentEvent,
  type AgentSessionSummary,
  type AgentSummary,
  type BotSummary,
  type ModelSummary,
  type ToolCallBadge,
  type ChatMessage,
  type ConnectionState,
  type HostInfo,
  type PairingCredentials,
  type PendingApproval,
  type PermissionOption,
  type PetConfig,
  type PtySessionInfo,
  type Role,
  type ThemeSummary,
} from './lib/types';
import { AgentWsClient, TerminalWsClient } from './lib/ws-client';

type TabKey = 'chat' | 'terminal' | 'files' | 'board';

function normalizeHistory(raw: Record<string, unknown>[]): ChatMessage[] {
  return raw
    .map((m, i): ChatMessage | null => {
      const roleRaw = String(m.role ?? 'assistant');
      const role: ChatMessage['role'] =
        roleRaw === 'user' ? 'user' : roleRaw === 'system' ? 'system' : 'assistant';
      const content = typeof m.content === 'string' ? m.content : m.content ? JSON.stringify(m.content) : '';
      const thinking = typeof m.thinking === 'string' && m.thinking ? m.thinking : undefined;
      const rawCalls = Array.isArray(m.toolCalls) ? (m.toolCalls as Record<string, unknown>[]) : [];
      const toolCalls: ToolCallBadge[] = rawCalls.map((tc, j) => {
        const st = String(tc.status ?? 'done');
        return {
          id: String(tc.id ?? tc.toolCallId ?? `${i}_${j}`),
          name: String(tc.name ?? tc.tool ?? tc.title ?? 'tool'),
          status: st === 'error' || st === 'failed' || tc.error ? 'error' : st === 'running' ? 'running' : 'done',
          input: tc.arguments !== undefined ? JSON.stringify(tc.arguments) : undefined,
        };
      });
      if (!content && !thinking && toolCalls.length === 0) return null;
      let ts = Date.now();
      if (typeof m.timestamp === 'number') ts = m.timestamp < 1e12 ? m.timestamp * 1000 : m.timestamp;
      else if (typeof m.timestamp === 'string') {
        const d = Date.parse(m.timestamp);
        if (!Number.isNaN(d)) ts = d;
      }
      return {
        id: String(m.id ?? `hist_${i}`),
        role,
        content,
        thinking,
        toolCalls: toolCalls.length ? toolCalls : undefined,
        timestamp: ts,
        loaded: true,
      };
    })
    .filter((m): m is ChatMessage => m !== null);
}

function sessionTime(s: AgentSessionSummary): number {
  if (typeof s.updatedAt === 'number') return s.updatedAt < 1e12 ? s.updatedAt * 1000 : s.updatedAt;
  if (typeof s.updatedAt === 'string') {
    const d = Date.parse(s.updatedAt);
    return Number.isNaN(d) ? 0 : d;
  }
  return 0;
}

export function App() {
  const [creds, setCreds] = useState<PairingCredentials | null>(() => loadAndStripHashCredentials());
  const [showPairingForm, setShowPairingForm] = useState(false);
  const [activeTab, setActiveTab] = useState<TabKey>('chat');

  const [agentState, setAgentState] = useState<ConnectionState>(creds ? 'connecting' : 'unpaired');
  const [agentError, setAgentError] = useState<string | null>(null);
  const [termState, setTermState] = useState<ConnectionState>('unpaired');

  const [role, setRole] = useState<Role>('view_only');
  const [hostInfo, setHostInfo] = useState<HostInfo | null>(null);
  const [protocolMismatch, setProtocolMismatch] = useState(false);
  const [resyncNotice, setResyncNotice] = useState<string | null>(null);

  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [isStreaming, setIsStreaming] = useState(false);
  const [approvals, setApprovals] = useState<PendingApproval[]>([]);
  const [ptySessions, setPtySessions] = useState<PtySessionInfo[]>([]);
  const [sessions, setSessions] = useState<AgentSessionSummary[]>([]);
  const [projects, setProjects] = useState<string[]>([]);
  const [models, setModels] = useState<ModelSummary[]>([]);
  const [activeModel, setActiveModel] = useState('');
  const [agents, setAgents] = useState<AgentSummary[]>([]);
  const [activeAgent, setActiveAgent] = useState('');
  const [activeSessionId, setActiveSessionId] = useState('');
  const [historyLoading, setHistoryLoading] = useState(false);
  const [theme, setTheme] = useState<ThemeSummary | null>(null);
  const [bgImageUrl, setBgImageUrl] = useState<string | null>(null);
  const [pet, setPet] = useState<PetConfig | null>(null);
  const [bots, setBots] = useState<BotSummary[]>([]);
  const [layoutMode, setLayoutMode] = useState<'auto' | 'desktop' | 'mobile'>('auto');
  const [isWideViewport, setIsWideViewport] = useState<boolean>(() =>
    typeof window !== 'undefined' ? window.innerWidth >= 1024 : false
  );

  useEffect(() => {
    const onResize = () => setIsWideViewport(window.innerWidth >= 1024);
    window.addEventListener('resize', onResize);
    return () => window.removeEventListener('resize', onResize);
  }, []);

  const useDesktopShell =
    layoutMode === 'desktop' || (layoutMode === 'auto' && isWideViewport);
  const activeSessionIdRef = useRef('');
  const roleRef = useRef<Role>('view_only');

  const agentClientRef = useRef<AgentWsClient | null>(null);
  const termClientRef = useRef<TerminalWsClient | null>(null);
  const termOutputCbRef = useRef<((sid: string, data: string) => void) | null>(null);

  const handleAgentEvent = useCallback((ev: AgentEvent) => {
    const p = ev.payload;
    const t = ev.eventType;
    const evSession = p.sessionId ? String(p.sessionId) : '';
    const isOtherSession = !!evSession && evSession !== activeSessionIdRef.current;

    if (t === 'agent:session_updated' && evSession) {
      const nextStatus = p.status ? String(p.status) : undefined;
      if (nextStatus) {
        setSessions((prev) =>
          prev.map((s) => (s.id === evSession ? { ...s, status: nextStatus, updatedAt: Date.now() } : s))
        );
      }
      return;
    }

    if ((t === 'agent:turn_start' || t === 'agent:turn_end' || t === 'agent:stopped') && evSession) {
      const nextStatus = t === 'agent:turn_start' ? 'running' : String(p.status ?? 'idle');
      setSessions((prev) =>
        prev.map((s) => (s.id === evSession ? { ...s, status: nextStatus, updatedAt: Date.now() } : s))
      );
    }

    const isChatEvent = t !== 'AgentPermission' && t !== 'agent:permission' && t !== 'agent:ask';
    if (isOtherSession && isChatEvent) return;

    switch (t) {
      case 'agent:turn_start': {
        const promptText = typeof p.prompt === 'string' ? p.prompt.trim() : '';
        setIsStreaming(true);
        setMessages((prev) => {
          const next = [...prev];
          if (promptText) {
            const last = next[next.length - 1];
            if (!last || last.role !== 'user' || last.content.trim() !== promptText) {
              next.push({
                id: `user_${Date.now()}_${ev.seq}`,
                role: 'user',
                content: promptText,
                timestamp: Date.now(),
              });
            }
          }
          const lastAfter = next[next.length - 1];
          if (!lastAfter || lastAfter.role !== 'assistant' || !lastAfter.streaming) {
            next.push({
              id: `asst_${Date.now()}_${ev.seq}`,
              role: 'assistant',
              content: '',
              streaming: true,
              timestamp: Date.now(),
            });
          }
          return next;
        });
        break;
      }

      case 'agent:message_delta': {
        const delta = String(p.delta ?? p.content ?? p.text ?? '');
        if (!delta) break;
        setIsStreaming(true);
        setMessages((prev) => {
          const last = prev[prev.length - 1];
          if (last && last.role === 'assistant' && last.streaming) {
            return [...prev.slice(0, -1), { ...last, content: last.content + delta }];
          }
          return [
            ...prev,
            {
              id: `asst_${Date.now()}_${ev.seq}`,
              role: 'assistant',
              content: delta,
              streaming: true,
              timestamp: Date.now(),
            },
          ];
        });
        break;
      }

      case 'agent:thinking_delta': {
        const delta = String(p.delta ?? p.thinking ?? p.text ?? '');
        if (!delta) break;
        setIsStreaming(true);
        setMessages((prev) => {
          const last = prev[prev.length - 1];
          if (last && last.role === 'assistant' && last.streaming) {
            return [...prev.slice(0, -1), { ...last, thinking: (last.thinking ?? '') + delta }];
          }
          return [
            ...prev,
            {
              id: `asst_${Date.now()}_${ev.seq}`,
              role: 'assistant',
              content: '',
              thinking: delta,
              streaming: true,
              timestamp: Date.now(),
            },
          ];
        });
        break;
      }

      case 'agent:tool_start': {
        const toolId = String(p.toolCallId ?? p.id ?? ev.seq);
        const name = String(p.name ?? p.tool ?? p.title ?? 'tool');
        const input =
          p.arguments !== undefined
            ? JSON.stringify(p.arguments)
            : p.input !== undefined
              ? typeof p.input === 'string'
                ? p.input
                : JSON.stringify(p.input)
              : undefined;
        setMessages((prev) => {
          const last = prev[prev.length - 1];
          if (!last || last.role !== 'assistant') return prev;
          const existing = last.toolCalls ?? [];
          return [
            ...prev.slice(0, -1),
            {
              ...last,
              toolCalls: [...existing, { id: toolId, name, status: 'running', input }],
            },
          ];
        });
        break;
      }

      case 'agent:tool_end': {
        const toolId = String(p.toolCallId ?? p.id ?? '');
        const failed = Boolean(p.error);
        setMessages((prev) => {
          const last = prev[prev.length - 1];
          if (!last || !last.toolCalls) return prev;
          return [
            ...prev.slice(0, -1),
            {
              ...last,
              toolCalls: last.toolCalls.map((tc) =>
                tc.id === toolId || (!toolId && tc.status === 'running')
                  ? { ...tc, status: failed ? 'error' : 'done' }
                  : tc
              ),
            },
          ];
        });
        break;
      }

      case 'agent:turn_end':
      case 'agent:stopped': {
        setIsStreaming(false);
        setMessages((prev) => {
          const last = prev[prev.length - 1];
          if (last && last.streaming) {
            return [...prev.slice(0, -1), { ...last, streaming: false }];
          }
          return prev;
        });
        break;
      }

      case 'AgentPermission':
      case 'agent:permission':
      case 'agent:ask': {
        const isAsk = t === 'agent:ask';
        const reqId = String(p.requestId ?? p.id ?? `perm_${ev.seq}`);
        const options = Array.isArray(p.options) ? (p.options as PermissionOption[]) : undefined;
        const approval: PendingApproval = {
          id: reqId,
          kind: isAsk ? 'question' : 'permission',
          sessionId: p.sessionId ? String(p.sessionId) : undefined,
          title: String(p.title ?? p.question ?? p.tool ?? (isAsk ? 'Agent Question' : 'Permission Request')),
          description: p.description ? String(p.description) : undefined,
          tool: p.tool ? String(p.tool) : undefined,
          arguments: (p.arguments as Record<string, unknown>) ?? undefined,
          options,
          timestamp: Date.now(),
        };
        setApprovals((prev) => (prev.some((a) => a.id === reqId) ? prev : [...prev, approval]));
        break;
      }
    }
  }, []);

  useEffect(() => {
    if (!creds) {
      setAgentState('unpaired');
      setTermState('unpaired');
      setTheme(null);
      setBgImageUrl(null);
      resetThemeOnDocument();
      return;
    }

    let cancelled = false;

    const loadHistory = async (client: AgentWsClient, sessionId: string) => {
      setHistoryLoading(true);
      try {
        const raw = await client.getSessionHistory(sessionId);
        if (cancelled || activeSessionIdRef.current !== sessionId) return;
        setMessages(normalizeHistory(raw));
        setIsStreaming(false);
      } catch (err) {
        if (!cancelled) setAgentError(err instanceof Error ? err.message : 'Failed to load history');
      } finally {
        if (!cancelled) setHistoryLoading(false);
      }
    };

    const bootstrap = async (client: AgentWsClient, r: Role) => {
      try {
        const [list, agentRes] = await Promise.all([
          client.listSessions(),
          client.listAgents().catch(() => ({ agents: [] as AgentSummary[], activeAgent: '' })),
        ]);
        if (cancelled) return;
        setAgents(agentRes.agents);
        setActiveAgent(agentRes.activeAgent || agentRes.agents.find((a) => a.available)?.id || 'internal');
        setProjects(list.projects ?? []);
        let all = [...list.sessions].sort((a, b) => sessionTime(b) - sessionTime(a));
        let target = all.find((x) => x.id === activeSessionIdRef.current) ?? all[0];
        if (!target && r === 'full_control') {
          target = await client.createSession();
          all = [target];
        }
        if (cancelled) return;
        setSessions(all);
        if (target) {
          activeSessionIdRef.current = target.id;
          setActiveSessionId(target.id);
          if (target.agentId) {
            setActiveAgent(target.agentId);
          }
          const [modelRes] = await Promise.all([
            client.listModels({ sessionId: target.id, agentId: target.agentId }).catch(() => ({
              models: [] as ModelSummary[],
              activeModel: '',
            })),
            loadHistory(client, target.id),
          ]);
          if (cancelled) return;
          setModels(modelRes.models);
          setActiveModel(modelRes.activeModel || modelRes.models.find((m) => m.active)?.id || '');
        } else {
          const modelRes = await client.listModels().catch(() => ({
            models: [] as ModelSummary[],
            activeModel: '',
          }));
          if (cancelled) return;
          setModels(modelRes.models);
          setActiveModel(modelRes.activeModel || modelRes.models.find((m) => m.active)?.id || '');
        }
      } catch (err) {
        if (!cancelled) setAgentError(err instanceof Error ? err.message : 'Failed to load sessions');
      }
    };

    const agentClient = new AgentWsClient(creds, {
      onStateChange: (state, detail) => {
        setAgentState(state);
        if (state === 'error') {
          setAgentError(detail ?? 'Connection error');
        } else if (state === 'connected') {
          setAgentError(null);
        }
      },
      onAuthOk: (info, mismatch) => {
        setRole(info.role);
        roleRef.current = info.role;
        setProtocolMismatch(mismatch);
        void bootstrap(agentClient, info.role);
        setHostInfo({
          protocolVersion: info.protocolVersion,
          role: info.role,
        });
        void fetchInfo(creds)
          .then((meta) => setHostInfo(meta))
          .catch(() => {});
        void fetchTheme(creds)
          .then((t) => {
            if (!cancelled) setTheme(t);
          })
          .catch(() => {});
        void fetchPetConfig(creds)
          .then((p) => {
            if (!cancelled) setPet(p);
          })
          .catch(() => {});
        void fetchBots(creds)
          .then((b) => {
            if (!cancelled) setBots(b);
          })
          .catch(() => {});
      },
      onEvent: handleAgentEvent,
      onGap: (expectedSeq, latestSeq) => {
        if (latestSeq > 0 && expectedSeq <= latestSeq) {
          setResyncNotice(`Syncing missed events (${expectedSeq}..${latestSeq})…`);
        }
        void bootstrap(agentClient, roleRef.current).finally(() => {
          setResyncNotice(null);
        });
        void fetchInfo(creds)
          .then((meta) => setHostInfo(meta))
          .catch(() => {});
        void fetchTheme(creds)
          .then((t) => {
            if (!cancelled) setTheme(t);
          })
          .catch(() => {});
        void fetchPetConfig(creds)
          .then((p) => {
            if (!cancelled) setPet(p);
          })
          .catch(() => {});
        void fetchBots(creds)
          .then((b) => {
            if (!cancelled) setBots(b);
          })
          .catch(() => {});
      },
    });

    const termClient = new TerminalWsClient(creds, {
      onStateChange: (state) => setTermState(state),
      onSessions: (sessions) => setPtySessions(sessions),
      onOutput: (sid, data) => termOutputCbRef.current?.(sid, data),
      onClosed: (sid) => {
        setPtySessions((prev) => prev.filter((s) => s.id !== sid));
      },
    });

    agentClientRef.current = agentClient;
    termClientRef.current = termClient;

    agentClient.connect();
    termClient.connect();

    return () => {
      cancelled = true;
      agentClient.disconnect();
      termClient.disconnect();
      agentClientRef.current = null;
      termClientRef.current = null;
    };
  }, [creds, handleAgentEvent]);

  useEffect(() => {
    if (!creds || !theme) {
      setBgImageUrl(null);
      if (!creds) {
        resetThemeOnDocument();
      }
      return;
    }

    applyThemeToDocument(theme);

    if (!theme.hasBackgroundImage || theme.backgroundKind !== 'image') {
      setBgImageUrl(null);
      return;
    }

    let cancelled = false;
    let objectUrl: string | null = null;

    void fetchBackgroundImageUrl(creds)
      .then((url) => {
        if (cancelled) {
          URL.revokeObjectURL(url);
          return;
        }
        objectUrl = url;
        setBgImageUrl(url);
      })
      .catch(() => {
        if (!cancelled) setBgImageUrl(null);
      });

    return () => {
      cancelled = true;
      if (objectUrl) {
        URL.revokeObjectURL(objectUrl);
      }
    };
  }, [creds, theme]);

  const handlePair = (newCreds: PairingCredentials) => {
    const saved = saveCredentials(newCreds);
    setCreds(saved);
    setShowPairingForm(false);
    setAgentError(null);
    setTheme(null);
    setBgImageUrl(null);
    setMessages([]);
    setApprovals([]);
    setSessions([]);
    activeSessionIdRef.current = '';
    setActiveSessionId('');
  };

  const handleForgetHost = () => {
    clearCredentials();
    setCreds(null);
    setHostInfo(null);
    setTheme(null);
    setBgImageUrl(null);
    resetThemeOnDocument();
    setShowPairingForm(false);
    setMessages([]);
    setApprovals([]);
    setSessions([]);
    activeSessionIdRef.current = '';
    setActiveSessionId('');
    setPtySessions([]);
  };

  const ensureSession = async (): Promise<string> => {
    const client = agentClientRef.current;
    if (!client) throw new Error('Not connected');
    if (activeSessionIdRef.current) return activeSessionIdRef.current;
    const created = await client.createSession();
    activeSessionIdRef.current = created.id;
    setActiveSessionId(created.id);
    setSessions((prev) => [created, ...prev.filter((x) => x.id !== created.id)]);
    setMessages([]);
    return created.id;
  };

  const handleSendPrompt = async (text: string) => {
    const client = agentClientRef.current;
    if (!client) throw new Error('Not connected');
    const sessionId = await ensureSession();
    setMessages((prev) => [
      ...prev,
      { id: `user_${Date.now()}`, role: 'user', content: text, timestamp: Date.now() },
    ]);
    await client.request('send_prompt', { sessionId, prompt: text }, true);
    setSessions((prev) =>
      prev.map((x) => (x.id === sessionId ? { ...x, status: 'running', updatedAt: Date.now() } : x))
    );
  };

  const handleCancelTurn = async () => {
    const client = agentClientRef.current;
    if (!client || !activeSessionIdRef.current) return;
    await client.request('cancel', { sessionId: activeSessionIdRef.current }, true);
  };

  const refreshSessions = async () => {
    const client = agentClientRef.current;
    if (!client) return;
    try {
      const list = await client.listSessions();
      setProjects(list.projects ?? []);
      setSessions([...list.sessions].sort((a, b) => sessionTime(b) - sessionTime(a)));
    } catch {
      /* ignore */
    }
  };

  const syncModels = async (client: AgentWsClient, params: { sessionId: string; agentId?: string }) => {
    try {
      const modelRes = await client.listModels(params);
      if (activeSessionIdRef.current !== params.sessionId) return;
      setModels(modelRes.models);
      setActiveModel(modelRes.activeModel || modelRes.models.find((m) => m.active)?.id || '');
    } catch {
      /* ignore */
    }
  };

  const handleSelectSession = async (id: string) => {
    const client = agentClientRef.current;
    if (!client || id === activeSessionIdRef.current) return;
    const target = sessions.find((x) => x.id === id);
    activeSessionIdRef.current = id;
    setActiveSessionId(id);
    setMessages([]);
    setIsStreaming(target?.status === 'running');
    if (target?.agentId) {
      setActiveAgent(target.agentId);
    }
    setHistoryLoading(true);
    try {
      const [raw] = await Promise.all([
        client.getSessionHistory(id),
        syncModels(client, { sessionId: id, agentId: target?.agentId }),
      ]);
      if (activeSessionIdRef.current === id) setMessages(normalizeHistory(raw));
    } finally {
      setHistoryLoading(false);
    }
  };

  const handleNewSession = async (projectName?: string) => {
    const client = agentClientRef.current;
    if (!client) return;
    const created = await client.createSession({
      ...(activeModel ? { model: activeModel } : {}),
      ...(activeAgent ? { agentId: activeAgent } : {}),
      ...(projectName ? { projectName } : {}),
    });
    activeSessionIdRef.current = created.id;
    setActiveSessionId(created.id);
    setSessions((prev) => [created, ...prev.filter((x) => x.id !== created.id)]);
    setMessages([]);
    setIsStreaming(false);
  };

  const handleDeleteSession = async (id: string) => {
    const client = agentClientRef.current;
    if (!client) return;
    await client.deleteSession(id);
    const rest = sessions.filter((x) => x.id !== id);
    setSessions(rest);
    if (id === activeSessionIdRef.current) {
      activeSessionIdRef.current = '';
      setActiveSessionId('');
      setMessages([]);
      setIsStreaming(false);
      if (rest[0]) await handleSelectSession(rest[0].id);
    }
  };

  const handleStopSession = async (id: string) => {
    const client = agentClientRef.current;
    if (!client) return;
    await client.request('cancel', { sessionId: id }, true);
    await refreshSessions();
  };

  const handleSetModel = async (modelId: string) => {
    const client = agentClientRef.current;
    if (!client) return;
    const sessionId = await ensureSession();
    await client.setModel(sessionId, modelId);
    setActiveModel(modelId);
    setModels((prev) => prev.map((m) => ({ ...m, active: m.id === modelId })));
    setSessions((prev) => prev.map((x) => (x.id === sessionId ? { ...x, model: modelId } : x)));
  };

  const handleSetAgent = async (agentId: string) => {
    const client = agentClientRef.current;
    if (!client) return;
    const sessionId = await ensureSession();
    await client.setAgent(sessionId, agentId);
    setActiveAgent(agentId);
    setSessions((prev) => prev.map((x) => (x.id === sessionId ? { ...x, agentId } : x)));
    await syncModels(client, { sessionId, agentId });
  };

  const handleRespondApproval = async (
    approval: PendingApproval,
    decision: string,
    optionId?: string,
    answer?: string
  ) => {
    if (!agentClientRef.current) return;
    if (approval.kind === 'question') {
      await agentClientRef.current.request(
        'respond_question',
        {
          requestId: approval.id,
          sessionId: approval.sessionId,
          answer: answer ?? decision,
          optionId,
        },
        true
      );
    } else {
      await agentClientRef.current.request(
        'respond_permission',
        {
          requestId: approval.id,
          sessionId: approval.sessionId,
          decision,
          optionId,
        },
        true
      );
    }
    setApprovals((prev) => prev.filter((a) => a.id !== approval.id));
  };

  const registerTermOutput = useCallback((cb: (sid: string, data: string) => void) => {
    termOutputCbRef.current = cb;
  }, []);

  if (!creds || showPairingForm) {
    return (
      <div class="app-shell">
        <div class="top-bar">
          <div class="top-title">
            <span class="status-dot dot-unpaired" />
            <span>Forge ADE Remote</span>
          </div>
        </div>
        <PairingView
          initialCreds={creds}
          error={agentError}
          onPair={handlePair}
          onCancel={creds ? () => setShowPairingForm(false) : undefined}
        />
      </div>
    );
  }

  const hasGlassSurface = Boolean(
    theme &&
      (theme.glassEnabled ||
        (theme.hasBackgroundImage && theme.backgroundKind === 'image') ||
        theme.backgroundKind === 'preset')
  );

  const glowA = theme?.colors?.glowA || theme?.colors?.accent || '#58a6ff';
  const glowB = theme?.colors?.glowB || theme?.colors?.accent || '#58a6ff';

  const backgroundLayer =
    theme?.hasBackgroundImage && theme.backgroundKind === 'image' && bgImageUrl ? (
      <img
        class="theme-bg-layer theme-bg-img"
        src={bgImageUrl}
        alt=""
        aria-hidden="true"
        style={{
          opacity: theme.backgroundOpacity || 0.35,
          filter: `blur(${theme.backgroundBlur || 0}px)`,
        }}
      />
    ) : theme?.backgroundKind === 'preset' ? (
      <div
        class="theme-bg-layer theme-bg-glow"
        aria-hidden="true"
        style={{
          opacity: theme.backgroundOpacity > 0 ? theme.backgroundOpacity : 0.25,
          backgroundImage: `radial-gradient(circle at 18% 15%, ${withAlpha(glowA, 0.35)}, transparent 55%), radial-gradient(circle at 82% 80%, ${withAlpha(glowB, 0.28)}, transparent 58%)`,
        }}
      />
    ) : null;

  if (useDesktopShell) {
    return (
      <>
        {backgroundLayer}
        <DesktopShell
          creds={creds}
          agentState={agentState}
          agentError={agentError}
          termState={termState}
          role={role}
          hostInfo={hostInfo}
          protocolMismatch={protocolMismatch}
          resyncNotice={resyncNotice}
          onDismissResync={() => setResyncNotice(null)}
          messages={messages}
          isStreaming={isStreaming}
          approvals={approvals}
          ptySessions={ptySessions}
          sessions={sessions}
          projects={projects}
          models={models}
          activeModel={activeModel}
          agents={agents}
          activeAgent={activeAgent}
          activeSessionId={activeSessionId}
          historyLoading={historyLoading}
          termClient={termClientRef.current}
          onRegisterTermOutput={registerTermOutput}
          onSelectSession={handleSelectSession}
          onNewSession={handleNewSession}
          onDeleteSession={handleDeleteSession}
          onStopSession={handleStopSession}
          onRefreshSessions={() => void refreshSessions()}
          onSetModel={handleSetModel}
          onSetAgent={handleSetAgent}
          onSendPrompt={handleSendPrompt}
          onCancelTurn={handleCancelTurn}
          onRespondApproval={handleRespondApproval}
          onPair={handlePair}
          onSwitchHost={() => setShowPairingForm(true)}
          onForgetHost={handleForgetHost}
          onSwitchToMobile={() => setLayoutMode('mobile')}
          hasGlassTheme={hasGlassSurface}
        />
        <PetWidget
          creds={creds}
          pet={pet}
          role={role}
          mobile={false}
          isStreaming={isStreaming}
          onUpdatePet={setPet}
        />
      </>
    );
  }

  return (
    <>
      {backgroundLayer}
      <PetWidget
        creds={creds}
        pet={pet}
        role={role}
        mobile={true}
        isStreaming={isStreaming}
        onUpdatePet={setPet}
      />
      <div class={`app-shell${hasGlassSurface ? ' theme-glass' : ''}`}>
      <header class="top-bar">
        <div class="top-title">
          <span class={`status-dot dot-${agentState}`} />
          <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
            Forge ADE
          </span>
        </div>
        <div style={{ display: 'flex', alignItems: 'center', gap: '6px' }}>
          {isWideViewport && (
            <button
              class="btn btn-sm"
              style={{ padding: '2px 7px', fontSize: '11px' }}
              onClick={() => setLayoutMode('desktop')}
              title="Switch to 1:1 Desktop View"
            >
              Desktop
            </button>
          )}
          <span class={`badge ${role === 'full_control' ? 'badge-green' : 'badge-amber'}`}>
            {role}
          </span>
          <span class="badge">{agentState}</span>
        </div>
      </header>

      {protocolMismatch && (
        <div class="banner banner-warn">
          <span>
            Protocol version mismatch: host is v{hostInfo?.protocolVersion ?? '?'}, PWA expects v
            {EXPECTED_PROTOCOL_VERSION}. Some features may behave unexpectedly.
          </span>
        </div>
      )}

      {agentError && (
        <div class="banner banner-error">
          <span>{agentError}</span>
          <button class="btn btn-sm" onClick={() => setShowPairingForm(true)}>
            Switch Host
          </button>
        </div>
      )}

      {resyncNotice && (
        <div class="banner banner-warn">
          <span>{resyncNotice}</span>
          <button class="btn btn-sm" onClick={() => setResyncNotice(null)}>
            Dismiss
          </button>
        </div>
      )}

      <ApprovalBannerAndModal
        approvals={approvals}
        role={role}
        onRespond={handleRespondApproval}
      />

      <main class="main-content">
        {activeTab === 'chat' && (
          <ChatView
            creds={creds}
            bots={bots}
            messages={messages}
            sessions={sessions}
            projects={projects}
            models={models}
            agents={agents}
            activeSessionId={activeSessionId}
            activeModel={activeModel}
            activeAgent={activeAgent}
            historyLoading={historyLoading}
            onSelectSession={handleSelectSession}
            onNewSession={handleNewSession}
            onDeleteSession={handleDeleteSession}
            onStopSession={handleStopSession}
            onSetModel={handleSetModel}
            onSetAgent={handleSetAgent}
            onOpenSessions={() => {
              void refreshSessions();
              void fetchBots(creds).then(setBots).catch(() => {});
            }}
            onFetchModelsForAgent={(agentId) =>
              fetchModelsForAgent(creds, activeSessionId, agentId)
            }
            role={role}
            connected={agentState === 'connected'}
            isStreaming={isStreaming}
            onSendPrompt={handleSendPrompt}
            onCancelTurn={handleCancelTurn}
          />
        )}

        {activeTab === 'terminal' && (
          <TerminalView
            client={termClientRef.current}
            state={termState}
            sessions={ptySessions}
            role={role}
            onRegisterOutput={registerTermOutput}
          />
        )}

        {activeTab === 'files' && <FilesGitView creds={creds} role={role} />}

        {activeTab === 'board' && (
          <BoardSettingsView
            creds={creds}
            connectionState={agentState}
            role={role}
            hostInfo={hostInfo}
            protocolMismatch={protocolMismatch}
            onPair={handlePair}
            onSwitchHost={() => setShowPairingForm(true)}
            onForgetHost={handleForgetHost}
            onSelectSession={(sid) => {
              void handleSelectSession(sid);
              setActiveTab('chat');
            }}
            onPetUpdated={setPet}
          />
        )}
      </main>

      <nav class="tab-bar" aria-label="Primary navigation">
        <button
          class={`tab-btn ${activeTab === 'chat' ? 'active' : ''}`}
          onClick={() => setActiveTab('chat')}
        >
          {approvals.length > 0 && <span class="tab-dot" />}
          <span>Chat</span>
        </button>
        <button
          class={`tab-btn ${activeTab === 'terminal' ? 'active' : ''}`}
          onClick={() => setActiveTab('terminal')}
        >
          <span>Terminal</span>
        </button>
        <button
          class={`tab-btn ${activeTab === 'files' ? 'active' : ''}`}
          onClick={() => setActiveTab('files')}
        >
          <span>Files &amp; Git</span>
        </button>
        <button
          class={`tab-btn ${activeTab === 'board' ? 'active' : ''}`}
          onClick={() => setActiveTab('board')}
        >
          <span>Board</span>
        </button>
      </nav>
    </div>
    </>
  );
}
