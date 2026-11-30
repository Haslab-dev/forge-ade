import { useEffect, useMemo, useRef, useState } from 'preact/hooks';
import type { AgentSummary, ModelSummary, Role } from '../lib/types';

interface Props {
  models: ModelSummary[];
  agents?: AgentSummary[];
  activeModel: string;
  activeAgent?: string;
  role: Role;
  desktopMode?: boolean;
  onClose: () => void;
  onSelect: (id: string) => Promise<void>;
  onSelectAgent?: (id: string) => Promise<void>;
  onFetchModelsForAgent?: (agentId: string) => Promise<ModelSummary[]>;
  onOpenProviders?: () => void;
}

export function ModelPickerModal({
  models,
  agents = [],
  activeModel,
  activeAgent = 'agent-internal',
  role,
  desktopMode,
  onClose,
  onSelect,
  onSelectAgent,
  onFetchModelsForAgent,
  onOpenProviders,
}: Props) {
  const [error, setError] = useState<string | null>(null);
  const [query, setQuery] = useState('');
  const [selectedHarness, setSelectedHarness] = useState<string>(activeAgent || 'agent-internal');
  const [harnessModels, setHarnessModels] = useState<Record<string, ModelSummary[]>>({});
  const [loadingHarness, setLoadingHarness] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (desktopMode) {
      inputRef.current?.focus();
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [desktopMode, onClose]);

  const q = query.trim().toLowerCase();

  const harnessList = useMemo(() => {
    if (agents.length > 0) return agents;
    return [{ id: 'agent-internal', name: 'ForgeADE Internal', kind: 'internal', available: true }];
  }, [agents]);

  const filteredModels = useMemo(() => {
    const cached = harnessModels[selectedHarness];
    let list = cached ?? models.filter((m) => (m.agentId || 'agent-internal') === selectedHarness);
    if (q) {
      const pool = cached ?? models;
      list = pool.filter(
        (m) =>
          (m.name || '').toLowerCase().includes(q) ||
          m.id.toLowerCase().includes(q) ||
          (m.provider || '').toLowerCase().includes(q)
      );
    }
    return list;
  }, [models, harnessModels, selectedHarness, q]);

  const groups = new Map<string, ModelSummary[]>();
  for (const m of filteredModels) {
    const k = m.provider || 'other';
    groups.set(k, [...(groups.get(k) ?? []), m]);
  }

  const pickModel = async (id: string, agentId?: string) => {
    setError(null);
    try {
      if (agentId && agentId !== activeAgent && onSelectAgent) {
        await onSelectAgent(agentId);
      }
      await onSelect(id);
      onClose();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to set model');
    }
  };

  const pickHarness = async (id: string) => {
    setSelectedHarness(id);
    setError(null);
    if (onFetchModelsForAgent && !harnessModels[id]) {
      setLoadingHarness(true);
      try {
        const fetched = await onFetchModelsForAgent(id);
        setHarnessModels((prev) => ({ ...prev, [id]: fetched }));
      } catch {
        // ignore
      } finally {
        setLoadingHarness(false);
      }
    }
  };

  if (desktopMode) {
    const activeHarnessObj = harnessList.find((h) => h.id === selectedHarness);
    return (
      <div class="dt-modal-backdrop" onClick={onClose}>
        <div class="dt-model-modal" onClick={(e) => e.stopPropagation()}>
          {/* Top Search Bar + Providers button */}
          <div class="dt-model-modal-top">
            <div class="dt-model-search-box">
              <span style={{ opacity: 0.6, fontSize: '13px' }}>⌕</span>
              <input
                ref={inputRef}
                type="text"
                placeholder="Search models, providers, or harnesses..."
                value={query}
                onInput={(e) => setQuery((e.target as HTMLInputElement).value)}
              />
              {query && (
                <button class="dt-session-tab-close" onClick={() => setQuery('')} title="Clear">
                  ×
                </button>
              )}
            </div>
            {onOpenProviders && (
              <button class="btn btn-sm" style={{ height: '30px' }} onClick={() => { onClose(); onOpenProviders(); }}>
                ⚙ Providers
              </button>
            )}
          </div>

          {error && <div class="banner banner-error">{error}</div>}

          {/* Two-Pane Body: Left Harnesses + Right Models */}
          <div class="dt-model-modal-body">
            <div class="dt-harness-pane">
              <div class="dt-model-group">HARNESSES</div>
              {harnessList.map((h) => {
                const isSelected = h.id === selectedHarness;
                const isActive = h.id === activeAgent;
                const label = h.id === 'internal' || h.id === 'agent-internal' ? 'ForgeADE Internal' : h.name || h.id;
                return (
                  <button
                    key={h.id}
                    class={`dt-harness-row ${isSelected ? 'active' : ''}`}
                    onClick={() => void pickHarness(h.id)}
                    title={label}
                  >
                    <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                      {label}
                    </span>
                    {isActive && (
                      <span
                        style={{
                          width: '5px',
                          height: '5px',
                          borderRadius: '50%',
                          background: 'var(--accent)',
                          flexShrink: 0,
                        }}
                      />
                    )}
                  </button>
                );
              })}
            </div>

            <div class="dt-model-pane">
              <div class="dt-model-pane-hdr">
                <span>{(activeHarnessObj?.name || selectedHarness || 'MODELS').toUpperCase()}</span>
                <span>{filteredModels.length} models</span>
              </div>
              <div class="dt-model-list">
                {loadingHarness && (
                  <div style={{ padding: '18px', textAlign: 'center', color: 'var(--text-muted)', fontSize: '12px' }}>
                    Loading models…
                  </div>
                )}
                {!loadingHarness && filteredModels.length === 0 && (
                  <div style={{ padding: '24px', textAlign: 'center', color: 'var(--text-muted)', fontSize: '12px' }}>
                    No models reported for this harness
                  </div>
                )}
                {filteredModels.map((m) => {
                  const active = m.active || m.id === activeModel;
                  const cleanName = (m.name || m.id).includes('/')
                    ? (m.name || m.id).split('/').pop() || m.name || m.id
                    : m.name || m.id;
                  return (
                    <button
                      key={m.id}
                      class={`dt-model-item ${active ? 'active' : ''}`}
                      disabled={role !== 'full_control'}
                      onClick={() => void pickModel(m.id, m.agentId)}
                    >
                      <span style={{ display: 'inline-flex', alignItems: 'center', gap: '7px', minWidth: 0 }}>
                        <span style={{ color: 'var(--accent)', fontSize: '11px' }}>✦</span>
                        <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                          {cleanName}
                        </span>
                      </span>
                      <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', flexShrink: 0, fontSize: '11px', color: 'var(--text-muted)' }}>
                        <span>{m.provider}</span>
                        {active && <span style={{ color: 'var(--accent)', fontWeight: 700 }}>✓</span>}
                      </span>
                    </button>
                  );
                })}
              </div>
            </div>
          </div>

          {/* Footer bar matching model_modal.go */}
          <div class="dt-model-modal-foot">
            <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px' }}>
              <span style={{ width: '6px', height: '6px', borderRadius: '50%', background: 'var(--green)' }} />
              <span>ACP Agents &amp; Local LLMs ready</span>
            </span>
            <span>Effort encoded in model</span>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div class="sheet-backdrop" onClick={onClose}>
      <div class="sheet" onClick={(e) => e.stopPropagation()}>
        <div class="sheet-handle" />
        <div class="sheet-head">
          <strong>Select model &amp; harness</strong>
          <button class="btn btn-sm" onClick={onClose}>Close</button>
        </div>

        <div style={{ padding: '8px 14px', display: 'flex', flexDirection: 'column', gap: '8px', borderBottom: '1px solid var(--border)' }}>
          <input
            class="input"
            type="search"
            placeholder="Search models or providers…"
            value={query}
            onInput={(e) => setQuery((e.target as HTMLInputElement).value)}
            style={{ width: '100%', padding: '7px 10px', fontSize: '13px' }}
          />
          {harnessList.length > 1 && (
            <div style={{ display: 'flex', gap: '6px', overflowX: 'auto', paddingBottom: '2px', scrollbarWidth: 'none' }}>
              {harnessList.map((h) => {
                const label = h.id === 'internal' || h.id === 'agent-internal' ? 'Internal' : h.name || h.id;
                return (
                  <button
                    key={h.id}
                    class={`btn btn-sm ${selectedHarness === h.id ? 'btn-primary' : ''}`}
                    style={{ flexShrink: 0, borderRadius: '999px', padding: '3px 10px' }}
                    onClick={() => void pickHarness(h.id)}
                  >
                    {label}
                  </button>
                );
              })}
            </div>
          )}
        </div>

        {error && <div class="banner banner-error">{error}</div>}
        <div class="sheet-body">
          {loadingHarness && <div class="muted-center">Loading models…</div>}
          {!loadingHarness && filteredModels.length === 0 && (
            <div class="muted-center">No matching models</div>
          )}
          {!loadingHarness &&
            [...groups.entries()].map(([provider, list]) => (
              <div key={provider}>
                <div class="group-title">{provider}</div>
                {list.map((m) => {
                  const active = m.active || m.id === activeModel;
                  const cleanName = (m.name || m.id).includes('/')
                    ? (m.name || m.id).split('/').pop() || m.name || m.id
                    : m.name || m.id;
                  return (
                    <button
                      key={m.id}
                      class={`model-row ${active ? 'active' : ''}`}
                      disabled={role !== 'full_control'}
                      onClick={() => void pickModel(m.id, m.agentId)}
                    >
                      <span>{cleanName}</span>
                      <span>{active ? '✓' : ''}</span>
                    </button>
                  );
                })}
              </div>
            ))}
        </div>
      </div>
    </div>
  );
}
