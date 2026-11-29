import { useState } from 'preact/hooks';
import type { ChatMessage, ToolCallBadge } from '../lib/types';
import {
  BoardIcon,
  BotIcon,
  BrainIcon,
  CheckIcon,
  ChevronIcon,
  classifyToolCall,
  ClockIcon,
  ErrorIcon,
  SwarmIcon,
  ToolIcon,
} from './ChatIcons';

interface WorkedTimelineProps {
  message: ChatMessage;
}

function ToolRow({ tc }: { tc: ToolCallBadge }) {
  const pres = classifyToolCall(tc);
  const isRunning = tc.status === 'running';
  const isSpecial = pres.kind === 'subagent' || pres.kind === 'swarm' || pres.kind === 'board' || pres.kind === 'wait';

  const renderIcon = () => {
    switch (pres.kind) {
      case 'subagent':
        return <BotIcon size={14} />;
      case 'swarm':
        return <SwarmIcon size={14} />;
      case 'board':
        return <BoardIcon size={14} />;
      case 'wait':
        return <ClockIcon size={14} />;
      default:
        return <ToolIcon size={13} />;
    }
  };

  return (
    <div class={`worked-step worked-step-${tc.status} ${isSpecial ? `worked-kind-${pres.kind}` : ''}`}>
      <span class={`worked-step-icon ${isRunning ? 'is-pulsing' : ''}`}>
        {renderIcon()}
      </span>
      <span class="worked-step-body">
        {pres.roleBadge && (
          <span class={`role-badge role-badge-${pres.kind}`}>{pres.roleBadge}</span>
        )}
        <span class="worked-step-label">{pres.label}</span>
      </span>
      <span class={`worked-step-status status-${tc.status}`} aria-label={tc.status}>
        {isRunning ? (
          <span class="spinner-ring" />
        ) : tc.status === 'done' ? (
          <CheckIcon size={12} />
        ) : (
          <ErrorIcon size={12} />
        )}
      </span>
    </div>
  );
}

export function WorkedTimeline({ message }: WorkedTimelineProps) {
  const toolCalls = message.toolCalls ?? [];
  const hasThinking = Boolean(message.thinking);
  const stepCount = (hasThinking ? 1 : 0) + toolCalls.length;

  if (stepCount === 0) return null;

  const hasRunningTool = toolCalls.some((tc) => tc.status === 'running');
  const isWorking = Boolean(message.streaming && (!message.content || hasRunningTool));

  const [manualOpen, setManualOpen] = useState<boolean | null>(null);
  const isOpen = manualOpen !== null ? manualOpen : isWorking;

  const hasSubagentOrSwarm = toolCalls.some((tc) => {
    const k = classifyToolCall(tc).kind;
    return k === 'subagent' || k === 'swarm';
  });

  const stepLabel = stepCount === 1 ? '1 step' : `${stepCount} steps`;

  return (
    <div class={`worked-group ${isWorking ? 'is-working' : ''} ${isOpen ? 'is-open' : ''}`}>
      <button
        type="button"
        class="worked-pill"
        aria-expanded={isOpen}
        onClick={() => setManualOpen(!isOpen)}
      >
        <span class="worked-pill-left">
          {isWorking ? (
            <span class="worked-pulse-wrap">
              <span class="spinner-ring" />
            </span>
          ) : (
            <span class="worked-done-dot" />
          )}
          <span class={`worked-pill-label ${isWorking ? 'shimmer-text' : ''}`}>
            {isWorking ? (
              <>
                Working
                <span class="working-dots" aria-hidden="true">
                  <span>.</span>
                  <span>.</span>
                  <span>.</span>
                </span>
                {stepCount > 0 && <span class="worked-count"> · {stepLabel}</span>}
              </>
            ) : (
              <>
                Worked<span class="worked-count"> · {stepLabel}</span>
              </>
            )}
          </span>
          {hasSubagentOrSwarm && (
            <span class="worked-swarm-chip" title="Includes Subagent / Swarm activity">
              <SwarmIcon size={11} />
            </span>
          )}
        </span>
        <ChevronIcon size={13} open={isOpen} className="worked-chev" />
      </button>

      {isOpen && (
        <div class="worked-timeline">
          {hasThinking && (
            <details class="worked-thinking" open={isWorking && !message.content}>
              <summary class="worked-thinking-summary">
                <span class={`worked-step-icon ${isWorking && !message.content ? 'is-pulsing' : ''}`}>
                  <BrainIcon size={13} />
                </span>
                <span>{isWorking && !message.content ? 'Thinking…' : 'Thought'}</span>
              </summary>
              <div class="worked-thinking-body">{message.thinking}</div>
            </details>
          )}
          {toolCalls.map((tc) => (
            <ToolRow key={tc.id} tc={tc} />
          ))}
        </div>
      )}
    </div>
  );
}
