import { useMemo, useState } from 'preact/hooks';
import type { AgentSessionSummary, BotSummary, PairingCredentials, Role } from '../lib/types';
import { BotAvatar } from './BotAvatar';

export function relativeTime(v?: number | string): string {
  if (v === undefined || v === '') return '';
  let t = typeof v === 'number' ? v : Date.parse(v);
  if (Number.isNaN(t)) return '';
  if (typeof v === 'number' && v < 1e12) t = v * 1000;
  const diff = Math.max(0, Date.now() - t) / 1000;
  if (diff < 60) return 'just now';
  if (diff < 3600) return `${Math.floor(diff / 60)}m`;
  if (diff < 86400) return `${Math.floor(diff / 3600)}h`;
  return `${Math.floor(diff / 86400)}d`;
}

function sessionTimestamp(v?: number | string): number {
  if (v === undefined || v === '') return 0;
  if (typeof v === 'number') return v < 1e12 ? v * 1000 : v;
  const d = Date.parse(v);
  return Number.isNaN(d) ? 0 : d;
}

interface Props {
  creds?: PairingCredentials;
  sessions: AgentSessionSummary[];
  projects?: string[];
  bots?: BotSummary[];
  activeSessionId: string;
  role: Role;
  onClose: () => void;
  onSelect: (id: string) => Promise<void>;
  onNew: (projectName?: string) => Promise<void>;
  onDelete: (id: string) => Promise<void>;
  onStop: (id: string) => Promise<void>;
}

