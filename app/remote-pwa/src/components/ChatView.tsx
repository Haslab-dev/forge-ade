import { useEffect, useRef, useState } from 'preact/hooks';
import type { ChatMessage, Role } from '../lib/types';

interface ChatViewProps {
  messages: ChatMessage[];
  role: Role;
  connected: boolean;
  isStreaming: boolean;
  onSendPrompt: (text: string) => Promise<void>;
  onCancelTurn: () => Promise<void>;
}

export function ChatView({
  messages,
  role,
  connected,
  isStreaming,
  onSendPrompt,
  onCancelTurn,
}: ChatViewProps) {
  const [draft, setDraft] = useState('');
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const endRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [messages.length, messages[messages.length - 1]?.content]);

  const isReadOnly = role === 'view_only';

  const handleSend = async (e: Event) => {
    e.preventDefault();
    const text = draft.trim();
    if (!text || isReadOnly || !connected || sending) return;
    setSending(true);
    setError(null);
    try {
      await onSendPrompt(text);
      setDraft('');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to send prompt');
    } finally {
      setSending(false);
    }
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0 }}>
      <div class="scroll-pane">
        {messages.length === 0 ? (
          <div style={{ textAlign: 'center', color: 'var(--text-muted)', marginTop: '48px' }}>
            <div style={{ fontSize: '15px', fontWeight: 600, marginBottom: '6px' }}>Agent Stream Ready</div>
            <div style={{ fontSize: '13px' }}>
              Streaming responses, thinking deltas, tool calls, and approval prompts appear here.
            </div>
          </div>
        ) : (
          <div class="msg-list">
            {messages.map((m) => (
              <div
                key={m.id}
                class={`msg ${
                  m.role === 'user' ? 'msg-user' : m.role === 'system' ? 'msg-system' : 'msg-assistant'
                }`}
              >
                {m.thinking && (
                  <div class="thinking-box">
                    <div style={{ fontWeight: 600, marginBottom: '2px', color: 'var(--amber)' }}>Thinking</div>
                    {m.thinking}
                  </div>
                )}

                <div>{m.content || (m.streaming ? '…' : '')}</div>

                {m.toolCalls && m.toolCalls.length > 0 && (
                  <div class="tool-badges">
                    {m.toolCalls.map((tc) => (
                      <span
                        key={tc.id}
                        class={`badge ${
                          tc.status === 'done'
                            ? 'badge-green'
                            : tc.status === 'error'
                              ? 'badge-red'
                              : 'badge-amber'
                        }`}
                      >
                        {tc.status === 'running' ? '● ' : tc.status === 'done' ? '✓ ' : '✕ '}
                        {tc.name}
                      </span>
                    ))}
                  </div>
                )}
              </div>
            ))}
            <div ref={endRef} />
          </div>
        )}
      </div>

      {error && (
        <div class="banner banner-error">
          <span>{error}</span>
          <button class="btn btn-sm" onClick={() => setError(null)}>
            Dismiss
          </button>
        </div>
      )}

      <form class="composer" onSubmit={handleSend}>
        <textarea
          class="textarea"
          rows={1}
          placeholder={
            isReadOnly
              ? 'Read-only (view_only role)'
              : connected
                ? 'Send a prompt to the agent…'
                : 'Waiting for connection…'
          }
          value={draft}
          disabled={isReadOnly || !connected}
          onInput={(e) => setDraft((e.target as HTMLTextAreaElement).value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && !e.shiftKey) {
              e.preventDefault();
              void handleSend(e);
            }
          }}
          style={{ resize: 'none', maxHeight: '110px' }}
        />
        {isStreaming && !isReadOnly ? (
          <button type="button" class="btn btn-danger" onClick={() => void onCancelTurn()}>
            Stop
          </button>
        ) : (
          <button
            type="submit"
            class="btn btn-primary"
            disabled={isReadOnly || !connected || sending || !draft.trim()}
          >
            Send
          </button>
        )}
      </form>
    </div>
  );
}
