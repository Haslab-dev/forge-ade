import { useCallback, useEffect, useState } from 'preact/hooks';
import {
  deleteBot,
  fetchBotAvatars,
  fetchBotTasks,
  updateBot,
} from '../lib/api';
import type { BotSummary, BotTaskView, PairingCredentials, Role } from '../lib/types';
import { BotAvatar } from './BotAvatar';

interface BotInspectorPanelProps {
  creds: PairingCredentials;
  role: Role;
  bot: BotSummary;
  onRefreshBots: () => void;
  onSelectSession: (sessionId: string) => void;
  onDeleted: () => void;
}

export function BotInspectorPanel({
  creds,
  role,
  bot,
  onRefreshBots,
  onSelectSession,
  onDeleted,
}: BotInspectorPanelProps) {
  const [subTab, setSubTab] = useState<'tasks' | 'activity' | 'persona'>('tasks');
  const [tasks, setTasks] = useState<BotTaskView[]>([]);
  const [avatars, setAvatars] = useState<string[]>([]);
  const [showAvatarPicker, setShowAvatarPicker] = useState(false);

  // Persona form state
  const [name, setName] = useState(bot.name);
  const [botRole, setBotRole] = useState(bot.role);
  const [systemPrompt, setSystemPrompt] = useState(bot.systemPrompt || '');
  const [limitations, setLimitations] = useState(bot.limitations || '');
  const [workspacePath, setWorkspacePath] = useState(bot.workspacePath || '');
  const [saving, setSaving] = useState(false);
  const [msg, setMsg] = useState<string | null>(null);

  const canMutate = role === 'full_control';

  useEffect(() => {
    setName(bot.name);
    setBotRole(bot.role);
    setSystemPrompt(bot.systemPrompt || '');
    setLimitations(bot.limitations || '');
    setWorkspacePath(bot.workspacePath || '');
    setMsg(null);
  }, [bot.id, bot.name, bot.role, bot.systemPrompt, bot.limitations, bot.workspacePath]);

  const loadTasks = useCallback(async () => {
    try {
      const list = await fetchBotTasks(creds, bot.id);
      setTasks(list);
    } catch {
      // ignore
    }
  }, [creds, bot.id]);

  useEffect(() => {
    void loadTasks();
  }, [loadTasks]);

  useEffect(() => {
    if (showAvatarPicker && avatars.length === 0) {
      void fetchBotAvatars(creds).then(setAvatars).catch(() => {});
    }
  }, [showAvatarPicker, avatars.length, creds]);

  const handleSavePersona = async (e: Event) => {
    e.preventDefault();
    if (!canMutate || saving) return;
    setSaving(true);
    setMsg(null);
    try {
      await updateBot(creds, {
        id: bot.id,
        name,
        role: botRole,
        systemPrompt,
        limitations,
        workspacePath,
      });
      setMsg('Persona saved');
      onRefreshBots();
      setTimeout(() => setMsg(null), 1800);
    } catch (err) {
      setMsg(err instanceof Error ? err.message : 'Save failed');
    } finally {
      setSaving(false);
    }
  };

  const handleTogglePause = async () => {
    if (!canMutate) return;
    try {
      await updateBot(creds, { id: bot.id, paused: !bot.paused });
      onRefreshBots();
    } catch {
      // ignore
    }
  };

  const handleDelete = async () => {
    if (!canMutate) return;
    try {
      await deleteBot(creds, bot.id);
      onRefreshBots();
      onDeleted();
    } catch {
      // ignore
    }
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', height: '100%', minHeight: 0 }}>
      {/* Bot Header */}
      <div style={{ padding: '12px', borderBottom: '1px solid var(--border)' }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
          <button
            type="button"
            style={{
              border: 'none',
              padding: 0,
              background: 'transparent',
              cursor: canMutate ? 'pointer' : 'default',
              borderRadius: '10px',
            }}
            title={canMutate ? 'Change bot avatar' : bot.name}
            onClick={() => canMutate && setShowAvatarPicker((v) => !v)}
          >
            <BotAvatar creds={creds} avatar={bot.avatar} name={bot.name} size={40} radius={10} />
          </button>
          <div style={{ minWidth: 0, flex: 1 }}>
            <div style={{ fontWeight: 600, fontSize: '13.5px', color: 'var(--text)' }}>
              {bot.name}
            </div>
            <div style={{ fontSize: '11.5px', color: 'var(--text-muted)' }}>
              {bot.role || 'Assistant'} ·{' '}
              <span style={{ color: bot.paused ? 'var(--amber)' : bot.runningTasks > 0 ? 'var(--accent)' : 'var(--green)' }}>
                {bot.paused ? 'Paused' : bot.runningTasks > 0 ? `${bot.runningTasks} running` : 'Active'}
              </span>
            </div>
          </div>
        </div>

        {canMutate && (
          <div style={{ display: 'flex', gap: '6px', marginTop: '10px' }}>
            <button class="btn btn-sm" onClick={() => setShowAvatarPicker((v) => !v)}>
              Avatar
            </button>
            <button class="btn btn-sm" onClick={() => void handleTogglePause()}>
              {bot.paused ? 'Resume' : 'Pause'}
            </button>
            <button class="btn btn-danger btn-sm" onClick={() => void handleDelete()}>
              Delete
            </button>
          </div>
        )}

        {showAvatarPicker && (
          <div
            style={{
              display: 'grid',
              gridTemplateColumns: 'repeat(5, 1fr)',
              gap: '6px',
              marginTop: '10px',
              padding: '8px',
              borderRadius: '8px',
              background: 'var(--bg)',
              border: '1px solid var(--border)',
              maxHeight: '160px',
              overflowY: 'auto',
            }}
          >
            {avatars.map((av) => (
              <button
                key={av}
                type="button"
                style={{
                  border: av === bot.avatar ? '2px solid var(--accent)' : '1px solid transparent',
                  borderRadius: '8px',
                  padding: '2px',
                  background: 'transparent',
                  cursor: 'pointer',
                }}
                onClick={async () => {
                  await updateBot(creds, { id: bot.id, avatar: av });
                  setShowAvatarPicker(false);
                  onRefreshBots();
                }}
                title={av}
              >
                <BotAvatar creds={creds} avatar={av} name={bot.name} size={34} radius={6} />
              </button>
            ))}
          </div>
        )}
      </div>

      {/* Sub-tabs: Tasks | Activity | Persona */}
      <div class="dt-drawer-tabs">
        <button
          class={`dt-mode-btn ${subTab === 'tasks' ? 'active' : ''}`}
          onClick={() => setSubTab('tasks')}
        >
          Tasks ({tasks.length})
        </button>
        <button
          class={`dt-mode-btn ${subTab === 'activity' ? 'active' : ''}`}
          onClick={() => setSubTab('activity')}
        >
          Activity
        </button>
        <button
          class={`dt-mode-btn ${subTab === 'persona' ? 'active' : ''}`}
          onClick={() => setSubTab('persona')}
        >
          Persona
        </button>
      </div>

      {/* Sub-tab Body */}
      <div style={{ flex: 1, overflowY: 'auto', padding: '10px' }}>
        {subTab === 'tasks' && (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
            {tasks.length === 0 ? (
              <div style={{ color: 'var(--text-muted)', fontSize: '12px', padding: '8px' }}>
                No background tasks yet for {bot.name}.
              </div>
            ) : (
              tasks.map((t) => (
                <div
                  key={t.sessionId}
                  class="card"
                  style={{ padding: '8px 10px', cursor: 'pointer' }}
                  onClick={() => onSelectSession(t.sessionId)}
                >
                  <div style={{ display: 'flex', justifyContent: 'space-between', gap: '6px' }}>
                    <span style={{ fontWeight: 600, fontSize: '12px' }}>{t.title}</span>
                    <span style={{ fontSize: '10.5px', color: t.status === 'running' ? 'var(--accent)' : 'var(--text-muted)' }}>
                      {t.status}
                    </span>
                  </div>
                  {(t.currentStep || t.summary) && (
                    <div style={{ fontSize: '11px', color: 'var(--text-muted)', marginTop: '4px' }}>
                      {t.currentStep || t.summary}
                    </div>
                  )}
                </div>
              ))
            )}
          </div>
        )}

        {subTab === 'activity' && (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '8px', fontSize: '12px' }}>
            <div class="card" style={{ padding: '10px', display: 'flex', flexDirection: 'column', gap: '6px' }}>
              <div><strong>Status:</strong> {bot.paused ? 'Paused' : bot.runningTasks > 0 ? 'Running' : 'Idle'}</div>
              <div><strong>Running Tasks:</strong> {bot.runningTasks}</div>
              <div><strong>Total Tasks:</strong> {bot.totalTasks}</div>
              <div><strong>Model:</strong> {bot.model || 'Default'}</div>
              <div><strong>Harness:</strong> {bot.agentId || 'Default'}</div>
              <div>
                <strong>Last Activity:</strong>{' '}
                {bot.lastActivity ? new Date(bot.lastActivity).toLocaleString() : 'No recent background runs'}
              </div>
            </div>
            {tasks.slice(0, 5).map((t) => (
              <div key={t.sessionId} class="card" style={{ padding: '8px 10px' }}>
                <div style={{ fontWeight: 500 }}>{t.title}</div>
                <div style={{ fontSize: '11px', color: 'var(--text-muted)' }}>
                  {t.status} · {t.stepCount} steps · {new Date(t.updatedAt).toLocaleTimeString()}
                </div>
              </div>
            ))}
          </div>
        )}

        {subTab === 'persona' && (
          <form onSubmit={handleSavePersona} style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
            <label style={{ fontSize: '11.5px', color: 'var(--text-muted)' }}>
              Name
              <input
                class="input"
                style={{ width: '100%', marginTop: '4px' }}
                value={name}
                disabled={!canMutate}
                onInput={(e) => setName((e.target as HTMLInputElement).value)}
              />
            </label>
            <label style={{ fontSize: '11.5px', color: 'var(--text-muted)' }}>
              Role
              <input
                class="input"
                style={{ width: '100%', marginTop: '4px' }}
                value={botRole}
                disabled={!canMutate}
                onInput={(e) => setBotRole((e.target as HTMLInputElement).value)}
              />
            </label>
            <label style={{ fontSize: '11.5px', color: 'var(--text-muted)' }}>
              System Prompt / Instructions
              <textarea
                class="dt-git-commit-input"
                style={{ minHeight: '90px', marginTop: '4px' }}
                value={systemPrompt}
                disabled={!canMutate}
                onInput={(e) => setSystemPrompt((e.target as HTMLTextAreaElement).value)}
              />
            </label>
            <label style={{ fontSize: '11.5px', color: 'var(--text-muted)' }}>
              Limitations / Boundaries
              <textarea
                class="dt-git-commit-input"
                style={{ minHeight: '60px', marginTop: '4px' }}
                value={limitations}
                disabled={!canMutate}
                onInput={(e) => setLimitations((e.target as HTMLTextAreaElement).value)}
              />
            </label>
            <label style={{ fontSize: '11.5px', color: 'var(--text-muted)' }}>
              Workspace Path (optional)
              <input
                class="input"
                style={{ width: '100%', marginTop: '4px' }}
                value={workspacePath}
                disabled={!canMutate}
                onInput={(e) => setWorkspacePath((e.target as HTMLInputElement).value)}
              />
            </label>
            {msg && <div style={{ fontSize: '11.5px', color: 'var(--accent)' }}>{msg}</div>}
            {canMutate && (
              <button class="btn btn-primary btn-sm" type="submit" disabled={saving}>
                {saving ? 'Saving…' : 'Save Persona'}
              </button>
            )}
          </form>
        )}
      </div>
    </div>
  );
}
