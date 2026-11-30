import { useCallback, useEffect, useState } from 'preact/hooks';
import {
  fetchBoardTasks,
  fetchBots,
  fetchDevices,
  fetchPetConfig,
  revokeDevice,
  updateBot,
  updatePetConfig,
} from '../lib/api';
import {
  EXPECTED_PROTOCOL_VERSION,
  type BoardTask,
  type BotSummary,
  type ConnectionState,
  type HostInfo,
  type PairingCredentials,
  type PetConfig,
  type RemoteDevice,
  type Role,
} from '../lib/types';
import { BotAvatar } from './BotAvatar';
import { BotInspectorPanel } from './BotInspectorPanel';
import { QrScannerModal } from './QrScannerModal';

interface BoardSettingsViewProps {
  creds: PairingCredentials;
  connectionState: ConnectionState;
  role: Role;
  hostInfo: HostInfo | null;
  protocolMismatch: boolean;
  onPair: (creds: PairingCredentials) => void;
  onSwitchHost: () => void;
  onForgetHost: () => void;
  onSelectSession?: (sessionId: string) => void;
  onPetUpdated?: (pet: PetConfig) => void;
}

const COLUMNS: Array<{ key: string; label: string }> = [
  { key: 'in_progress', label: 'In Progress' },
  { key: 'todo', label: 'To Do' },
  { key: 'in_review', label: 'In Review' },
  { key: 'in_testing', label: 'Testing' },
  { key: 'done', label: 'Done' },
];

