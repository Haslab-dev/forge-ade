import { useState } from 'preact/hooks';
import type { PendingApproval, Role } from '../lib/types';

interface ApprovalModalProps {
  approvals: PendingApproval[];
  role: Role;
  onRespond: (approval: PendingApproval, decision: string, optionId?: string, answer?: string) => Promise<void>;
}

export function ApprovalBannerAndModal({ approvals, role, onRespond }: ApprovalModalProps) {
  const [expanded, setExpanded] = useState(false);
  const [customAnswer, setCustomAnswer] = useState('');
  const [submitting, setSubmitting] = useState(false);

  if (approvals.length === 0) return null;
  const current = approvals[0];
  const isReadOnly = role === 'view_only';

  const submit = async (decision: string, optionId?: string, answer?: string) => {
    if (isReadOnly || submitting) return;
    setSubmitting(true);
    try {
      await onRespond(current, decision, optionId, answer);
      setCustomAnswer('');
      setExpanded(false);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <>
      {/* Sticky prominent banner */}
      <div class="approval-sticky">
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '8px' }}>
          <div style={{ minWidth: 0 }}>
            <div style={{ fontWeight: 700, fontSize: '13px', color: 'var(--amber)' }}>
              {current.kind === 'question' ? 'Agent Question' : 'Tool Approval Required'}
              {approvals.length > 1 ? ` (+${approvals.length - 1} more)` : ''}
            </div>
            <div style={{ fontSize: '12px', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
              {current.tool ? `${current.tool}: ` : ''}
              {current.title}
            </div>
          </div>

          <div style={{ display: 'flex', gap: '6px', flexShrink: 0 }}>
            {current.kind === 'permission' && !current.options?.length && (
              <>
                <button
                  class="btn btn-success btn-sm"
                  disabled={isReadOnly || submitting}
                  onClick={() => void submit('allow')}
                >
                  Allow
                </button>
                <button
                  class="btn btn-danger btn-sm"
                  disabled={isReadOnly || submitting}
                  onClick={() => void submit('deny')}
                >
                  Deny
                </button>
              </>
            )}
            <button class="btn btn-sm" onClick={() => setExpanded(true)}>
              Inspect
            </button>
          </div>
        </div>
        {isReadOnly && (
          <div style={{ fontSize: '11px', color: 'var(--text-muted)', marginTop: '4px' }}>
            view_only role: approvals must be granted from a full_control device.
          </div>
        )}
      </div>

      {/* Detailed Modal */}
      {expanded && (
        <div class="modal-backdrop" onClick={() => setExpanded(false)}>
          <div class="modal-sheet" onClick={(e) => e.stopPropagation()}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '10px' }}>
              <strong style={{ color: 'var(--amber)', fontSize: '15px' }}>
                {current.kind === 'question' ? 'Agent Question' : 'Tool Approval'}
              </strong>
              <button class="btn btn-sm" onClick={() => setExpanded(false)}>
                Close
              </button>
            </div>

            <div style={{ fontWeight: 600, marginBottom: '6px' }}>{current.title}</div>
            {current.description && (
              <p style={{ margin: '0 0 10px', color: 'var(--text-muted)', fontSize: '13px' }}>
                {current.description}
              </p>
            )}

            {current.arguments && Object.keys(current.arguments).length > 0 && (
              <pre class="code-block" style={{ marginBottom: '12px', maxHeight: '180px' }}>
                {JSON.stringify(current.arguments, null, 2)}
              </pre>
            )}

            {current.options && current.options.length > 0 && (
              <div style={{ display: 'flex', flexDirection: 'column', gap: '8px', marginBottom: '12px' }}>
                {current.options.map((opt) => (
                  <button
                    key={opt.optionId}
                    class="btn"
                    style={{ justifyContent: 'flex-start' }}
                    disabled={isReadOnly || submitting}
                    onClick={() => void submit(opt.kind ?? 'allow', opt.optionId, opt.name)}
                  >
                    {opt.name ?? opt.optionId}
                  </button>
                ))}
              </div>
            )}

            {current.kind === 'question' && (
              <div style={{ display: 'flex', gap: '8px', marginBottom: '12px' }}>
                <input
                  class="input"
                  placeholder="Type your answer..."
                  value={customAnswer}
                  disabled={isReadOnly || submitting}
                  onInput={(e) => setCustomAnswer((e.target as HTMLInputElement).value)}
                />
                <button
                  class="btn btn-primary"
                  disabled={isReadOnly || submitting || !customAnswer.trim()}
                  onClick={() => void submit('answer', undefined, customAnswer.trim())}
                >
                  Send
                </button>
              </div>
            )}

            {current.kind === 'permission' && (
              <div style={{ display: 'flex', gap: '8px' }}>
                <button
                  class="btn btn-success"
                  style={{ flex: 1 }}
                  disabled={isReadOnly || submitting}
                  onClick={() => void submit('allow')}
                >
                  Allow
                </button>
                <button
                  class="btn btn-danger"
                  style={{ flex: 1 }}
                  disabled={isReadOnly || submitting}
                  onClick={() => void submit('deny')}
                >
                  Deny
                </button>
              </div>
            )}
          </div>
        </div>
      )}
    </>
  );
}
