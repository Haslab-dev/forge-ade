import { useEffect, useState } from 'preact/hooks';
import { createBot, fetchBotAvatars } from '../lib/api';
import type { BotSummary, PairingCredentials } from '../lib/types';
import { BotAvatar } from './BotAvatar';

interface NewBotModalProps {
  creds: PairingCredentials;
  onClose: () => void;
  onCreated: (bot: BotSummary) => void;
}

export function NewBotModal({ creds, onClose, onCreated }: NewBotModalProps) {
  const [name, setName] = useState('');
  const [role, setRole] = useState('Assistant');
  const [systemPrompt, setSystemPrompt] = useState('');
  const [limitations, setLimitations] = useState('');
  const [avatar, setAvatar] = useState('01_grok_futuristic_bot.png');
  const [avatars, setAvatars] = useState<string[]>([]);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    void fetchBotAvatars(creds).then(setAvatars).catch(() => {});
  }, [creds]);

  const handleSubmit = async (e: Event) => {
    e.preventDefault();
    if (!name.trim() || saving) return;
    setSaving(true);
    setError(null);
    try {
      const bot = await createBot(creds, {
        name: name.trim(),
        role: role.trim() || 'Assistant',
        systemPrompt: systemPrompt.trim(),
        limitations: limitations.trim(),
        avatar,
      });
      onCreated(bot);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create bot');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div class="dt-modal-backdrop" onClick={onClose}>
      <div
        class="dt-model-modal"
        style={{ width: '460px', height: 'auto', maxHeight: '85vh', padding: '16px' }}
        onClick={(e) => e.stopPropagation()}
      >
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '12px' }}>
          <strong style={{ fontSize: '14px' }}>Create New Bot</strong>
          <button class="dt-icon-btn" onClick={onClose}>×</button>
        </div>

        <form onSubmit={handleSubmit} style={{ display: 'flex', flexDirection: 'column', gap: '10px', overflowY: 'auto' }}>
          {avatars.length > 0 && (
            <div>
              <div style={{ fontSize: '11.5px', color: 'var(--text-muted)', marginBottom: '6px' }}>Avatar</div>
              <div style={{ display: 'grid', gridTemplateColumns: 'repeat(7, 1fr)', gap: '6px' }}>
                {avatars.slice(0, 14).map((av) => (
                  <button
                    key={av}
                    type="button"
                    style={{
                      border: av === avatar ? '2px solid var(--accent)' : '1px solid transparent',
                      borderRadius: '8px',
                      padding: '2px',
                      background: 'transparent',
                      cursor: 'pointer',
                    }}
                    onClick={() => setAvatar(av)}
                  >
                    <BotAvatar creds={creds} avatar={av} name={name || 'Bot'} size={36} radius={6} />
                  </button>
                ))}
              </div>
            </div>
          )}

          <label style={{ fontSize: '11.5px', color: 'var(--text-muted)' }}>
            Bot Name
            <input
              class="input"
              style={{ width: '100%', marginTop: '4px' }}
              placeholder="e.g. Bewustein"
              value={name}
              onInput={(e) => setName((e.target as HTMLInputElement).value)}
              required
            />
          </label>

          <label style={{ fontSize: '11.5px', color: 'var(--text-muted)' }}>
            Role
            <input
              class="input"
              style={{ width: '100%', marginTop: '4px' }}
              placeholder="e.g. Assistant, Reviewer"
              value={role}
              onInput={(e) => setRole((e.target as HTMLInputElement).value)}
            />
          </label>

          <label style={{ fontSize: '11.5px', color: 'var(--text-muted)' }}>
            System Prompt / Persona
            <textarea
              class="dt-git-commit-input"
              style={{ minHeight: '72px', marginTop: '4px' }}
              placeholder="Standing instructions for this bot…"
              value={systemPrompt}
              onInput={(e) => setSystemPrompt((e.target as HTMLTextAreaElement).value)}
            />
          </label>

          <label style={{ fontSize: '11.5px', color: 'var(--text-muted)' }}>
            Limitations
            <input
              class="input"
              style={{ width: '100%', marginTop: '4px' }}
              placeholder="Optional boundaries…"
              value={limitations}
              onInput={(e) => setLimitations((e.target as HTMLInputElement).value)}
            />
          </label>

          {error && <div class="banner banner-error">{error}</div>}

          <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '8px', marginTop: '6px' }}>
            <button type="button" class="btn btn-sm" onClick={onClose}>Cancel</button>
            <button type="submit" class="btn btn-primary btn-sm" disabled={saving || !name.trim()}>
              {saving ? 'Creating…' : 'Create Bot'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