export function BoardSettingsView({
  creds,
  connectionState,
  role,
  hostInfo,
  protocolMismatch,
  onPair,
  onSwitchHost,
  onForgetHost,
  onSelectSession,
  onPetUpdated,
}: BoardSettingsViewProps) {
  const [subTab, setSubTab] = useState<'board' | 'bots' | 'settings'>('board');
  const [tasks, setTasks] = useState<BoardTask[]>([]);
  const [devices, setDevices] = useState<RemoteDevice[]>([]);
  const [bots, setBots] = useState<BotSummary[]>([]);
  const [selectedBot, setSelectedBot] = useState<BotSummary | null>(null);
  const [petCfg, setPetCfg] = useState<PetConfig | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [scannerOpen, setScannerOpen] = useState(false);

  const handleScan = useCallback(
    (newCreds: PairingCredentials) => {
      setScannerOpen(false);
      onPair(newCreds);
    },
    [onPair]
  );

  const handleCloseScanner = useCallback(() => {
    setScannerOpen(false);
  }, []);

  const loadAll = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [t, d, b, p] = await Promise.all([
        fetchBoardTasks(creds).catch(() => [] as BoardTask[]),
        fetchDevices(creds).catch(() => [] as RemoteDevice[]),
        fetchBots(creds).catch(() => [] as BotSummary[]),
        fetchPetConfig(creds).catch(() => null),
      ]);
      setTasks(t);
      setDevices(d);
      setBots(b);
      if (p) setPetCfg(p);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load board & settings');
    } finally {
      setLoading(false);
    }
  }, [creds]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const handleRevoke = async (id: string) => {
    try {
      await revokeDevice(creds, id);
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to revoke device');
    }
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0 }}>
      <div class="subtabs">
        <button
          class={`btn btn-sm ${subTab === 'board' ? 'btn-primary' : ''}`}
          onClick={() => setSubTab('board')}
        >
          Board ({tasks.length})
        </button>
        <button
          class={`btn btn-sm ${subTab === 'bots' ? 'btn-primary' : ''}`}
          onClick={() => {
            setSubTab('bots');
            setSelectedBot(null);
          }}
        >
          Bots ({bots.length})
        </button>
        <button
          class={`btn btn-sm ${subTab === 'settings' ? 'btn-primary' : ''}`}
          onClick={() => setSubTab('settings')}
        >
          Settings
        </button>
        <button
          class="btn btn-sm"
          style={{ marginLeft: 'auto' }}
          onClick={() => void loadAll()}
          disabled={loading}
        >
          {loading ? '…' : 'Refresh'}
        </button>
      </div>

      {error && <div class="banner banner-error">{error}</div>}

      <div class="scroll-pane">
        {subTab === 'board' && (
          <div>
            {tasks.length === 0 ? (
              <div class="card" style={{ color: 'var(--text-muted)', fontSize: '13px', textAlign: 'center', padding: '24px' }}>
                No board tasks yet in this workspace.
              </div>
            ) : (
              COLUMNS.map((col) => {
                const colTasks = tasks.filter((t) => t.status === col.key);
                if (colTasks.length === 0) return null;
                return (
                  <div key={col.key} style={{ marginBottom: '12px' }}>
                    <div class="group-title">
                      {col.label} ({colTasks.length})
                    </div>
                    {colTasks.map((task) => (
                      <div key={task.id} class="card" style={{ padding: '10px 12px', marginBottom: '8px' }}>
                        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '8px' }}>
                          <span style={{ fontWeight: 600, fontSize: '13px' }}>{task.title}</span>
                          <span class="badge">{task.priority || 'normal'}</span>
                        </div>
                        {task.description && (
                          <div style={{ fontSize: '12px', color: 'var(--text-muted)', marginTop: '4px' }}>
                            {task.description}
                          </div>
                        )}
                        <div style={{ display: 'flex', gap: '6px', marginTop: '6px', flexWrap: 'wrap' }}>
                          {task.key && <span class="badge">{task.key}</span>}
                          {task.branch && <span class="badge">{task.branch}</span>}
                          {task.assignee && <span class="badge">{task.assignee}</span>}
                        </div>
                      </div>
                    ))}
                  </div>
                );
              })
            )}
          </div>
        )}

        {subTab === 'bots' && selectedBot && (
          <div style={{ display: 'flex', flexDirection: 'column', height: '100%' }}>
            <div style={{ marginBottom: '8px' }}>
              <button class="btn btn-sm" onClick={() => setSelectedBot(null)}>
                ← All Bots
              </button>
            </div>
            <div class="card" style={{ padding: 0, overflow: 'hidden', flex: 1 }}>
              <BotInspectorPanel
                creds={creds}
                role={role}
                bot={selectedBot}
                onRefreshBots={() => void loadAll()}
                onSelectSession={(sid) => onSelectSession?.(sid)}
                onDeleted={() => {
                  setSelectedBot(null);
                  void loadAll();
                }}
              />
            </div>
          </div>
        )}

        {subTab === 'bots' && !selectedBot && (
          <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
            {bots.length === 0 ? (
              <div class="card" style={{ color: 'var(--text-muted)', textAlign: 'center', padding: '24px' }}>
                No bots configured yet.
              </div>
            ) : (
              bots.map((b) => (
                <div key={b.id} class="card" style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
                  <div style={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
                    <BotAvatar creds={creds} avatar={b.avatar} name={b.name} size={38} radius={9} />
                    <div style={{ flex: 1, minWidth: 0 }}>
                      <div style={{ fontWeight: 600, fontSize: '14px' }}>{b.name}</div>
                      <div style={{ fontSize: '12px', color: 'var(--text-muted)' }}>
                        {b.role || 'Assistant'} · {b.paused ? 'Paused' : b.runningTasks > 0 ? `${b.runningTasks} running` : 'Active'} · {b.totalTasks} tasks
                      </div>
                    </div>
                  </div>
                  <div style={{ display: 'flex', gap: '8px', flexWrap: 'wrap' }}>
                    {onSelectSession && (
                      <button
                        class="btn btn-primary btn-sm"
                        onClick={() => onSelectSession(b.homeSessionId || `bot:${b.id}`)}
                      >
                        Open Chat
                      </button>
                    )}
                    <button class="btn btn-sm" onClick={() => setSelectedBot(b)}>
                      Persona &amp; Tasks
                    </button>
                    {role === 'full_control' && (
                      <button
                        class="btn btn-sm"
                        onClick={async () => {
                          await updateBot(creds, { id: b.id, paused: !b.paused });
                          await loadAll();
                        }}
                      >
                        {b.paused ? 'Resume' : 'Pause'}
                      </button>
                    )}
                  </div>
                </div>
              ))
            )}
          </div>
        )}

        {subTab === 'settings' && (
          <div>
            {/* Connection & Role Card */}
            <div class="card">
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '8px' }}>
                <strong>Connection &amp; Device</strong>
                <span class={`badge ${role === 'full_control' ? 'badge-green' : 'badge-amber'}`}>
                  {role}
                </span>
              </div>

              <div style={{ fontSize: '12px', color: 'var(--text-muted)', display: 'grid', gap: '4px' }}>
                <div>
                  Host: <span style={{ color: 'var(--text)', fontFamily: 'var(--mono)' }}>{creds.hostUrl}</span>
                </div>
                <div>
                  Status: <span style={{ color: 'var(--text)' }}>{connectionState}</span>
                </div>
                {hostInfo?.workspace && (
                  <div>
                    Workspace: <span style={{ color: 'var(--text)', fontFamily: 'var(--mono)' }}>{hostInfo.workspace}</span>
                  </div>
                )}
                <div>
                  Protocol: v{hostInfo?.protocolVersion ?? '?'} (PWA expects v{EXPECTED_PROTOCOL_VERSION})
                  {protocolMismatch && <span class="badge badge-red" style={{ marginLeft: '6px' }}>Mismatch</span>}
                </div>
              </div>

              <div style={{ display: 'flex', flexWrap: 'wrap', gap: '8px', marginTop: '12px' }}>
                <button class="btn btn-primary btn-sm" onClick={() => setScannerOpen(true)}>
                  Scan Pairing QR
                </button>
                <button class="btn btn-sm" onClick={onSwitchHost}>
                  Switch Host
                </button>
                <button class="btn btn-danger btn-sm" onClick={onForgetHost}>
                  Forget Host
                </button>
              </div>
            </div>

            {/* Coding Pet Card */}
            {petCfg && (
              <div class="card">
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '8px' }}>
                  <strong>Coding Pet</strong>
                  <button
                    class={`btn btn-sm ${petCfg.showPet ? 'btn-primary' : ''}`}
                    disabled={role !== 'full_control'}
                    onClick={() =>
                      void updatePetConfig(creds, { showPet: !petCfg.showPet }).then((next) => {
                        setPetCfg(next);
                        onPetUpdated?.(next);
                      })
                    }
                  >
                    {petCfg.showPet ? 'Visible' : 'Hidden'}
                  </button>
                </div>
                <div style={{ display: 'flex', flexWrap: 'wrap', gap: '6px' }}>
                  {(petCfg.availablePets ?? []).map((p) => (
                    <button
                      key={p.id}
                      class={`btn btn-sm ${petCfg.petId === p.id ? 'btn-primary' : ''}`}
                      disabled={role !== 'full_control'}
                      onClick={() =>
                        void updatePetConfig(creds, { petId: p.id, showPet: true }).then((next) => {
                          setPetCfg(next);
                          onPetUpdated?.(next);
                        })
                      }
                    >
                      {p.displayName}
                    </button>
                  ))}
                </div>
              </div>
            )}

            {/* Paired Devices Card */}
            <div class="card">
              <strong style={{ display: 'block', marginBottom: '8px' }}>Paired Devices ({devices.length})</strong>
              {devices.map((d) => (
                <div
                  key={d.id}
                  style={{
                    display: 'flex',
                    justifyContent: 'space-between',
                    alignItems: 'center',
                    padding: '8px 0',
                    borderBottom: '1px solid var(--border)',
                  }}
                >
                  <div>
                    <div style={{ fontWeight: 500, fontSize: '13px' }}>{d.name}</div>
                    <div style={{ fontSize: '11.5px', color: 'var(--text-muted)' }}>
                      {d.role} · {d.revoked ? 'Revoked' : 'Active'}
                    </div>
                  </div>
                  {!d.revoked && role === 'full_control' && (
                    <button class="btn btn-danger btn-sm" onClick={() => void handleRevoke(d.id)}>
                      Revoke
                    </button>
                  )}
                </div>
              ))}
            </div>
          </div>
        )}
      </div>

      {scannerOpen && <QrScannerModal onScan={handleScan} onClose={handleCloseScanner} />}
    </div>
  );
}
