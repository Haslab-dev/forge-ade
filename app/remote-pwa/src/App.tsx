import { useCallback, useEffect, useRef, useState } from 'preact/hooks';
import { ApprovalBannerAndModal } from './components/ApprovalModal';
import { BoardSettingsView } from './components/BoardSettingsView';
import { ChatView } from './components/ChatView';
import { FilesGitView } from './components/FilesGitView';
import { PairingView } from './components/PairingView';
import { TerminalView } from './components/TerminalView';
import { fetchInfo } from './lib/api';
import {
  clearCredentials,
  loadAndStripHashCredentials,
  saveCredentials,
} from './lib/auth';
import {
  EXPECTED_PROTOCOL_VERSION,
  type AgentEvent,
  type ChatMessage,
  type ConnectionState,
  type HostInfo,
  type PairingCredentials,
  type PendingApproval,
  type PermissionOption,
  type PtySessionInfo,
  type Role,
} from './lib/types';
import { AgentWsClient, TerminalWsClient } from './lib/ws-client';

type TabKey = 'chat' | 'terminal' | 'files' | 'board';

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

  const agentClientRef = useRef<AgentWsClient | null>(null);
  const termClientRef = useRef<TerminalWsClient | null>(null);
  const termOutputCbRef = useRef<((sid: string, data: string) => void) | null>(null);

  const handleAgentEvent = useCallback((ev: AgentEvent) => {
    const p = ev.payload;
    const t = ev.eventType;

    switch (t) {
      case 'agent:turn_start': {
        setIsStreaming(true);
        setMessages((prev) => [
          ...prev,
          {
            id: `asst_${Date.now()}_${ev.seq}`,
            role: 'assistant',
            content: '',
            streaming: true,
            timestamp: Date.now(),
          },
        ]);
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
        setMessages((prev) => {
          const last = prev[prev.length - 1];
          if (!last || last.role !== 'assistant') return prev;
          const existing = last.toolCalls ?? [];
          return [
            ...prev.slice(0, -1),
            {
              ...last,
              toolCalls: [...existing, { id: toolId, name, status: 'running' }],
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
      return;
    }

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
        setProtocolMismatch(mismatch);
        setHostInfo({
          protocolVersion: info.protocolVersion,
          role: info.role,
        });
        void fetchInfo(creds)
          .then((meta) => setHostInfo(meta))
          .catch(() => {});
      },
      onEvent: handleAgentEvent,
      onGap: (expectedSeq, latestSeq) => {
        setResyncNotice(`Event gap detected (${expectedSeq}..${latestSeq}); resyncing state.`);
        void fetchInfo(creds)
          .then((meta) => setHostInfo(meta))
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
      agentClient.disconnect();
      termClient.disconnect();
      agentClientRef.current = null;
      termClientRef.current = null;
    };
  }, [creds, handleAgentEvent]);

  const handlePair = (newCreds: PairingCredentials) => {
    const saved = saveCredentials(newCreds);
    setCreds(saved);
    setShowPairingForm(false);
    setAgentError(null);
    setMessages([]);
    setApprovals([]);
  };

  const handleForgetHost = () => {
    clearCredentials();
    setCreds(null);
    setHostInfo(null);
    setShowPairingForm(false);
    setMessages([]);
    setApprovals([]);
    setPtySessions([]);
  };

  const handleSendPrompt = async (text: string) => {
    if (!agentClientRef.current) throw new Error('Not connected');
    setMessages((prev) => [
      ...prev,
      {
        id: `user_${Date.now()}`,
        role: 'user',
        content: text,
        timestamp: Date.now(),
      },
    ]);
    await agentClientRef.current.request('send_prompt', { prompt: text }, true);
  };

  const handleCancelTurn = async () => {
    if (!agentClientRef.current) return;
    await agentClientRef.current.request('cancel', {}, true);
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

  return (
    <div class="app-shell">
      <header class="top-bar">
        <div class="top-title">
          <span class={`status-dot dot-${agentState}`} />
          <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
            Forge ADE
          </span>
        </div>
        <div style={{ display: 'flex', alignItems: 'center', gap: '6px' }}>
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
            messages={messages}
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

        {activeTab === 'files' && <FilesGitView creds={creds} />}

        {activeTab === 'board' && (
          <BoardSettingsView
            creds={creds}
            connectionState={agentState}
            role={role}
            hostInfo={hostInfo}
            protocolMismatch={protocolMismatch}
            onSwitchHost={() => setShowPairingForm(true)}
            onForgetHost={handleForgetHost}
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
  );
}
