import type { PairingCredentials } from './types';

const STORAGE_KEY = 'forge_ade_remote_auth_v1';

export function normalizeHostUrl(raw: string): string {
  let trimmed = raw.trim();
  if (!trimmed) return '';
  if (!/^https?:\/\//i.test(trimmed)) {
    trimmed = `https://${trimmed}`;
  }
  return trimmed.replace(/\/+$/, '');
}

function validateAndNormalizeHostUrl(rawHost: string): string | null {
  const trimmed = rawHost.trim();
  if (!trimmed) return null;
  if (/^[a-zA-Z][a-zA-Z0-9+.-]*:/.test(trimmed) && !/^https?:\/\//i.test(trimmed)) {
    return null;
  }
  const normalized = normalizeHostUrl(trimmed);
  try {
    const parsed = new URL(normalized);
    if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
      return null;
    }
    if (!parsed.hostname) return null;
    return normalized;
  } catch {
    return null;
  }
}

/**
 * Parses a QR pairing payload into `{ hostUrl, token }`, or returns `null` if invalid.
 * Supports:
 * - Full pairing URL with hash (`https://.../#host=...&token=...`) or query params (`?host=...&token=...`)
 * - JSON payload (`{"host":"...","token":"..."}` or `{"hostUrl":"...","token":"..."}`)
 */
export function parsePairingPayload(raw: string): PairingCredentials | null {
  const trimmed = raw.trim();
  if (!trimmed) return null;

  let rawHost = '';
  let rawToken = '';

  if (trimmed.startsWith('{')) {
    try {
      const parsed = JSON.parse(trimmed) as Record<string, unknown>;
      if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
        if (typeof parsed.hostUrl === 'string') {
          rawHost = parsed.hostUrl;
        } else if (typeof parsed.host === 'string') {
          rawHost = parsed.host;
        }
        if (typeof parsed.token === 'string') {
          rawToken = parsed.token;
        }
      }
    } catch {
      return null;
    }
  } else {
    try {
      const url = new URL(trimmed);
      if (url.protocol !== 'http:' && url.protocol !== 'https:') {
        return null;
      }
      const hashParams = url.hash.length > 1 ? new URLSearchParams(url.hash.slice(1)) : null;
      rawHost = hashParams?.get('host') ?? url.searchParams.get('host') ?? '';
      rawToken = hashParams?.get('token') ?? url.searchParams.get('token') ?? '';
    } catch {
      return null;
    }
  }

  const hostUrl = validateAndNormalizeHostUrl(rawHost);
  const token = rawToken.trim();
  if (!hostUrl || !token) return null;

  return { hostUrl, token };
}

/**
 * Parses `#host=...&token=...` from `window.location.hash` on startup,
 * immediately strips the hash via `history.replaceState` so tokens never leak,
 * and persists `{ hostUrl, token }` in localStorage.
 */
export function loadAndStripHashCredentials(): PairingCredentials | null {
  const hash = window.location.hash;
  if (hash && hash.length > 1) {
    const raw = hash.startsWith('#') ? hash.slice(1) : hash;
    const params = new URLSearchParams(raw);
    const hostParam = params.get('host');
    const tokenParam = params.get('token');

    // Always strip hash if pairing params were present
    if (hostParam || tokenParam) {
      window.history.replaceState(
        null,
        '',
        window.location.pathname + window.location.search
      );
    }

    if (hostParam && tokenParam) {
      const creds: PairingCredentials = {
        hostUrl: normalizeHostUrl(hostParam),
        token: tokenParam.trim(),
      };
      saveCredentials(creds);
      return creds;
    }
  }

  return getStoredCredentials();
}

export function getStoredCredentials(): PairingCredentials | null {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as Partial<PairingCredentials>;
    if (typeof parsed.hostUrl === 'string' && typeof parsed.token === 'string' && parsed.hostUrl && parsed.token) {
      return {
        hostUrl: normalizeHostUrl(parsed.hostUrl),
        token: parsed.token,
      };
    }
    return null;
  } catch {
    return null;
  }
}

export function saveCredentials(creds: PairingCredentials): PairingCredentials {
  const normalized: PairingCredentials = {
    hostUrl: normalizeHostUrl(creds.hostUrl),
    token: creds.token.trim(),
  };
  window.localStorage.setItem(STORAGE_KEY, JSON.stringify(normalized));
  return normalized;
}

export function clearCredentials(): void {
  window.localStorage.removeItem(STORAGE_KEY);
}

export function toWebSocketUrl(hostUrl: string, path: string): string {
  const normalized = normalizeHostUrl(hostUrl);
  const wsBase = normalized.replace(/^http:\/\//i, 'ws://').replace(/^https:\/\//i, 'wss://');
  const cleanPath = path.startsWith('/') ? path : `/${path}`;
  return `${wsBase}${cleanPath}`;
}
