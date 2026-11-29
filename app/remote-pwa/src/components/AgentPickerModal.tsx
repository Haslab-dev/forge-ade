import { useState } from 'preact/hooks';
import type { AgentSummary, Role } from '../lib/types';
import { BotIcon, CheckIcon, SparkleIcon, TerminalIcon } from './ChatIcons';

interface Props {
  agents: AgentSummary[];
  activeAgent: string;
  role: Role;
  onClose: () => void;
  onSelect: (id: string) => Promise<void>;
}

export function AgentPickerModal({ agents, activeAgent, role, onClose, onSelect }: Props) {
  const [error, setError] = useState<string | null>(null);
  const [picking, setPicking] = useState<string | null>(null);

  const builtIn = agents.filter((a) => a.id === 'internal' || a.kind === 'internal' || a.kind === 'builtin');
  const acpAgents = agents.filter((a) => !builtIn.includes(a));

  const pick = async (id: string) => {
    setError(null);
    setPicking(id);
    try {
      await onSelect(id);
      onClose();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to switch agent');
    } finally {
      setPicking(null);
    }
  };

  const renderRow = (a: AgentSummary) => {
    const active = a.id === activeAgent || (!activeAgent && a.id === 'internal');
    const isBuiltIn = a.id === 'internal' || a.kind === 'internal' || a.kind === 'builtin';
    const disabled = role !== 'full_control' || !a.available || picking !== null;

    return (
      <button
        key={a.id}
        type="button"
        class={`agent-row ${active ? 'active' : ''} ${!a.available ? 'unavailable' : ''}`}
        disabled={disabled}
        onClick={() => void pick(a.id)}
      >
        <span class={`agent-row-icon ${isBuiltIn ? 'builtin' : 'acp'}`}>
          {isBuiltIn ? <SparkleIcon size={16} /> : a.kind === 'acp' ? <TerminalIcon size={16} /> : <BotIcon size={16} />}
        </span>
        <span class="agent-row-main">
          <span class="agent-row-name">{a.name || a.id}</span>
          <span class="agent-row-meta">
            <span class={`kind-badge ${isBuiltIn ? 'kind-builtin' : 'kind-acp'}`}>
              {isBuiltIn ? 'Built-in' : (a.kind || 'ACP').toUpperCase()}
            </span>
            <span class={`avail-dot ${a.available ? 'avail-on' : 'avail-off'}`} />
            <span>{a.available ? 'Ready' : 'Unavailable'}</span>
          </span>
        </span>
        <span class="agent-row-check">
          {picking === a.id ? <span class="spinner-ring" /> : active ? <CheckIcon size={15} /> : null}
        </span>
      </button>
    );
  };

  return (
    <div class="sheet-backdrop" onClick={onClose}>
      <div class="sheet" onClick={(e) => e.stopPropagation()}>
        <div class="sheet-handle" />
        <div class="sheet-head">
          <strong>Select Agent</strong>
          <button type="button" class="btn btn-sm" onClick={onClose}>Close</button>
        </div>
        {error && <div class="banner banner-error">{error}</div>}
        <div class="sheet-body">
          {agents.length === 0 ? (
            <div class="muted-center">No agents reported by host</div>
          ) : (
            <>
              {builtIn.length > 0 && (
                <div>
                  <div class="group-title">Built-in</div>
                  {builtIn.map(renderRow)}
                </div>
              )}
              {acpAgents.length > 0 && (
                <div>
                  <div class="group-title">ACP Agents</div>
                  {acpAgents.map(renderRow)}
                </div>
              )}
            </>
          )}
        </div>
      </div>
    </div>
  );
}
