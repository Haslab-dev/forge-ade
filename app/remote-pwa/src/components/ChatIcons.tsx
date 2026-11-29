import type { ToolCallBadge } from '../lib/types';

interface IconProps {
  size?: number;
  className?: string;
}

export function BotIcon({ size = 15, className = '' }: IconProps) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
      stroke-linecap="round"
      stroke-linejoin="round"
      class={className}
      aria-hidden="true"
    >
      <path d="M12 8V4H8" />
      <rect width="16" height="12" x="4" y="8" rx="3" />
      <path d="M2 14h2" />
      <path d="M20 14h2" />
      <path d="M15 13v2" />
      <path d="M9 13v2" />
    </svg>
  );
}

export function SwarmIcon({ size = 15, className = '' }: IconProps) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
      stroke-linecap="round"
      stroke-linejoin="round"
      class={className}
      aria-hidden="true"
    >
      <circle cx="12" cy="5" r="2.5" />
      <circle cx="5.5" cy="17.5" r="2.5" />
      <circle cx="18.5" cy="17.5" r="2.5" />
      <path d="M10.4 7.1 7 15.2" />
      <path d="M13.6 7.1 17 15.2" />
      <path d="M8 17.5h8" />
    </svg>
  );
}

export function BoardIcon({ size = 15, className = '' }: IconProps) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
      stroke-linecap="round"
      stroke-linejoin="round"
      class={className}
      aria-hidden="true"
    >
      <path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z" />
    </svg>
  );
}

export function ClockIcon({ size = 15, className = '' }: IconProps) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
      stroke-linecap="round"
      stroke-linejoin="round"
      class={className}
      aria-hidden="true"
    >
      <circle cx="12" cy="12" r="9" />
      <polyline points="12 7 12 12 15.5 14" />
    </svg>
  );
}

export function SparkleIcon({ size = 14, className = '' }: IconProps) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
      stroke-linecap="round"
      stroke-linejoin="round"
      class={className}
      aria-hidden="true"
    >
      <path d="m12 3-1.9 5.8a2 2 0 0 1-1.3 1.3L3 12l5.8 1.9a2 2 0 0 1 1.3 1.3L12 21l1.9-5.8a2 2 0 0 1 1.3-1.3L21 12l-5.8-1.9a2 2 0 0 1-1.3-1.3Z" />
    </svg>
  );
}

export function TerminalIcon({ size = 14, className = '' }: IconProps) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
      stroke-linecap="round"
      stroke-linejoin="round"
      class={className}
      aria-hidden="true"
    >
      <polyline points="4 17 10 11 4 5" />
      <line x1="12" x2="20" y1="19" y2="19" />
    </svg>
  );
}

export function CpuIcon({ size = 14, className = '' }: IconProps) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
      stroke-linecap="round"
      stroke-linejoin="round"
      class={className}
      aria-hidden="true"
    >
      <rect width="14" height="14" x="5" y="5" rx="2" />
      <rect width="6" height="6" x="9" y="9" rx="1" />
      <path d="M15 2v3" />
      <path d="M15 19v3" />
      <path d="M2 15h3" />
      <path d="M2 9h3" />
      <path d="M19 15h3" />
      <path d="M19 9h3" />
      <path d="M9 2v3" />
      <path d="M9 19v3" />
    </svg>
  );
}

export function BrainIcon({ size = 14, className = '' }: IconProps) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
      stroke-linecap="round"
      stroke-linejoin="round"
      class={className}
      aria-hidden="true"
    >
      <path d="M9.5 2A2.5 2.5 0 0 1 12 4.5v15a2.5 2.5 0 0 1-4.96.44 2.5 2.5 0 0 1-2.96-3.08 3 3 0 0 1-.34-5.58 2.5 2.5 0 0 1 1.32-4.24 2.5 2.5 0 0 1 1.98-3A2.5 2.5 0 0 1 9.5 2Z" />
      <path d="M14.5 2A2.5 2.5 0 0 0 12 4.5v15a2.5 2.5 0 0 0 4.96.44 2.5 2.5 0 0 0 2.96-3.08 3 3 0 0 0 .34-5.58 2.5 2.5 0 0 0-1.32-4.24 2.5 2.5 0 0 0-1.98-3A2.5 2.5 0 0 0 14.5 2Z" />
    </svg>
  );
}

