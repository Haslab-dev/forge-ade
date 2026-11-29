import { useCallback, useEffect, useState } from 'preact/hooks';
import { fetchBoardTasks, fetchDevices, revokeDevice } from '../lib/api';
import {
  EXPECTED_PROTOCOL_VERSION,
  type BoardTask,
  type ConnectionState,
  type HostInfo,
  type PairingCredentials,
  type RemoteDevice,
  type Role,
} from '../lib/types';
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
}: BoardSettingsViewProps) {
  const [tasks, setTasks] = useState<BoardTask[]>([]);
  const [devices, setDevices] = useState<RemoteDevice[]>([]);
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
      const [t, d] = await Promise.all([
        fetchBoardTasks(creds).catch(() => [] as BoardTask[]),
        fetchDevices(creds).catch(() => [] as RemoteDevice[]),
      ]);
      setTasks(t);
      setDevices(d);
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
    <div class="scroll-pane">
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
          <button
            type="button"
            class="btn btn-primary btn-sm"
            style={{ flex: '1 1 100%' }}
            onClick={() => setScannerOpen(true)}
          >
            Scan New Host QR
          </button>
          <button type="button" class="btn btn-sm" style={{ flex: 1 }} onClick={onSwitchHost}>
            Switch Host
          </button>
          <button type="button" class="btn btn-danger btn-sm" style={{ flex: 1 }} onClick={onForgetHost}>
            Disconnect / Forget Host
          </button>
        </div>
      </div>

      {/* Paired Devices */}
      {devices.length > 0 && (
        <div class="card">
          <strong style={{ display: 'block', marginBottom: '8px' }}>Paired Devices</strong>
          {devices.map((d) => (
            <div
              key={d.id}
              style={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                padding: '6px 0',
                borderTop: '1px solid var(--border)',
              }}
            >
              <div>
                <div style={{ fontSize: '13px', fontWeight: 600 }}>{d.name || d.id}</div>
                <div style={{ fontSize: '11px', color: 'var(--text-muted)' }}>
                  {d.role} {d.revoked ? '• revoked' : ''}
                </div>
              </div>
              {role === 'full_control' && !d.revoked && (
                <button class="btn btn-danger btn-sm" onClick={() => void handleRevoke(d.id)}>
                  Revoke
                </button>
              )}
            </div>
          ))}
        </div>
      )}

      {/* Kanban Board */}
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', margin: '12px 0 8px' }}>
        <strong>Kanban Board</strong>
        <button class="btn btn-sm" onClick={() => void loadAll()} disabled={loading}>
          Refresh
        </button>
      </div>

      {error && <div class="banner banner-error" style={{ borderRadius: '8px', marginBottom: '8px' }}>{error}</div>}

      {tasks.length === 0 ? (
        <div class="card" style={{ color: 'var(--text-muted)', fontSize: '13px' }}>
          No board tasks found.
        </div>
      ) : (
        COLUMNS.map((col) => {
          const items = tasks.filter((t) => t.status === col.key);
          if (items.length === 0) return null;
          return (
            <div key={col.key} class="board-col">
              <div class="board-col-title">
                {col.label} ({items.length})
              </div>
              {items.map((t) => (
                <div key={t.id} class="card" style={{ marginBottom: '6px' }}>
                  <div style={{ display: 'flex', justifyContent: 'space-between', gap: '8px', marginBottom: '4px' }}>
                    <span class="badge badge-accent">{t.key}</span>
                    <span class="badge">{t.priority}</span>
                  </div>
                  <div style={{ fontWeight: 600, fontSize: '13px' }}>{t.title}</div>
                  {t.description && (
                    <div style={{ fontSize: '12px', color: 'var(--text-muted)', marginTop: '4px' }}>
                      {t.description}
                    </div>
                  )}
                </div>
              ))}
            </div>
          );
        })
      )}

      {scannerOpen && <QrScannerModal onScan={handleScan} onClose={handleCloseScanner} />}
    </div>
  );
}