export function SessionDrawer({
  creds,
  sessions,
  projects,
  bots = [],
  activeSessionId,
  role,
  onClose,
  onSelect,
  onNew,
  onDelete,
  onStop,
}: Props) {
  const [confirmId, setConfirmId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [query, setQuery] = useState('');
  const [projFilter, setProjFilter] = useState<string>('ALL');
  const [expandedLists, setExpandedLists] = useState<Record<string, boolean>>({});
  const [collapsed, setCollapsed] = useState<Record<string, boolean>>({});
  const canWrite = role === 'full_control';

  const botHomeIds = useMemo(() => {
    const set = new Set<string>();
    for (const b of bots) {
      if (b.homeSessionId) set.add(b.homeSessionId);
    }
    return set;
  }, [bots]);

  const { groups, allGroupNames } = useMemo(() => {
    const q = query.trim().toLowerCase();
    const normProj = (p?: string, isBot?: boolean) => {
      if (isBot) return 'Bots';
      const t = (p || '').trim();
      if (!t || t.toLowerCase() === 'general') return 'General';
      return t;
    };

    const map = new Map<string, AgentSessionSummary[]>();
    const hasBots =
      bots.length > 0 ||
      (projects ?? []).includes('Bots') ||
      sessions.some((s) => s.projectName === 'Bots' || Boolean(s.botId));
    if (hasBots) map.set('Bots', []);
    map.set('General', []);

    const extra = new Set<string>();
    (projects ?? []).forEach((p) => {
      const np = normProj(p, false);
      if (np !== 'General' && np !== 'Bots') extra.add(np);
    });
    sessions.forEach((s) => {
      const isBot = Boolean(s.botId) || botHomeIds.has(s.id) || s.projectName === 'Bots';
      const np = normProj(s.projectName, isBot);
      if (np !== 'General' && np !== 'Bots') extra.add(np);
    });
    [...extra].sort((a, b) => a.localeCompare(b)).forEach((p) => map.set(p, []));

    for (const s of sessions) {
      const isBot = Boolean(s.botId) || botHomeIds.has(s.id) || s.projectName === 'Bots';
      const groupName = normProj(s.projectName, isBot);
      if (
        q &&
        !(s.title || '').toLowerCase().includes(q) &&
        !(s.botName || '').toLowerCase().includes(q) &&
        !groupName.toLowerCase().includes(q)
      ) {
        continue;
      }
      map.get(groupName)?.push(s);
    }

    for (const list of map.values()) {
      list.sort((a, b) => sessionTimestamp(b.updatedAt) - sessionTimestamp(a.updatedAt));
    }

    const names = [...map.keys()].filter((k) => (map.get(k)?.length ?? 0) > 0);
    return { groups: map, allGroupNames: names };
  }, [sessions, projects, bots, botHomeIds, query]);

  const visibleGroups =
    projFilter === 'ALL'
      ? allGroupNames
      : allGroupNames.filter((name) => name === projFilter);

  const run = async (fn: () => Promise<void>, close = false) => {
    setError(null);
    try {
      await fn();
      if (close) onClose();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Action failed');
    }
  };

  return (
    <div class="sheet-backdrop" onClick={onClose}>
      <div class="sheet" onClick={(e) => e.stopPropagation()}>
        <div class="sheet-handle" />
        <div class="sheet-head">
          <strong>Sessions &amp; Projects</strong>
          {canWrite && (
            <button
              class="btn btn-primary btn-sm"
              onClick={() =>
                void run(
                  () => onNew(projFilter !== 'ALL' && projFilter !== 'Bots' ? projFilter : undefined),
                  true
                )
              }
            >
              + New Chat
            </button>
          )}
        </div>

        {/* Mobile Search + Project Filter Chips */}
        <div style={{ padding: '8px 14px 4px', display: 'flex', flexDirection: 'column', gap: '8px', borderBottom: '1px solid var(--border)' }}>
          <input
            class="input"
            type="search"
            placeholder="Search sessions, bots, or projects…"
            value={query}
            onInput={(e) => setQuery((e.target as HTMLInputElement).value)}
            style={{ width: '100%', padding: '7px 10px', fontSize: '13px' }}
          />
          <div style={{ display: 'flex', gap: '6px', overflowX: 'auto', paddingBottom: '4px', scrollbarWidth: 'none' }}>
            <button
              class={`btn btn-sm ${projFilter === 'ALL' ? 'btn-primary' : ''}`}
              style={{ flexShrink: 0, borderRadius: '999px', padding: '3px 10px' }}
              onClick={() => setProjFilter('ALL')}
            >
              All ({sessions.length})
            </button>
            {allGroupNames.map((name) => (
              <button
                key={name}
                class={`btn btn-sm ${projFilter === name ? 'btn-primary' : ''}`}
                style={{ flexShrink: 0, borderRadius: '999px', padding: '3px 10px' }}
                onClick={() => setProjFilter(name)}
              >
                {name} ({groups.get(name)?.length ?? 0})
              </button>
            ))}
          </div>
        </div>

        {error && <div class="banner banner-error">{error}</div>}

        <div class="sheet-body">
          {visibleGroups.length === 0 && <div class="muted-center">No matching sessions</div>}
          {visibleGroups.map((name) => {
            const list = groups.get(name) ?? [];
            const showAll = !!expandedLists[name] || projFilter !== 'ALL' || Boolean(query.trim());
            const visibleList = showAll ? list : list.slice(0, 6);
            const hiddenCount = Math.max(0, list.length - visibleList.length);

            return (
              <div key={name} class="proj-group">
                <div class="proj-head">
                  <button
                    class="proj-toggle"
                    onClick={() => setCollapsed((c) => ({ ...c, [name]: !c[name] }))}
                  >
                    <span class="chev">{collapsed[name] ? '▸' : '▾'}</span>
                    <span class="proj-name">{name}</span>
                    <span class="badge">{list.length}</span>
                  </button>
                  {canWrite && name !== 'Bots' && (
                    <button
                      class="btn btn-sm"
                      title={`New session in ${name}`}
                      onClick={() => void run(() => onNew(name), true)}
                    >
                      +
                    </button>
                  )}
                </div>

                {!collapsed[name] &&
                  visibleList.map((s) => {
                    const running = s.status === 'running' || s.status === 'busy';
                    const bot = bots.find((b) => b.id === s.botId || b.homeSessionId === s.id);
                    const displayTitle = bot ? bot.name : s.title || 'Untitled session';

                    return (
                      <div key={s.id} class={`sess-row ${s.id === activeSessionId ? 'active' : ''}`}>
                        <div
                          class="sess-main"
                          style={{ display: 'flex', alignItems: 'center', gap: '10px' }}
                          onClick={() => void run(() => onSelect(s.id), true)}
                        >
                          {bot && creds && (
                            <BotAvatar creds={creds} avatar={bot.avatar} name={bot.name} size={28} radius={7} />
                          )}
                          <div style={{ minWidth: 0, flex: 1 }}>
                            <div class="sess-title">{displayTitle}</div>
                            <div class="sess-meta">
                              {running && <span class="badge badge-amber">running</span>}
                              {s.model && (
                                <span class="badge">
                                  {s.model.includes('/') ? s.model.split('/').pop() : s.model}
                                </span>
                              )}
                              <span>{relativeTime(s.updatedAt)}</span>
                            </div>
                          </div>
                        </div>

                        {canWrite && (
                          <div class="sess-actions">
                            {running && (
                              <button class="btn btn-sm" onClick={() => void run(() => onStop(s.id))}>
                                Stop
                              </button>
                            )}
                            {!bot &&
                              (confirmId === s.id ? (
                                <button
                                  class="btn btn-danger btn-sm"
                                  onClick={() => {
                                    setConfirmId(null);
                                    void run(() => onDelete(s.id));
                                  }}
                                >
                                  Confirm
                                </button>
                              ) : (
                                <button class="btn btn-danger btn-sm" onClick={() => setConfirmId(s.id)}>
                                  Delete
                                </button>
                              ))}
                          </div>
                        )}
                      </div>
                    );
                  })}

                {!collapsed[name] && hiddenCount > 0 && (
                  <button
                    class="btn btn-sm"
                    style={{ width: '100%', marginTop: '4px' }}
                    onClick={() => setExpandedLists((p) => ({ ...p, [name]: true }))}
                  >
                    Show {hiddenCount} more
                  </button>
                )}
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}
