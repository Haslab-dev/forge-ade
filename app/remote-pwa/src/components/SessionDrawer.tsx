import { useState } from 'preact/hooks';
import type { AgentSessionSummary, Role } from '../lib/types';

export function relativeTime(v?: number | string): string {
  if (v === undefined || v === '') return '';
  let t = typeof v === 'number' ? v : Date.parse(v);
  if (Number.isNaN(t)) return '';
  if (typeof v === 'number' && v < 1e12) t = v * 1000;
  const diff = Math.max(0, Date.now() - t) / 1000;
  if (diff < 60) return 'just now';
  if (diff < 3600) return `${Math.floor(diff / 60)}m ago`;
  if (diff < 86400) return `${Math.floor(diff / 3600)}h ago`;
  return `${Math.floor(diff / 86400)}d ago`;
}

interface Props {
  sessions: AgentSessionSummary[];
  projects?: string[];
  activeSessionId: string;
  role: Role;
  onClose: () => void;
  onSelect: (id: string) => Promise<void>;
  onNew: (projectName?: string) => Promise<void>;
  onDelete: (id: string) => Promise<void>;
  onStop: (id: string) => Promise<void>;
}

export function SessionDrawer({ sessions, projects, activeSessionId, role, onClose, onSelect, onNew, onDelete, onStop }: Props) {
  const [confirmId, setConfirmId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const canWrite = role === 'full_control';
  const [collapsed, setCollapsed] = useState<Record<string, boolean>>({});

  const groups = new Map<string, AgentSessionSummary[]>();
  groups.set('General', []);
  const extra = new Set<string>();
  (projects ?? []).forEach((p) => p && p !== 'General' && extra.add(p));
  sessions.forEach((s) => {
    const p = s.projectName || 'General';
    if (p !== 'General') extra.add(p);
  });
  const ordered = [...extra];
  if (!projects || ordered.some((p) => !projects.includes(p))) ordered.sort((a, b) => a.localeCompare(b));
  ordered.forEach((p) => groups.set(p, []));
  sessions.forEach((s) => groups.get(s.projectName || 'General')!.push(s));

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
          <strong>Sessions</strong>
          {canWrite && (
            <button class="btn btn-primary btn-sm" onClick={() => void run(() => onNew(), true)}>
              + New Session
            </button>
          )}
        </div>
        {error && <div class="banner banner-error">{error}</div>}
        <div class="sheet-body">
          {sessions.length === 0 && <div class="muted-center">No sessions yet</div>}
          {[...groups.entries()].map(([name, list]) => (
            <div key={name} class="proj-group">
              <div class="proj-head">
                <button class="proj-toggle" onClick={() => setCollapsed((c) => ({ ...c, [name]: !c[name] }))}>
                  <span class="chev">{collapsed[name] ? '▸' : '▾'}</span>
                  <span class="proj-icon">{name === 'General' ? '◎' : '📁'}</span>
                  <span class="proj-name">{name}</span>
                  <span class="badge">{list.length}</span>
                </button>
                {canWrite && (
                  <button class="btn btn-sm" title={`New session in ${name}`} onClick={() => void run(() => onNew(name), true)}>
                    +
                  </button>
                )}
              </div>
              {!collapsed[name] && list.map((s) => {
            const running = s.status === 'running' || s.status === 'busy';
            return (
              <div key={s.id} class={`sess-row ${s.id === activeSessionId ? 'active' : ''}`}>
                <div class="sess-main" onClick={() => void run(() => onSelect(s.id), true)}>
                  <div class="sess-title">{s.title || 'Untitled session'}</div>
                  <div class="sess-meta">
                    {s.status && <span class={`badge ${running ? 'badge-amber' : 'badge-green'}`}>{s.status}</span>}
                    {s.model && <span class="badge">{s.model}</span>}
                    <span>{relativeTime(s.updatedAt)}</span>
                  </div>
                </div>
                {canWrite && (
                  <div class="sess-actions">
                    {running && (
                      <button class="btn btn-sm" onClick={() => void run(() => onStop(s.id))}>
                        Stop
                      </button>
                    )}
                    {confirmId === s.id ? (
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
                    )}
                  </div>
                )}
              </div>
            );
              })}
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
