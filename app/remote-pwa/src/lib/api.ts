import type {
  BoardTask,
  BotSummary,
  BotTaskView,
  DiffHunk,
  FileInfo,
  FileReadResult,
  GitStatusResult,
  HostInfo,
  ModelSummary,
  PairingCredentials,
  PetConfig,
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
  const data = await requestJson<
    FileInfo[] | { tree?: FileInfo | FileInfo[]; entries?: FileInfo[]; files?: FileInfo[] }
  >(creds, `/api/fs/tree${q}`);
  if (Array.isArray(data)) return data;
  if (Array.isArray(data.tree)) return data.tree;
  if (data.tree && Array.isArray(data.tree.children)) return data.tree.children;
  if (data.tree && data.tree.path) return [data.tree];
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
    body: JSON.stringify({ id: deviceId, deviceId }),
  });
}

export function writeFileContent(
  creds: PairingCredentials,
  path: string,
  content: string
): Promise<{ ok: boolean; path: string; size: number }> {
  return requestJson<{ ok: boolean; path: string; size: number }>(creds, '/api/fs/write', {
    method: 'POST',
    body: JSON.stringify({ path, content }),
  });
}

export function gitStageFiles(creds: PairingCredentials, paths: string[]): Promise<{ ok: boolean }> {
  return requestJson<{ ok: boolean }>(creds, '/api/git/stage', {
    method: 'POST',
    body: JSON.stringify({ paths }),
  });
}

export function gitUnstageFiles(creds: PairingCredentials, paths: string[]): Promise<{ ok: boolean }> {
  return requestJson<{ ok: boolean }>(creds, '/api/git/unstage', {
    method: 'POST',
    body: JSON.stringify({ paths }),
  });
}

export function gitCommit(creds: PairingCredentials, message: string): Promise<{ ok: boolean }> {
  return requestJson<{ ok: boolean }>(creds, '/api/git/commit', {
    method: 'POST',
    body: JSON.stringify({ message }),
  });
}

export async function fetchModelsForAgent(
  creds: PairingCredentials,
  sessionId: string,
  agentId: string
): Promise<ModelSummary[]> {
  const params = new URLSearchParams();
  if (sessionId) params.set('sessionId', sessionId);
  if (agentId) params.set('agentId', agentId);
  const data = await requestJson<{ models?: ModelSummary[] }>(
    creds,
    `/api/models?${params.toString()}`
  );
  return data.models ?? [];
}

export async function fetchBots(creds: PairingCredentials): Promise<BotSummary[]> {
  const data = await requestJson<{ bots?: BotSummary[] }>(creds, '/api/bots');
  return data.bots ?? [];
}

export async function createBot(
  creds: PairingCredentials,
  payload: {
    name: string;
    role?: string;
    systemPrompt?: string;
    limitations?: string;
    avatar?: string;
    workspacePath?: string;
  }
): Promise<BotSummary> {
  const data = await requestJson<{ bot: BotSummary }>(creds, '/api/bots/create', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return data.bot;
}

export async function updateBot(
  creds: PairingCredentials,
  payload: {
    id: string;
    name?: string;
    role?: string;
    systemPrompt?: string;
    limitations?: string;
    workspacePath?: string;
    avatar?: string;
    paused?: boolean;
  }
): Promise<BotSummary> {
  const data = await requestJson<{ bot: BotSummary }>(creds, '/api/bots/update', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return data.bot;
}

export function deleteBot(creds: PairingCredentials, id: string): Promise<{ ok: boolean }> {
  return requestJson<{ ok: boolean }>(creds, '/api/bots/delete', {
    method: 'POST',
    body: JSON.stringify({ id }),
  });
}

export async function fetchBotTasks(creds: PairingCredentials, botId: string): Promise<BotTaskView[]> {
  const data = await requestJson<{ tasks?: BotTaskView[] }>(
    creds,
    `/api/bots/tasks?botId=${encodeURIComponent(botId)}`
  );
  return data.tasks ?? [];
}

export async function fetchBotAvatars(creds: PairingCredentials): Promise<string[]> {
  const data = await requestJson<{ avatars?: string[] }>(creds, '/api/bots/avatars');
  return data.avatars ?? [];
}

const avatarBlobCache = new Map<string, string>();

export async function fetchBotAvatarUrl(
  creds: PairingCredentials,
  name: string
): Promise<string | null> {
  const key = `${creds.hostUrl}::${name || 'default'}`;
  const cached = avatarBlobCache.get(key);
  if (cached) return cached;
  try {
    const res = await fetch(
      `${creds.hostUrl}/api/bots/avatar?name=${encodeURIComponent(name || '')}`,
      { headers: { Authorization: `Bearer ${creds.token}` } }
    );
    if (!res.ok) return null;
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    avatarBlobCache.set(key, url);
    return url;
  } catch {
    return null;
  }
}

export function fetchPetConfig(creds: PairingCredentials): Promise<PetConfig> {
  return requestJson<PetConfig>(creds, '/api/pet');
}

export function updatePetConfig(
  creds: PairingCredentials,
  payload: {
    showPet?: boolean;
    petId?: string;
    size?: number;
    offsetRight?: number;
    offsetBottom?: number;
  }
): Promise<PetConfig> {
  return requestJson<PetConfig>(creds, '/api/pet/update', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function fetchPetSpriteUrl(
  creds: PairingCredentials,
  petId: string
): Promise<string | null> {
  try {
    const res = await fetch(
      `${creds.hostUrl}/api/pet/sprite?id=${encodeURIComponent(petId)}`,
      { headers: { Authorization: `Bearer ${creds.token}` } }
    );
    if (!res.ok) return null;
    const blob = await res.blob();
    return URL.createObjectURL(blob);
  } catch {
    return null;
  }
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
