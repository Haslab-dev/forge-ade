import { useCallback, useEffect, useMemo, useRef, useState } from 'preact/hooks';
import { fetchBots, fetchFileTree, fetchGitStatus, fetchModelsForAgent } from '../lib/api';
import type {
  AgentSessionSummary,
  AgentSummary,
  BotSummary,
  ChatMessage,
  ConnectionState,
  FileInfo,
  GitStatusResult,
  HostInfo,
  ModelSummary,
  PairingCredentials,
  PendingApproval,
  PtySessionInfo,
  Role,
} from '../lib/types';
import type { TerminalWsClient } from '../lib/ws-client';
import { ApprovalBannerAndModal } from './ApprovalModal';
import { BoardSettingsView } from './BoardSettingsView';
import { BotAvatar } from './BotAvatar';
import { BotInspectorPanel } from './BotInspectorPanel';
import { ChatView } from './ChatView';
import { DesktopCanvasPane } from './DesktopCanvasPane';
import { DesktopEditorPane, type OpenEditorTab } from './DesktopEditorPane';
import { DesktopGitView } from './DesktopGitView';
import { NewBotModal } from './NewBotModal';
import {
  IconArrowLeft,
  IconArrowRight,
  IconClock,
  IconCode,
  IconColumns,
  IconFolder,
  IconGitBranch,
  IconKanban,
  IconPanelLeft,
  IconPanelRight,
  IconPlus,
  IconSearch,
  IconSettings,
  IconSmartphone,
  IconTerminal,
} from './DesktopIcons';
import { DesktopSettingsScreen, type SettingsSectionId } from './DesktopSettingsScreen';
import { TerminalView } from './TerminalView';

export type DesktopMode = 'agent' | 'editor' | 'canvas' | 'board' | 'git';

export interface DesktopShellProps {
  creds: PairingCredentials;
  agentState: ConnectionState;
  agentError: string | null;
  termState: ConnectionState;
  role: Role;
  hostInfo: HostInfo | null;
  protocolMismatch: boolean;
  resyncNotice: string | null;
  onDismissResync: () => void;
  messages: ChatMessage[];
  isStreaming: boolean;
  approvals: PendingApproval[];
  ptySessions: PtySessionInfo[];
  sessions: AgentSessionSummary[];
  projects: string[];
  models: ModelSummary[];
  activeModel: string;
  agents: AgentSummary[];
  activeAgent: string;
  activeSessionId: string;
  historyLoading: boolean;
  termClient: TerminalWsClient | null;
  onRegisterTermOutput: (cb: (sid: string, data: string) => void) => void;
  onSelectSession: (id: string) => Promise<void>;
  onNewSession: (projectName?: string) => Promise<void>;
  onDeleteSession: (id: string) => Promise<void>;
  onStopSession: (id: string) => Promise<void>;
  onRefreshSessions: () => void;
  onSetModel: (modelId: string) => Promise<void>;
  onSetAgent: (agentId: string) => Promise<void>;
  onSendPrompt: (text: string) => Promise<void>;
  onCancelTurn: () => Promise<void>;
  onRespondApproval: (
    approval: PendingApproval,
    decision: string,
    optionId?: string,
    answer?: string
  ) => Promise<void>;
  onPair: (next: PairingCredentials) => void;
  onSwitchHost: () => void;
  onForgetHost: () => void;
  onSwitchToMobile?: () => void;
  hasGlassTheme?: boolean;
}

