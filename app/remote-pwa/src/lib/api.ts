import type {
  BoardTask,
  DiffHunk,
  FileInfo,
  FileReadResult,
  GitStatusResult,
  HostInfo,
  PairingCredentials,
  RemoteDevice,
  ThemeSummary,
} from './types';

export class ApiError extends Error {
  readonly status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

async function requestJson<T>(
  creds: PairingCredentials,
  path: string,
  init?: RequestInit
): Promise<T> {
  const url = `${creds.hostUrl}${path}`;
  const res = await fetch(url, {
    ...init,
    headers: {
      Accept: 'application/json',
      Authorization: `Bearer ${creds.token}`,
      ...(init?.body ? { 'Content-Type': 'application/json' } : {}),
      ...(init?.headers ?? {}),
    },
  });

  if (!res.ok) {
    let msg = `HTTP ${res.status}`;
    try {
      const body = (await res.json()) as { error?: string; message?: string };
      if (body.error || body.message) {
        msg = body.error ?? body.message ?? msg;
      }
    } catch {
      // ignore non-JSON error body
    }
    throw new ApiError(res.status, msg);
  }

  return (await res.json()) as T;
}

export async function fetchHealth(hostUrl: string): Promise<{ ok: boolean; status?: string }> {
  const res = await fetch(`${hostUrl}/health`, { headers: { Accept: 'application/json' } });
  if (!res.ok) throw new ApiError(res.status, `Health check failed (${res.status})`);
  return (await res.json()) as { ok: boolean; status?: string };
}

export function fetchInfo(creds: PairingCredentials): Promise<HostInfo> {
  return requestJson<HostInfo>(creds, '/api/info');
}

export async function fetchFileTree(creds: PairingCredentials, path = ''): Promise<FileInfo[]> {
  const q = path ? `?path=${encodeURIComponent(path)}` : '';
  const data = await requestJson<FileInfo[] | { entries?: FileInfo[]; files?: FileInfo[] }>(
    creds,
    `/api/fs/tree${q}`
  );
  if (Array.isArray(data)) return data;
  return data.entries ?? data.files ?? [];
}

export async function fetchFileRead(creds: PairingCredentials, path: string): Promise<FileReadResult> {
  const data = await requestJson<FileReadResult | string>(
    creds,
    `/api/fs/read?path=${encodeURIComponent(path)}`
  );
  if (typeof data === 'string') {
    return { path, content: data };
  }
  return data;
}

export function fetchGitStatus(creds: PairingCredentials): Promise<GitStatusResult> {
  return requestJson<GitStatusResult>(creds, '/api/git/status');
}

export async function fetchGitDiff(
  creds: PairingCredentials,
  path: string
): Promise<{ hunks: DiffHunk[]; raw?: string }> {
  const data = await requestJson<DiffHunk[] | { hunks?: DiffHunk[]; diff?: string; raw?: string }>(
    creds,
    `/api/git/diff?path=${encodeURIComponent(path)}`
  );
  if (Array.isArray(data)) {
    return { hunks: data };
  }
  return {
    hunks: data.hunks ?? [],
    raw: data.diff ?? data.raw,
  };
}

export async function fetchBoardTasks(creds: PairingCredentials): Promise<BoardTask[]> {
  const data = await requestJson<BoardTask[] | { tasks?: BoardTask[] }>(creds, '/api/board/tasks');
  if (Array.isArray(data)) return data;
  return data.tasks ?? [];
}

export async function fetchDevices(creds: PairingCredentials): Promise<RemoteDevice[]> {
  const data = await requestJson<RemoteDevice[] | { devices?: RemoteDevice[] }>(creds, '/api/devices');
  if (Array.isArray(data)) return data;
  return data.devices ?? [];
}

export function revokeDevice(creds: PairingCredentials, deviceId: string): Promise<{ ok: boolean }> {
  return requestJson<{ ok: boolean }>(creds, '/api/devices/revoke', {
    method: 'POST',
    body: JSON.stringify({ deviceId }),
  });
}

export function fetchTheme(creds: PairingCredentials): Promise<ThemeSummary> {
  return requestJson<ThemeSummary>(creds, '/api/theme');
}

export async function fetchBackgroundImageUrl(creds: PairingCredentials): Promise<string> {
  const res = await fetch(`${creds.hostUrl}/api/theme/background`, {
    headers: {
      Authorization: `Bearer ${creds.token}`,
    },
  });
  if (!res.ok) {
    throw new ApiError(res.status, `Failed to load background image (${res.status})`);
  }
  const blob = await res.blob();
  return URL.createObjectURL(blob);
}
