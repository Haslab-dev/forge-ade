import { useState } from 'preact/hooks';
import type { ModelSummary, Role } from '../lib/types';

interface Props {
  models: ModelSummary[];
  activeModel: string;
  role: Role;
  onClose: () => void;
  onSelect: (id: string) => Promise<void>;
}

export function ModelPickerModal({ models, activeModel, role, onClose, onSelect }: Props) {
  const [error, setError] = useState<string | null>(null);
  const groups = new Map<string, ModelSummary[]>();
  for (const m of models) {
    const k = m.provider || 'other';
    groups.set(k, [...(groups.get(k) ?? []), m]);
  }

  const pick = async (id: string) => {
    setError(null);
    try {
      await onSelect(id);
      onClose();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to set model');
    }
  };

  return (
    <div class="sheet-backdrop" onClick={onClose}>
      <div class="sheet" onClick={(e) => e.stopPropagation()}>
        <div class="sheet-handle" />
        <div class="sheet-head">
          <strong>Select model</strong>
          <button class="btn btn-sm" onClick={onClose}>Close</button>
        </div>
        {error && <div class="banner banner-error">{error}</div>}
        <div class="sheet-body">
          {models.length === 0 && <div class="muted-center">No models available</div>}
          {[...groups.entries()].map(([provider, list]) => (
            <div key={provider}>
              <div class="group-title">{provider}</div>
              {list.map((m) => {
                const active = m.active || m.id === activeModel;
                return (
                  <button
                    key={m.id}
                    class={`model-row ${active ? 'active' : ''}`}
                    disabled={role !== 'full_control'}
                    onClick={() => void pick(m.id)}
                  >
                    <span>{m.name || m.id}</span>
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