export function DesktopShell(props: DesktopShellProps) {
  const {
    creds,
    agentState,
    agentError,
    termState,
    role,
    hostInfo,
    protocolMismatch,
    resyncNotice,
    onDismissResync,
    messages,
    isStreaming,
    approvals,
    ptySessions,
    sessions,
    projects,
    models,
    activeModel,
    agents,
    activeAgent,
    activeSessionId,
    historyLoading,
    termClient,
    onRegisterTermOutput,
    onSelectSession,
    onNewSession,
    onDeleteSession,
    onStopSession,
    onRefreshSessions,
    onSetModel,
    onSetAgent,
    onSendPrompt,
    onCancelTurn,
    onRespondApproval,
    onPair,
    onSwitchHost,
    onForgetHost,
    onSwitchToMobile,
    hasGlassTheme,
  } = props;

  const [mode, setMode] = useState<DesktopMode>('agent');
  const [showLeftSidebar, setShowLeftSidebar] = useState(true);
  const [showRightDrawer, setShowRightDrawer] = useState(false);
  const [showBottomTerminal, setShowBottomTerminal] = useState(false);
  const [splitOpen, setSplitOpen] = useState(false);
  const [expandedProjectLists, setExpandedProjectLists] = useState<Record<string, boolean>>({});

  const [settingsOpen, setSettingsOpen] = useState(false);
  const [settingsSection, setSettingsSection] = useState<SettingsSectionId>('general');
  const [searchQuery, setSearchQuery] = useState('');
  const [modeMenuOpen, setModeMenuOpen] = useState(false);
  const modeMenuRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!modeMenuOpen) return;
    const onDown = (e: MouseEvent) => {
      if (modeMenuRef.current && !modeMenuRef.current.contains(e.target as Node)) {
        setModeMenuOpen(false);
      }
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setModeMenuOpen(false);
    };
    document.addEventListener('mousedown', onDown);
    window.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onDown);
      window.removeEventListener('keydown', onKey);
    };
  }, [modeMenuOpen]);

  const [leftWidth, setLeftWidth] = useState(260);
  const [rightWidth, setRightWidth] = useState(280);
  const [bottomHeight, setBottomHeight] = useState(240);

  const [openTabs, setOpenTabs] = useState<string[]>([]);
  const [collapsedProjects, setCollapsedProjects] = useState<Record<string, boolean>>({});
  const [botsCollapsed, setBotsCollapsed] = useState(false);

  // Editor state
  const [editorTabs, setEditorTabs] = useState<OpenEditorTab[]>([]);
  const [activeEditorPath, setActiveEditorPath] = useState('');

  // Right drawer state
  const [drawerTab, setDrawerTab] = useState<'files' | 'git' | 'bot'>('files');
  const [fileTree, setFileTree] = useState<FileInfo[]>([]);
  const [expandedDirs, setExpandedDirs] = useState<Record<string, boolean>>({});
  const [gitStatus, setGitStatus] = useState<GitStatusResult | null>(null);
  const [bots, setBots] = useState<BotSummary[]>([]);
  const [selectedBotId, setSelectedBotId] = useState<string>('');
  const [showNewBotModal, setShowNewBotModal] = useState(false);

  // Keep activeSessionId in openTabs
  useEffect(() => {
    if (!activeSessionId) return;
    setOpenTabs((prev) => (prev.includes(activeSessionId) ? prev : [...prev, activeSessionId]));
  }, [activeSessionId]);

  const refreshExplorerAndGit = useCallback(async () => {
    try {
      const [tree, git, botList] = await Promise.all([
        fetchFileTree(creds).catch(() => []),
        fetchGitStatus(creds).catch(() => null),
        fetchBots(creds).catch(() => []),
      ]);
      setFileTree(tree);
      if (git) setGitStatus(git);
      setBots(botList);
    } catch {
      // ignore
    }
  }, [creds]);

  const refreshBots = useCallback(() => {
    void fetchBots(creds).then(setBots).catch(() => {});
    onRefreshSessions();
  }, [creds, onRefreshSessions]);

  useEffect(() => {
    void refreshExplorerAndGit();
  }, [refreshExplorerAndGit]);

  const openFileInEditor = useCallback(
    (path: string) => {
      setEditorTabs((prev) => {
        if (prev.some((t) => t.path === path)) return prev;
        return [...prev, { path, content: '', savedContent: '', loading: true }];
      });
      setActiveEditorPath(path);
      if (mode === 'agent') {
        setSplitOpen(true);
      } else if (mode !== 'editor') {
        setMode('editor');
      }
    },
    [mode]
  );

  const closeEditorTab = useCallback(
    (path: string) => {
      setEditorTabs((prev) => {
        const next = prev.filter((t) => t.path !== path);
        if (activeEditorPath === path) {
          setActiveEditorPath(next[next.length - 1]?.path ?? '');
        }
        return next;
      });
    },
    [activeEditorPath]
  );

  // Resize drag helpers
  const dragRef = useRef<{ kind: 'left' | 'right' | 'bottom'; start: number; orig: number } | null>(
    null
  );

  useEffect(() => {
    const onMove = (e: MouseEvent) => {
      if (!dragRef.current) return;
      const { kind, start, orig } = dragRef.current;
      if (kind === 'left') {
        setLeftWidth(Math.max(200, Math.min(440, orig + (e.clientX - start))));
      } else if (kind === 'right') {
        setRightWidth(Math.max(220, Math.min(480, orig - (e.clientX - start))));
      } else if (kind === 'bottom') {
        setBottomHeight(Math.max(130, Math.min(520, orig - (e.clientY - start))));
      }
    };
    const onUp = () => {
      dragRef.current = null;
    };
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
    return () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
    };
  }, []);

  const botSessions = useMemo(
    () => sessions.filter((s) => Boolean(s.botId) || s.projectName === 'Bots'),
    [sessions]
  );

  const groupedSessions = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    const normProj = (name?: string) => {
      const t = (name || '').trim();
      if (!t || t.toLowerCase() === 'general') return 'General';
      return t;
    };
    const tsOf = (s: AgentSessionSummary) =>
      typeof s.updatedAt === 'number'
        ? s.updatedAt < 1e12
          ? s.updatedAt * 1000
          : s.updatedAt
        : typeof s.updatedAt === 'string'
        ? Date.parse(s.updatedAt) || 0
        : 0;
    const map = new Map<string, AgentSessionSummary[]>();
    for (const p of projects) {
      const np = normProj(p);
      if (np && np !== 'Bots') map.set(np, []);
    }
    const botHomeIds = new Set(bots.map((b) => b.homeSessionId).filter((id): id is string => Boolean(id)));
    for (const s of sessions) {
      if (s.botId || s.projectName === 'Bots' || botHomeIds.has(s.id)) continue;
      if (q && !(s.title || '').toLowerCase().includes(q) && !(s.projectName || '').toLowerCase().includes(q)) {
        continue;
      }
      const group = normProj(s.projectName);
      const arr = map.get(group) ?? [];
      arr.push(s);
      map.set(group, arr);
    }
    for (const list of map.values()) {
      list.sort((a, b) => tsOf(b) - tsOf(a));
    }
    return Array.from(map.entries()).filter(([, list]) => list.length > 0);
  }, [sessions, projects, searchQuery]);

  const workspaceName = useMemo(() => {
    const ws = hostInfo?.workspace;
    if (!ws) return 'Workspace';
    return ws.split('/').filter(Boolean).pop() || ws;
  }, [hostInfo?.workspace]);

  const cycleSession = (delta: number) => {
    if (openTabs.length <= 1) return;
    const idx = openTabs.indexOf(activeSessionId);
    const nextIdx = (idx + delta + openTabs.length) % openTabs.length;
    void onSelectSession(openTabs[nextIdx]);
  };

  const closeSessionTab = (id: string) => {
    setOpenTabs((prev) => {
      const next = prev.filter((x) => x !== id);
      if (activeSessionId === id && next.length > 0) {
        void onSelectSession(next[next.length - 1]);
      }
      return next;
    });
  };

  const openSettings = (sec: SettingsSectionId = 'general') => {
    setSettingsSection(sec);
    setSettingsOpen(true);
  };

  const renderTreeNodes = (nodes: FileInfo[], depth = 0) => {
    return nodes.map((node) => {
      const isExpanded = !!expandedDirs[node.path];
      return (
        <div key={node.path}>
          <div
            class={`dt-tree-row ${activeEditorPath === node.path ? 'active' : ''}`}
            style={{ paddingLeft: `${8 + depth * 14}px` }}
            onClick={() => {
              if (node.isDir) {
                setExpandedDirs((prev) => ({ ...prev, [node.path]: !prev[node.path] }));
              } else {
                openFileInEditor(node.path);
              }
            }}
            title={node.path}
          >
            <span style={{ opacity: 0.7, fontSize: '10px', width: '10px', textAlign: 'center' }}>
              {node.isDir ? (isExpanded ? '▾' : '▸') : '·'}
            </span>
            <span style={{ overflow: 'hidden', textOverflow: 'ellipsis' }}>{node.name}</span>
          </div>
          {node.isDir && isExpanded && node.children && renderTreeNodes(node.children, depth + 1)}
        </div>
      );
    });
  };

  const activeBot = useMemo(() => {
    const curSess = sessions.find((s) => s.id === activeSessionId);
    if (curSess?.botId) {
      return bots.find((b) => b.id === curSess.botId) ?? bots[0] ?? null;
    }
    if (selectedBotId) {
      return bots.find((b) => b.id === selectedBotId) ?? bots[0] ?? null;
    }
    return bots[0] ?? null;
  }, [bots, sessions, activeSessionId, selectedBotId]);

  const dirtyGitCount =
    (gitStatus?.staged?.length ?? 0) +
    (gitStatus?.unstaged?.length ?? 0) +
    (gitStatus?.untracked?.length ?? 0);

  return (
    <div class={`desktop-shell ${hasGlassTheme ? 'theme-glass' : ''}`}>
      {settingsOpen && (
        <DesktopSettingsScreen
          creds={creds}
          connectionState={agentState}
          role={role}
          hostInfo={hostInfo}
          models={models}
          activeModel={activeModel}
          agents={agents}
          activeAgent={activeAgent}
          initialSection={settingsSection}
          onClose={() => setSettingsOpen(false)}
          onSetModel={onSetModel}
          onSetAgent={onSetAgent}
          onSwitchHost={onSwitchHost}
          onForgetHost={onForgetHost}
        />
      )}

      {showNewBotModal && (
        <NewBotModal
          creds={creds}
          onClose={() => setShowNewBotModal(false)}
          onCreated={(bot) => {
            setSelectedBotId(bot.id);
            refreshBots();
            void onSelectSession(`bot:${bot.id}`);
            setDrawerTab('bot');
            setShowRightDrawer(true);
          }}
        />
      )}

      {/* Full-height 3-column Body (Left Sidebar starts at top 0 just like sidebar.go!) */}
      <div class="dt-body">
        {showLeftSidebar && (
          <>
            <aside class="dt-sidebar" style={{ width: `${leftWidth}px` }}>
              {/* Top Sidebar Strip (40px): ForgeADE wordmark + Hide Sidebar */}
              <div class="dt-sidebar-hdr">
                <span>ForgeADE</span>
                <button
                  class="dt-icon-btn"
                  title="Hide Sidebar"
                  onClick={() => setShowLeftSidebar(false)}
                >
                  <IconPanelLeft size={15} />
                </button>
              </div>

              {/* Quick Nav Cluster: Search + Tasks + Automations + Source Control */}
              <div class="dt-sidebar-nav">
                <div class="dt-search-box">
                  <IconSearch size={13} />
                  <input
                    type="text"
                    placeholder="Search sessions..."
                    value={searchQuery}
                    onInput={(e) => setSearchQuery((e.target as HTMLInputElement).value)}
                  />
                  {searchQuery && (
                    <button
                      class="dt-session-tab-close"
                      onClick={() => setSearchQuery('')}
                      title="Clear search"
                    >
                      ×
                    </button>
                  )}
                </div>

                <button
                  class={`dt-nav-row ${mode === 'board' ? 'active' : ''}`}
                  onClick={() => setMode('board')}
                >
                  <span class="dt-nav-row-left">
                    <IconKanban size={14} />
                    <span>Tasks</span>
                  </span>
                </button>
                <button
                  class="dt-nav-row"
                  onClick={() => openSettings('automations')}
                >
                  <span class="dt-nav-row-left">
                    <IconClock size={14} />
                    <span>Automations</span>
                  </span>
                </button>
              </div>

              {/* Collapsible Bots section matching sidebar.go */}
              {(bots.length > 0 || botSessions.length > 0 || role === 'full_control') && (
                <div class="dt-bots-section">
                  <div
                    class="dt-projects-hdr"
                    style={{ padding: '4px 10px', cursor: 'pointer' }}
                    onClick={() => setBotsCollapsed((v) => !v)}
                  >
                    <span>{botsCollapsed ? '▸' : '▾'} Bots</span>
                    {role === 'full_control' && (
                      <button
                        class="dt-icon-btn"
                        style={{ width: '20px', height: '20px' }}
                        title="Create New Bot"
                        onClick={(e) => {
                          e.stopPropagation();
                          setShowNewBotModal(true);
                        }}
                      >
                        <IconPlus size={12} />
                      </button>
                    )}
                  </div>
                  {!botsCollapsed &&
                    (bots.length > 0
                      ? bots.map((b) => {
                          const targetSessionId = b.homeSessionId || `bot:${b.id}`;
                          const active =
                            (activeSessionId === targetSessionId ||
                              sessions.find((s) => s.id === activeSessionId)?.botId === b.id) &&
                            mode === 'agent';
                          return (
                            <div
                              key={b.id}
                              class={`dt-bot-row ${active ? 'active' : ''}`}
                              onClick={() => {
                                setSelectedBotId(b.id);
                                setDrawerTab('bot');
                                setShowRightDrawer(true);
                                void onSelectSession(targetSessionId);
                                setMode('agent');
                              }}
                            >
                              <BotAvatar creds={creds} avatar={b.avatar} name={b.name} size={24} radius={6} />
                              <div style={{ minWidth: 0, flex: 1 }}>
                                <div style={{ fontSize: '12px', fontWeight: 600, color: 'var(--text)', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                                  {b.name}
                                </div>
                                <div style={{ fontSize: '10.5px', color: 'var(--text-muted)' }}>
                                  {b.role || 'Assistant'}
                                </div>
                              </div>
                              {b.runningTasks > 0 ? (
                                <span class="dt-nav-badge" style={{ color: 'var(--accent)' }}>
                                  {b.runningTasks}
                                </span>
                              ) : b.paused ? (
                                <span class="dt-nav-badge">Paused</span>
                              ) : null}
                            </div>
                          );
                        })
                      : botSessions.map((b) => {
                          const label = b.botName || b.title || 'Bot';
                          const active = b.id === activeSessionId && mode === 'agent';
                          return (
                            <div
                              key={b.id}
                              class={`dt-bot-row ${active ? 'active' : ''}`}
                              onClick={() => {
                                void onSelectSession(b.id);
                                setMode('agent');
                              }}
                            >
                              <BotAvatar creds={creds} name={label} size={24} radius={6} />
                              <div style={{ minWidth: 0, flex: 1 }}>
                                <div style={{ fontSize: '12px', fontWeight: 600, color: 'var(--text)', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                                  {label}
                                </div>
                                <div style={{ fontSize: '10.5px', color: 'var(--text-muted)' }}>Assistant</div>
                              </div>
                            </div>
                          );
                        }))}
                </div>
              )}

              {/* Projects & Sessions */}
              <div class="dt-projects-hdr">
                <span>Projects</span>
                <button
                  class="dt-icon-btn"
                  style={{ width: '22px', height: '22px' }}
                  title="New Task"
                  onClick={() => {
                    const curProj = sessions.find((s) => s.id === activeSessionId)?.projectName;
                    void onNewSession(curProj);
                    setMode('agent');
                  }}
                >
                  <IconPlus size={13} />
                </button>
              </div>

              <div class="dt-sidebar-scroll">
                {groupedSessions.map(([projName, list]) => {
                  const isCollapsed = !!collapsedProjects[projName];
                  const showAll = !!expandedProjectLists[projName];
                  const visibleList = showAll ? list : list.slice(0, 6);
                  const hiddenCount = Math.max(0, list.length - visibleList.length);
                  const badgeLetter = projName.charAt(0).toUpperCase() || 'P';
                  const badgeColor =
                    projName === 'General' ? '#2f855a' : '#2b6cb0';
                  return (
                    <div key={projName} class="dt-proj-card">
                      <div
                        class="dt-proj-title"
                        onClick={() =>
                          setCollapsedProjects((p) => ({ ...p, [projName]: !p[projName] }))
                        }
                      >
                        <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px' }}>
                          <span style={{ fontSize: '10px', opacity: 0.7 }}>{isCollapsed ? '▸' : '▾'}</span>
                          <span class="dt-proj-badge" style={{ background: badgeColor }}>
                            {badgeLetter}
                          </span>
                          <span style={{ color: 'var(--text)', textTransform: 'none', fontSize: '12px' }}>
                            {projName}
                          </span>
                        </span>
                        <button
                          class="dt-icon-btn"
                          style={{ width: '18px', height: '18px' }}
                          title={`New chat in ${projName}`}
                          onClick={(e) => {
                            e.stopPropagation();
                            void onNewSession(projName);
                            setMode('agent');
                          }}
                        >
                          <IconPlus size={12} />
                        </button>
                      </div>
                      {!isCollapsed && (
                        <>
                          {visibleList.map((s) => {
                            const rawTs =
                              typeof s.updatedAt === 'number'
                                ? s.updatedAt < 1e12
                                  ? s.updatedAt * 1000
                                  : s.updatedAt
                                : typeof s.updatedAt === 'string'
                                ? Date.parse(s.updatedAt)
                                : NaN;
                            const ageMin = Number.isFinite(rawTs)
                              ? Math.max(0, Math.floor((Date.now() - rawTs) / 60000))
                              : null;
                            const ageLabel =
                              ageMin === null
                                ? ''
                                : ageMin < 60
                                ? `${ageMin}m`
                                : ageMin < 1440
                                ? `${Math.floor(ageMin / 60)}h`
                                : `${Math.floor(ageMin / 1440)}d`;
                            return (
                              <div
                                key={s.id}
                                class={`dt-sess-row ${s.id === activeSessionId && mode === 'agent' ? 'active' : ''}`}
                                onClick={() => {
                                  void onSelectSession(s.id);
                                  setMode('agent');
                                }}
                              >
                                <span
                                  style={{
                                    width: '6px',
                                    height: '6px',
                                    borderRadius: '50%',
                                    background: s.status === 'running' ? 'var(--accent)' : 'var(--text-muted)',
                                    opacity: s.status === 'running' ? 1 : 0.45,
                                    flexShrink: 0,
                                  }}
                                />
                                <span class="dt-sess-title">{s.title || `Chat ${s.id.slice(0, 6)}`}</span>
                                {ageLabel && (
                                  <span style={{ fontSize: '10.5px', color: 'var(--text-muted)', flexShrink: 0 }}>
                                    {ageLabel}
                                  </span>
                                )}
                                {role === 'full_control' && (
                                  <button
                                    class="dt-sess-del"
                                    title="Delete session"
                                    onClick={(e) => {
                                      e.stopPropagation();
                                      void onDeleteSession(s.id);
                                    }}
                                  >
                                    ×
                                  </button>
                                )}
                              </div>
                            );
                          })}
                          {hiddenCount > 0 && (
                            <button
                              class="dt-show-more"
                              onClick={() =>
                                setExpandedProjectLists((prev) => ({ ...prev, [projName]: true }))
                              }
                            >
                              Show more ({hiddenCount})
                            </button>
                          )}
                        </>
                      )}
                    </div>
                  );
                })}
              </div>

              {/* Sidebar Footer: Compact icon strip matching sidebar.go */}
              <div class="dt-sidebar-footer" style={{ flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' }}>
                <div style={{ display: 'flex', alignItems: 'center', gap: '4px' }}>
                  <button
                    class="dt-icon-btn"
                    title="Settings"
                    onClick={() => openSettings('general')}
                  >
                    <IconSettings size={14} />
                  </button>
                  <button
                    class={`dt-icon-btn ${showRightDrawer ? 'active' : ''}`}
                    title="Explore project files"
                    onClick={() => setShowRightDrawer((v) => !v)}
                  >
                    <IconFolder size={14} />
                  </button>
                  <button
                    class={`dt-icon-btn ${mode === 'git' ? 'active' : ''}`}
                    title="Source Control"
                    onClick={() => setMode('git')}
                  >
                    <IconGitBranch size={14} />
                  </button>
                </div>
                <span style={{ fontSize: '10.5px', color: 'var(--text-muted)' }}>
                  {gitStatus?.branch || 'main'}{dirtyGitCount > 0 ? ` · ${dirtyGitCount}` : ''}
                </span>
              </div>
            </aside>

            <div
              class="dt-resize-v"
              onMouseDown={(e) => {
                dragRef.current = { kind: 'left', start: e.clientX, orig: leftWidth };
              }}
            />
          </>
        )}

        {/* Right Side of Sidebar: Header + Main Content + Bottom Terminal + Optional StatusBar */}
        <div class="dt-center-col">
          {/* Top Header Bar (40px) matching header.go */}
          <header class="dt-header">
            <div class="dt-header-left">
              {!showLeftSidebar && (
                <button
                  class="dt-icon-btn"
                  title="Show Sidebar"
                  onClick={() => setShowLeftSidebar(true)}
                >
                  <IconPanelLeft size={15} />
                </button>
              )}
              <button class="dt-icon-btn" title="Previous Tab" onClick={() => cycleSession(-1)}>
                <IconArrowLeft size={14} />
              </button>
              <button class="dt-icon-btn" title="Next Tab" onClick={() => cycleSession(1)}>
                <IconArrowRight size={14} />
              </button>

              {mode !== 'agent' && (
                <div class="dt-project-pill" title={hostInfo?.workspace || 'Remote Host'}>
                  <IconFolder size={13} />
                  <span>{workspaceName}</span>
                </div>
              )}

              {mode === 'agent' ? (
                <div class="dt-tab-strip">
                  {openTabs.map((id) => {
                    const s = sessions.find((x) => x.id === id);
                    const tabBot = bots.find((b) => (s?.botId && b.id === s.botId) || b.homeSessionId === id);
                    const rawTitle = s?.title || `Chat ${id.slice(0, 6)}`;
                    const title =
                      tabBot && (id === tabBot.homeSessionId || rawTitle.endsWith(' · Home'))
                        ? tabBot.name
                        : rawTitle;
                    const active = id === activeSessionId;
                    return (
                      <div
                        key={id}
                        class={`dt-session-tab ${active ? 'active' : ''}`}
                        onClick={() => void onSelectSession(id)}
                        title={title}
                      >
                        {s?.status === 'running' && (
                          <span
                            style={{
                              width: '6px',
                              height: '6px',
                              borderRadius: '50%',
                              background: 'var(--accent)',
                              flexShrink: 0,
                            }}
                          />
                        )}
                        {tabBot && (
                          <BotAvatar creds={creds} avatar={tabBot.avatar} name={tabBot.name} size={16} radius={4} />
                        )}
                        <span class="dt-session-tab-title">{title}</span>
                        <button
                          class="dt-session-tab-close"
                          onClick={(e) => {
                            e.stopPropagation();
                            closeSessionTab(id);
                          }}
                          aria-label={`Close ${title}`}
                        >
                          ×
                        </button>
                      </div>
                    );
                  })}
                  <button
                    class="dt-icon-btn"
                    title="New Agent Chat"
                    onClick={() => {
                      const curProj = sessions.find((s) => s.id === activeSessionId)?.projectName;
                      void onNewSession(curProj);
                    }}
                  >
                    <IconPlus size={14} />
                  </button>
                </div>
              ) : (
                <button
                  class="btn btn-sm"
                  style={{ height: '24px', borderRadius: '999px', padding: '0 10px', fontSize: '11px' }}
                  onClick={() => setMode('agent')}
                >
                  ← Agent Chat
                </button>
              )}
            </div>

            <div class="dt-header-right">
              {(approvals.length > 0 || isStreaming) && (
                <button
                  class={`dt-live-pill ${approvals.length > 0 ? 'approval' : 'working'}`}
                  onClick={() => setMode('agent')}
                >
                  <span>●</span>
                  <span>{approvals.length > 0 ? `Approval (${approvals.length})` : 'Agent working…'}</span>
                </button>
              )}

              {mode === 'agent' && (
                <button
                  class={`dt-icon-btn ${splitOpen ? 'active' : ''}`}
                  title="Toggle Split Pane (Chat + Editor)"
                  onClick={() => setSplitOpen((v) => !v)}
                >
                  <IconColumns size={14} />
                </button>
              )}

              <div class="dt-mode-dropdown-wrap" ref={modeMenuRef}>
                <button
                  class="dt-icon-btn"
                  style={{ width: 'auto', padding: '0 8px', gap: '5px', fontSize: '11.5px', fontWeight: 500 }}
                  title="Switch Workspace Mode"
                  onClick={() => setModeMenuOpen((v) => !v)}
                >
                  <IconCode size={13} />
                  <span>
                    {mode === 'agent'
                      ? 'Chat'
                      : mode === 'editor'
                      ? 'Editor'
                      : mode === 'canvas'
                      ? 'Canvas'
                      : mode === 'git'
                      ? 'Git'
                      : 'Board'}
                  </span>
                  <span style={{ fontSize: '10px', opacity: 0.7 }}>▾</span>
                </button>
                {modeMenuOpen && (
                  <div class="dt-mode-dropdown-menu">
                    <button
                      class={`dt-nav-row ${mode === 'agent' ? 'active' : ''}`}
                      onClick={() => { setMode('agent'); setModeMenuOpen(false); }}
                    >
                      <span>Agent Chat Mode</span>
                    </button>
                    <button
                      class={`dt-nav-row ${mode === 'editor' ? 'active' : ''}`}
                      onClick={() => {
                        setMode('editor');
                        setModeMenuOpen(false);
                        if (editorTabs.length === 0) {
                          setShowRightDrawer(true);
                          setDrawerTab('files');
                        }
                      }}
                    >
                      <span>Editor Mode</span>
                    </button>
                    <button
                      class={`dt-nav-row ${mode === 'canvas' ? 'active' : ''}`}
                      onClick={() => { setMode('canvas'); setModeMenuOpen(false); }}
                    >
                      <span>Canvas Mode</span>
                    </button>
                    <button
                      class={`dt-nav-row ${mode === 'git' ? 'active' : ''}`}
                      onClick={() => { setMode('git'); setModeMenuOpen(false); }}
                    >
                      <span>Source Control{dirtyGitCount > 0 ? ` (${dirtyGitCount})` : ''}</span>
                    </button>
                    <button
                      class={`dt-nav-row ${mode === 'board' ? 'active' : ''}`}
                      onClick={() => { setMode('board'); setModeMenuOpen(false); }}
                    >
                      <span>Tasks Board</span>
                    </button>
                  </div>
                )}
              </div>

              <button
                class={`dt-remote-live-pill ${agentState === 'connected' ? '' : 'offline'}`}
                title={`Remote Host (${role}) — Click for Remote Settings`}
                onClick={() => openSettings('remote')}
              >
                <span
                  class={`dot ${
                    agentState === 'connected' ? 'dot-ok' : agentState === 'connecting' ? 'dot-warn' : 'dot-err'
                  }`}
                />
                <span>{agentState === 'connected' ? 'Remote: Live' : `Remote: ${agentState}`}</span>
              </button>

              {onSwitchToMobile && (
                <button class="dt-icon-btn" title="Switch to Mobile Layout" onClick={onSwitchToMobile}>
                  <IconSmartphone size={14} />
                </button>
              )}

              <button
                class="dt-icon-btn"
                title="Settings (⌘,)"
                onClick={() => openSettings('general')}
              >
                <IconSettings size={14} />
              </button>

              <button
                class={`dt-icon-btn ${showBottomTerminal ? 'active' : ''}`}
                title="Toggle Bottom Terminal"
                onClick={() => setShowBottomTerminal((v) => !v)}
              >
                <IconTerminal size={14} />
              </button>

              <button
                class={`dt-icon-btn ${showRightDrawer ? 'active' : ''}`}
                title="Toggle Right Drawer"
                onClick={() => setShowRightDrawer((v) => !v)}
              >
                <IconPanelRight size={15} />
              </button>
            </div>
          </header>

          {protocolMismatch && (
            <div class="banner banner-warn">
              <span>
                Protocol version mismatch: host is v{hostInfo?.protocolVersion ?? '?'}, web client expects
                latest.
              </span>
            </div>
          )}

          {agentError && (
            <div class="banner banner-error">
              <span>{agentError}</span>
              <button class="btn btn-sm" onClick={onSwitchHost}>
                Switch Host
              </button>
            </div>
          )}

          {resyncNotice && (
            <div class="banner banner-warn">
              <span>{resyncNotice}</span>
              <button class="btn btn-sm" onClick={onDismissResync}>
                Dismiss
              </button>
            </div>
          )}

          <ApprovalBannerAndModal approvals={approvals} role={role} onRespond={onRespondApproval} />

          {/* Main Panes + Right Drawer */}
          <div class="dt-body">
            <div class="dt-center-col">
              <div class="dt-main-panes">
                {mode === 'agent' && (
                  <>
                    <div class="dt-pane" style={{ position: 'relative' }}>
                      {!showRightDrawer && (
                        <button
                          class="dt-floating-status-pill"
                          title="Open Workspace Status & Files"
                          onClick={() => {
                            setDrawerTab(dirtyGitCount > 0 ? 'git' : 'files');
                            setShowRightDrawer(true);
                          }}
                        >
                          <span style={{ color: 'var(--text)' }}>Status</span>
                          {dirtyGitCount > 0 && (
                            <span style={{ color: 'var(--amber)' }}>±{dirtyGitCount}</span>
                          )}
                        </button>
                      )}
                      <ChatView
                        messages={messages}
                        sessions={sessions}
                        projects={projects}
                        models={models}
                        agents={agents}
                        activeSessionId={activeSessionId}
                        activeModel={activeModel}
                        activeAgent={activeAgent}
                        historyLoading={historyLoading}
                        onSelectSession={onSelectSession}
                        onNewSession={onNewSession}
                        onDeleteSession={onDeleteSession}
                        onStopSession={onStopSession}
                        onSetModel={onSetModel}
                        onSetAgent={onSetAgent}
                        onOpenSessions={onRefreshSessions}
                        onFetchModelsForAgent={(agentId) =>
                          fetchModelsForAgent(creds, activeSessionId, agentId)
                        }
                        onOpenProviders={() => openSettings('models')}
                        desktopMode={true}
                        role={role}
                        connected={agentState === 'connected'}
                        isStreaming={isStreaming}
                        onSendPrompt={onSendPrompt}
                        onCancelTurn={onCancelTurn}
                      />
                    </div>
                    {splitOpen && (
                      <div class="dt-pane">
                        <DesktopEditorPane
                          creds={creds}
                          role={role}
                          tabs={editorTabs}
                          activePath={activeEditorPath}
                          onSelectTab={setActiveEditorPath}
                          onCloseTab={closeEditorTab}
                          onUpdateTabs={setEditorTabs}
                          onOpenInCanvas={(p) => {
                            setActiveEditorPath(p);
                            setMode('canvas');
                          }}
                        />
                      </div>
                    )}
                  </>
                )}

                {mode === 'editor' && (
                  <div class="dt-pane">
                    <DesktopEditorPane
                      creds={creds}
                      role={role}
                      tabs={editorTabs}
                      activePath={activeEditorPath}
                      onSelectTab={setActiveEditorPath}
                      onCloseTab={closeEditorTab}
                      onUpdateTabs={setEditorTabs}
                      onOpenInCanvas={(p) => {
                        setActiveEditorPath(p);
                        setMode('canvas');
                      }}
                    />
                  </div>
                )}

                {mode === 'canvas' && (
                  <div class="dt-pane">
                    <DesktopCanvasPane
                      creds={creds}
                      activeEditorPath={activeEditorPath}
                      onOpenInEditor={(p) => {
                        openFileInEditor(p);
                        setMode('editor');
                      }}
                      onAskAgent={(promptText) => {
                        setMode('agent');
                        void onSendPrompt(promptText);
                      }}
                    />
                  </div>
                )}

                {mode === 'git' && (
                  <div class="dt-pane">
                    <DesktopGitView creds={creds} role={role} onOpenFile={openFileInEditor} />
                  </div>
                )}

                {mode === 'board' && (
                  <div class="dt-pane" style={{ overflowY: 'auto' }}>
                    <BoardSettingsView
                      creds={creds}
                      connectionState={agentState}
                      role={role}
                      hostInfo={hostInfo}
                      protocolMismatch={protocolMismatch}
                      onPair={onPair}
                      onSwitchHost={onSwitchHost}
                      onForgetHost={onForgetHost}
                    />
                  </div>
                )}
              </div>

              {showBottomTerminal && (
                <>
                  <div
                    class="dt-resize-h"
                    onMouseDown={(e) => {
                      dragRef.current = { kind: 'bottom', start: e.clientY, orig: bottomHeight };
                    }}
                  />
                  <section class="dt-terminal-dock" style={{ height: `${bottomHeight}px` }}>
                    <div class="dt-terminal-hdr">
                      <span>Terminal ({ptySessions.length})</span>
                      <button
                        class="dt-icon-btn"
                        title="Close Terminal Panel"
                        onClick={() => setShowBottomTerminal(false)}
                      >
                        ×
                      </button>
                    </div>
                    <div style={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column' }}>
                      <TerminalView
                        client={termClient}
                        state={termState}
                        sessions={ptySessions}
                        role={role}
                        onRegisterOutput={onRegisterTermOutput}
                      />
                    </div>
                  </section>
                </>
              )}
            </div>

            {showRightDrawer && (
              <>
                <div
                  class="dt-resize-v"
                  onMouseDown={(e) => {
                    dragRef.current = { kind: 'right', start: e.clientX, orig: rightWidth };
                  }}
                />
                <aside class="dt-right-drawer" style={{ width: `${rightWidth}px` }}>
                  <div class="dt-drawer-tabs">
                    {activeBot && (
                      <button
                        class={`dt-mode-btn ${drawerTab === 'bot' ? 'active' : ''}`}
                        onClick={() => setDrawerTab('bot')}
                      >
                        Bot
                      </button>
                    )}
                    <button
                      class={`dt-mode-btn ${drawerTab === 'files' ? 'active' : ''}`}
                      onClick={() => setDrawerTab('files')}
                    >
                      Files
                    </button>
                    <button
                      class={`dt-mode-btn ${drawerTab === 'git' ? 'active' : ''}`}
                      onClick={() => setDrawerTab('git')}
                    >
                      Git ({dirtyGitCount})
                    </button>
                    <div style={{ flex: 1 }} />
                    <button
                      class="dt-icon-btn"
                      title="Refresh"
                      onClick={() => void refreshExplorerAndGit()}
                    >
                      ↻
                    </button>
                  </div>

                  {drawerTab === 'bot' && activeBot ? (
                    <BotInspectorPanel
                      creds={creds}
                      role={role}
                      bot={activeBot}
                      onRefreshBots={refreshBots}
                      onSelectSession={(sid) => {
                        void onSelectSession(sid);
                        setMode('agent');
                      }}
                      onDeleted={() => setDrawerTab('files')}
                    />
                  ) : (
                    <div style={{ flex: 1, overflowY: 'auto', padding: '6px 4px' }}>
                    {drawerTab === 'files' ? (
                      fileTree.length > 0 ? (
                        renderTreeNodes(fileTree)
                      ) : (
                        <div style={{ padding: '12px', color: 'var(--text-muted)', fontSize: '12px' }}>
                          No workspace files loaded.
                        </div>
                      )
                    ) : (
                      <div>
                        {[
                          ...(gitStatus?.staged ?? []),
                          ...(gitStatus?.unstaged ?? []),
                          ...(gitStatus?.untracked ?? []),
                        ].map((f) => (
                          <div
                            key={`${f.staging}-${f.path}`}
                            class="dt-tree-row"
                            onClick={() => openFileInEditor(f.path)}
                            title={f.path}
                          >
                            <span style={{ color: 'var(--amber)', fontFamily: 'var(--mono)' }}>
                              {f.status || 'M'}
                            </span>
                            <span style={{ overflow: 'hidden', textOverflow: 'ellipsis' }}>{f.path}</span>
                          </div>
                        ))}
                        {dirtyGitCount === 0 && (
                          <div style={{ padding: '12px', color: 'var(--text-muted)', fontSize: '12px' }}>
                            Working tree clean.
                          </div>
                        )}
                      </div>
                    )}
                    </div>
                  )}
                </aside>
              </>
            )}
          </div>

          {/* Status Bar only in Editor / Git mode, matching app/native/pkg/ui/app.go */}
          {(mode === 'editor' || mode === 'git') && (
            <footer class="dt-statusbar">
              <div class="dt-statusbar-group">
                <span>⎇ {gitStatus?.branch || 'HEAD'}</span>
                {dirtyGitCount > 0 && <span>±{dirtyGitCount}</span>}
                <span>{hostInfo?.workspace || 'No workspace'}</span>
              </div>
              <div class="dt-statusbar-group">
                {activeModel && <span>Model: {activeModel}</span>}
                <span>Role: {role}</span>
              </div>
            </footer>
          )}
        </div>
      </div>
    </div>
  );
}