export function ToolIcon({ size = 14, className = '' }: IconProps) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
      stroke-linecap="round"
      stroke-linejoin="round"
      class={className}
      aria-hidden="true"
    >
      <path d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94l-3.76 3.76z" />
    </svg>
  );
}

export function ChevronIcon({ size = 13, open = false, className = '' }: IconProps & { open?: boolean }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="2.2"
      stroke-linecap="round"
      stroke-linejoin="round"
      class={className}
      style={{
        transform: open ? 'rotate(90deg)' : 'rotate(0deg)',
        transition: 'transform 160ms ease',
      }}
      aria-hidden="true"
    >
      <polyline points="9 18 15 12 9 6" />
    </svg>
  );
}

export function CheckIcon({ size = 13, className = '' }: IconProps) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="2.5"
      stroke-linecap="round"
      stroke-linejoin="round"
      class={className}
      aria-hidden="true"
    >
      <polyline points="20 6 9 17 4 12" />
    </svg>
  );
}

export function ErrorIcon({ size = 13, className = '' }: IconProps) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="2.5"
      stroke-linecap="round"
      stroke-linejoin="round"
      class={className}
      aria-hidden="true"
    >
      <line x1="18" y1="6" x2="6" y2="18" />
      <line x1="6" y1="6" x2="18" y2="18" />
    </svg>
  );
}

export type ToolKind = 'subagent' | 'swarm' | 'board' | 'wait' | 'tool';

export interface ToolPresentation {
  kind: ToolKind;
  label: string;
  roleBadge?: string;
  detail?: string;
}

function parseArgs(input?: string): Record<string, unknown> | null {
  if (!input) return null;
  try {
    const parsed = JSON.parse(input);
    return parsed && typeof parsed === 'object' ? (parsed as Record<string, unknown>) : null;
  } catch {
    return null;
  }
}

function clamp(s: string, max = 48): string {
  const clean = s.replace(/\s+/g, ' ').trim();
  return clean.length > max ? `${clean.slice(0, max - 1)}…` : clean;
}

export function classifyToolCall(tc: ToolCallBadge): ToolPresentation {
  const nl = tc.name.toLowerCase();
  const args = parseArgs(tc.input);

  const isSwarm = nl === 'swarm' || nl === 'swarm_wait' || nl === 'read_board' || nl === 'post_message';
  const isSubagent =
    nl !== 'manage_subagents' &&
    (nl === 'invoke_subagent' || nl === 'subagent' || nl === 'task' || nl === 'spawn_subagent' || nl.includes('subagent'));

  if (nl === 'read_board') {
    const since = typeof args?.since === 'number' ? `Read since #${args.since}` : 'Read messages';
    return { kind: 'board', label: since, roleBadge: 'Board' };
  }

  if (nl === 'post_message') {
    const text = typeof args?.text === 'string' && args.text.trim() ? clamp(args.text) : 'Posted update';
    return { kind: 'board', label: text, roleBadge: 'Board' };
  }

  if (nl === 'swarm_wait') {
    const since = typeof args?.since === 'number' ? `Waiting after #${args.since}` : 'Waiting for updates';
    return { kind: 'wait', label: since, roleBadge: 'Swarm' };
  }

  if (nl === 'swarm' || isSwarm) {
    const action = typeof args?.action === 'string' ? args.action : '';
    const target = typeof args?.name === 'string' ? args.name : typeof args?.title === 'string' ? clamp(args.title, 32) : '';
    const label = action ? (target ? `${action} · ${target}` : action) : tc.name;
    return { kind: 'swarm', label, roleBadge: 'Swarm' };
  }

  if (isSubagent) {
    const agentName =
      typeof args?.name === 'string'
        ? args.name
        : typeof args?.agent === 'string'
          ? args.agent
          : typeof args?.subagent_type === 'string'
            ? args.subagent_type
            : typeof args?.role === 'string'
              ? args.role
              : '';
    const desc =
      typeof args?.description === 'string'
        ? clamp(args.description, 40)
        : typeof args?.prompt === 'string'
          ? clamp(args.prompt, 40)
          : '';
    const label = agentName ? (desc ? `${agentName} · ${desc}` : agentName) : desc || tc.name;
    return { kind: 'subagent', label, roleBadge: 'Subagent' };
  }

  return {
    kind: 'tool',
    label: tc.detail || tc.name,
  };
}
