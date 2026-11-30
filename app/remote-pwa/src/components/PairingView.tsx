import { useCallback, useState } from 'preact/hooks';
import { normalizeHostUrl } from '../lib/auth';
import type { PairingCredentials } from '../lib/types';
import { QrScannerModal } from './QrScannerModal';

interface PairingViewProps {
  initialCreds?: PairingCredentials | null;
  error?: string | null;
  onPair: (creds: PairingCredentials) => void;
  onCancel?: () => void;
}

export function PairingView({ initialCreds, error, onPair, onCancel }: PairingViewProps) {
  const [hostUrl, setHostUrl] = useState(initialCreds?.hostUrl ?? '');
  const [token, setToken] = useState(initialCreds?.token ?? '');
  const [localError, setLocalError] = useState<string | null>(null);
  const [scannerOpen, setScannerOpen] = useState(false);

  const handleScan = useCallback(
    (creds: PairingCredentials) => {
      setScannerOpen(false);
      setLocalError(null);
      onPair(creds);
    },
    [onPair]
  );

  const handleCloseScanner = useCallback(() => {
    setScannerOpen(false);
  }, []);

  const handleSubmit = (e: Event) => {
    e.preventDefault();
    const normHost = normalizeHostUrl(hostUrl);
    const trimmedToken = token.trim();
    if (!normHost || !trimmedToken) {
      setLocalError('Both Host URL and Token are required.');
      return;
    }
    setLocalError(null);
    onPair({ hostUrl: normHost, token: trimmedToken });
  };

  return (
    <div class="scroll-pane" style={{ display: 'flex', flexDirection: 'column', justifyContent: 'center' }}>
      <div class="card" style={{ maxWidth: '460px', width: '100%', margin: '0 auto' }}>
        <h2 style={{ margin: '0 0 6px', fontSize: '18px' }}>Connect to Forge ADE</h2>
        <p style={{ margin: '0 0 14px', color: 'var(--text-muted)', fontSize: '13px' }}>
          Scan the pairing QR code from Forge ADE, or enter your host tunnel URL and device token below.
        </p>

        {(error || localError) && (
          <div class="banner banner-error" style={{ borderRadius: '8px', marginBottom: '12px' }}>
            <span>{localError ?? error}</span>
          </div>
        )}

        <button
          type="button"
          class="btn btn-primary"
          style={{ width: '100%', marginBottom: '12px' }}
          onClick={() => setScannerOpen(true)}
        >
          Scan QR Code
        </button>

        <div
          style={{
            display: 'flex',
            alignItems: 'center',
            gap: '8px',
            marginBottom: '12px',
            color: 'var(--text-muted)',
            fontSize: '11px',
            textTransform: 'uppercase',
            letterSpacing: '0.04em',
          }}
        >
          <div style={{ flex: 1, height: '1px', background: 'var(--border)' }} />
          <span>or enter manually</span>
          <div style={{ flex: 1, height: '1px', background: 'var(--border)' }} />
        </div>

        <form onSubmit={handleSubmit} style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
          <label style={{ fontSize: '12px', color: 'var(--text-muted)' }}>
            Host URL
            <input
              class="input"
              type="url"
              placeholder="https://xxxx.trycloudflare.com"
              value={hostUrl}
              onInput={(e) => setHostUrl((e.target as HTMLInputElement).value)}
              style={{ marginTop: '4px' }}
              required
            />
          </label>

          <label style={{ fontSize: '12px', color: 'var(--text-muted)' }}>
            Device Token
            <input
              class="input"
              type="password"
              placeholder="Paste device token"
              value={token}
              onInput={(e) => setToken((e.target as HTMLInputElement).value)}
              style={{ marginTop: '4px' }}
              required
            />
          </label>

          <div style={{ display: 'flex', gap: '8px', marginTop: '6px' }}>
            <button type="submit" class="btn" style={{ flex: 1 }}>
              Connect
            </button>
            {onCancel && (
              <button type="button" class="btn" onClick={onCancel}>
                Cancel
              </button>
            )}
          </div>
        </form>
      </div>

      {scannerOpen && <QrScannerModal onScan={handleScan} onClose={handleCloseScanner} />}
    </div>
  );
}
