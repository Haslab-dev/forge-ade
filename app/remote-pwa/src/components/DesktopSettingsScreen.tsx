import { useEffect, useState } from 'preact/hooks';
import { fetchDevices, fetchPetConfig, revokeDevice, updatePetConfig } from '../lib/api';
import type {
  AgentSummary,
  ConnectionState,
  HostInfo,
  ModelSummary,
  PairingCredentials,
  PetConfig,
  RemoteDevice,
  Role,
} from '../lib/types';
import { IconArrowLeft, IconSearch } from './DesktopIcons';

export type SettingsSectionId =
  | 'general'
  | 'appearance'
  | 'models'
  | 'agents'
  | 'remote'
  | 'automations'
  | 'pet'
  | 'shortcuts';

interface DesktopSettingsScreenProps {
  creds: PairingCredentials;
  connectionState: ConnectionState;
  role: Role;
  hostInfo: HostInfo | null;
  models: ModelSummary[];
  activeModel: string;
  agents: AgentSummary[];
  activeAgent: string;
  initialSection?: SettingsSectionId;
  onClose: () => void;
  onSetModel: (id: string) => Promise<void>;
  onSetAgent: (id: string) => Promise<void>;
  onSwitchHost: () => void;
  onForgetHost: () => void;
}

const SECTIONS: Array<{ id: SettingsSectionId; group: string; label: string }> = [
  { id: 'general', group: 'Workspace', label: 'General' },
  { id: 'appearance', group: 'Workspace', label: 'Appearance & Themes' },
  { id: 'models', group: 'AI & Agents', label: 'Providers & Models' },
  { id: 'agents', group: 'AI & Agents', label: 'ACP & Agent CLIs' },
  { id: 'automations', group: 'AI & Agents', label: 'Automations & Bots' },
  { id: 'remote', group: 'Remote & Security', label: 'Remote Access & Devices' },
  { id: 'pet', group: 'System', label: 'Coding Pet' },
  { id: 'shortcuts', group: 'System', label: 'Terminal & Shortcuts' },
];

export function DesktopSettingsScreen({
  creds,
  connectionState,
  role,
  hostInfo,
  models,
  activeModel,
  agents,
  activeAgent,
  initialSection = 'general',
  onClose,
  onSetModel,
  onSetAgent,
  onSwitchHost,
  onForgetHost,
}: DesktopSettingsScreenProps) {
  const [activeSection, setActiveSection] = useState<SettingsSectionId>(initialSection);
  const [query, setQuery] = useState('');
  const [devices, setDevices] = useState<RemoteDevice[]>([]);
  const [loadingDevices, setLoadingDevices] = useState(false);
  const [petCfg, setPetCfg] = useState<PetConfig | null>(null);

  useEffect(() => {
    setActiveSection(initialSection);
  }, [initialSection]);

  useEffect(() => {
    if (activeSection === 'pet') {
      void fetchPetConfig(creds).then(setPetCfg).catch(() => {});
    }
  }, [activeSection, creds]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  const loadDevices = async () => {
    setLoadingDevices(true);
    try {
      const list = await fetchDevices(creds);
      setDevices(list);
    } catch {
      // ignore
    } finally {
      setLoadingDevices(false);
    }
  };

  useEffect(() => {
    if (activeSection === 'remote') {
      void loadDevices();
    }
  }, [activeSection]);

  const filteredSections = SECTIONS.filter(
    (s) =>
      !query.trim() ||
      s.label.toLowerCase().includes(query.trim().toLowerCase()) ||
      s.group.toLowerCase().includes(query.trim().toLowerCase())
  );

  const currentTitle = SECTIONS.find((s) => s.id === activeSection)?.label ?? 'Settings';
  const groups = Array.from(new Set(filteredSections.map((s) => s.group)));

  return (
    <div class="dt-settings-overlay">
      {/* Top Bar matching settings_screen.go (40px) */}
      <header class="dt-header">
        <div class="dt-header-left" style={{ gap: '10px' }}>
          <button
            class="btn btn-sm"
            style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', height: '26px' }}
            onClick={onClose}
          >
            <IconArrowLeft size={13} />
            <span>Back to workspace</span>
          </button>
          <div style={{ display: 'flex', alignItems: 'center', gap: '6px', fontSize: '12.5px' }}>
            <span style={{ color: 'var(--text-muted)' }}>Settings</span>
            <span style={{ color: 'var(--text-muted)' }}>›</span>
            <span style={{ fontWeight: 600 }}>{currentTitle}</span>
          </div>
        </div>

        <div class="dt-header-right">
          <div class="dt-settings-search">
            <IconSearch size={12} />
            <input
              type="text"
              placeholder="Filter settings..."
              value={query}
              onInput={(e) => setQuery((e.target as HTMLInputElement).value)}
            />
          </div>
          <button class="dt-icon-btn" title="Close Settings (Esc)" onClick={onClose}>
            ×
          </button>
        </div>
      </header>

      <div class="dt-settings-body">
        <nav class="dt-settings-nav">
          {groups.map((grp) => (
            <div key={grp} style={{ marginBottom: '12px' }}>
              <div class="dt-settings-group-title">{grp}</div>
              {filteredSections
                .filter((s) => s.group === grp)
                .map((s) => (
                  <button
                    key={s.id}
                    class={`dt-nav-row ${activeSection === s.id ? 'active' : ''}`}
                    onClick={() => setActiveSection(s.id)}
                  >
                    <span>{s.label}</span>
                  </button>
                ))}
            </div>
          ))}
        </nav>

        <div class="dt-settings-content">
          {activeSection === 'general' && (
            <div class="dt-settings-panel">
              <h2>General</h2>
              <p class="dt-settings-desc">Remote workspace &amp; daemon connection overview.</p>
              <div class="card" style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
                <div><strong>Workspace:</strong> {hostInfo?.workspace || 'None'}</div>
                <div><strong>Host URL:</strong> {creds.hostUrl}</div>
                <div><strong>Device Role:</strong> {role}</div>
                <div><strong>Connection:</strong> {connectionState}</div>
                <div><strong>Protocol Version:</strong> v{hostInfo?.protocolVersion ?? 1}</div>
              </div>
            </div>
          )}

          {activeSection === 'appearance' && (
            <div class="dt-settings-panel">
              <h2>Appearance &amp; Themes</h2>
              <p class="dt-settings-desc">
                Theme tokens are synced automatically from the host ForgeADE engine (<code>/api/theme</code>).
              </p>
              <div class="card" style={{ display: 'grid', gridTemplateColumns: 'repeat(4, 1fr)', gap: '10px' }}>
                {[
                  ['Canvas', 'var(--bg)'],
                  ['Surface', 'var(--surface)'],
                  ['Surface 2', 'var(--surface-2)'],
                  ['Accent', 'var(--accent)'],
                ].map(([label, val]) => (
                  <div key={label} style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                    <span
                      style={{
                        width: '20px',
                        height: '20px',
                        borderRadius: '5px',
                        background: val,
                        border: '1px solid var(--border)',
                      }}
                    />
                    <span style={{ fontSize: '12px' }}>{label}</span>
                  </div>
                ))}
              </div>
            </div>
          )}

          {activeSection === 'models' && (
            <div class="dt-settings-panel">
              <h2>Providers &amp; Models</h2>
              <p class="dt-settings-desc">Select the active LLM model for the current session.</p>
              <div class="card" style={{ display: 'flex', flexDirection: 'column', gap: '6px' }}>
                {models.length === 0 ? (
                  <div style={{ color: 'var(--text-muted)' }}>No models reported by host.</div>
                ) : (
                  models.map((m) => (
                    <div
                      key={m.id}
                      class={`dt-sess-row ${m.id === activeModel ? 'active' : ''}`}
                      onClick={() => void onSetModel(m.id)}
                    >
                      <span>{m.name || m.id}</span>
                      <span style={{ fontSize: '11px', color: 'var(--text-muted)' }}>
                        {m.provider} {m.id === activeModel ? '· Active' : ''}
                      </span>
                    </div>
                  ))
                )}
              </div>
            </div>
          )}

          {activeSection === 'agents' && (
            <div class="dt-settings-panel">
              <h2>ACP &amp; Agent CLIs</h2>
              <p class="dt-settings-desc">Switch between built-in RakitKode and external ACP harnesses.</p>
              <div class="card" style={{ display: 'flex', flexDirection: 'column', gap: '6px' }}>
                {agents.map((a) => (
                  <div
                    key={a.id}
                    class={`dt-sess-row ${a.id === activeAgent ? 'active' : ''}`}
                    onClick={() => void onSetAgent(a.id)}
                  >
                    <span>{a.name || a.id}</span>
                    <span style={{ fontSize: '11px', color: 'var(--text-muted)' }}>
                      {a.kind} {a.id === activeAgent ? '· Active' : ''}
                    </span>
                  </div>
                ))}
              </div>
            </div>
          )}

          {activeSection === 'automations' && (
            <div class="dt-settings-panel">
              <h2>Automations &amp; Bots</h2>
              <p class="dt-settings-desc">
                Background bots &amp; schedules run on the ForgeADE daemon host and appear as sessions in the sidebar.
              </p>
              <div class="card" style={{ color: 'var(--text-muted)' }}>
                Manage scheduled tasks from the host CLI or via agent chat using <code>schedule</code>.
              </div>
            </div>
          )}

          {activeSection === 'remote' && (
            <div class="dt-settings-panel">
              <h2>Remote Access &amp; Paired Devices</h2>
              <p class="dt-settings-desc">
                Manage host connection and paired web/mobile tokens.
              </p>
              <div class="card" style={{ display: 'flex', gap: '8px', marginBottom: '12px' }}>
                <button class="btn btn-sm" onClick={onSwitchHost}>
                  Switch / Pair Host
                </button>
                <button class="btn btn-danger btn-sm" onClick={onForgetHost}>
                  Forget This Host
                </button>
                <button class="btn btn-sm" onClick={() => void loadDevices()}>
                  {loadingDevices ? 'Refreshing…' : 'Refresh Devices'}
                </button>
              </div>
              <div class="card" style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
                {devices.map((d) => (
                  <div
                    key={d.id}
                    style={{
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'space-between',
                      padding: '6px 4px',
                      borderBottom: '1px solid var(--border)',
                    }}
                  >
                    <div>
                      <div style={{ fontWeight: 500 }}>{d.name}</div>
                      <div style={{ fontSize: '11px', color: 'var(--text-muted)' }}>
                        {d.role} · {d.revoked ? 'Revoked' : 'Active'}
                      </div>
                    </div>
                    {!d.revoked && role === 'full_control' && (
                      <button
                        class="btn btn-danger btn-sm"
                        onClick={async () => {
                          await revokeDevice(creds, d.id);
                          await loadDevices();
                        }}
                      >
                        Revoke
                      </button>
                    )}
                  </div>
                ))}
              </div>
            </div>
          )}

          {activeSection === 'pet' && (
            <div class="dt-settings-panel">
              <h2>Coding Pet</h2>
              <p class="dt-settings-desc">
                Synced with host <code>ui-prefs.json</code>. Drag on Desktop, or appears top-right on Mobile.
              </p>
              {petCfg && (
                <div class="card" style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
                  <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
                    <span>Show Coding Pet</span>
                    <button
                      class={`btn btn-sm ${petCfg.showPet ? 'btn-primary' : ''}`}
                      disabled={role !== 'full_control'}
                      onClick={() =>
                        void updatePetConfig(creds, { showPet: !petCfg.showPet }).then(setPetCfg)
                      }
                    >
                      {petCfg.showPet ? 'Enabled' : 'Disabled'}
                    </button>
                  </div>
                  <div>
                    <div style={{ fontSize: '12px', color: 'var(--text-muted)', marginBottom: '6px' }}>
                      Active Pet
                    </div>
                    <div style={{ display: 'flex', flexWrap: 'wrap', gap: '6px' }}>
                      {(petCfg.availablePets ?? []).map((p) => (
                        <button
                          key={p.id}
                          class={`btn btn-sm ${petCfg.petId === p.id ? 'btn-primary' : ''}`}
                          disabled={role !== 'full_control'}
                          onClick={() =>
                            void updatePetConfig(creds, { petId: p.id, showPet: true }).then(setPetCfg)
                          }
                        >
                          {p.displayName}
                        </button>
                      ))}
                    </div>
                  </div>
                </div>
              )}
            </div>
          )}

          {activeSection === 'shortcuts' && (
            <div class="dt-settings-panel">
              <h2>Terminal &amp; Shortcuts</h2>
              <p class="dt-settings-desc">Keyboard shortcuts available in Web Desktop Mode.</p>
              <div class="card" style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
                <div style={{ display: 'flex', justifyContent: 'space-between' }}>
                  <span>Save active file in Editor</span>
                  <code>⌘S / Ctrl+S</code>
                </div>
                <div style={{ display: 'flex', justifyContent: 'space-between' }}>
                  <span>Send chat prompt</span>
                  <code>Enter</code>
                </div>
                <div style={{ display: 'flex', justifyContent: 'space-between' }}>
                  <span>New line in chat</span>
                  <code>Shift + Enter</code>
                </div>
                <div style={{ display: 'flex', justifyContent: 'space-between' }}>
                  <span>Close Settings</span>
                  <code>Esc</code>
                </div>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
