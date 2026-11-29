import { toWebSocketUrl } from './auth';
import {
  EXPECTED_PROTOCOL_VERSION,
  type AgentEvent,
  type AgentSessionSummary,
  type AgentSummary,
  type ModelSummary,
  type ConnectionState,
  type PairingCredentials,
  type PtySessionInfo,
  type Role,
} from './types';

function makeUuid(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID();
  }
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
    const r = (Math.random() * 16) | 0;
    const v = c === 'x' ? r : (r & 0x3) | 0x8;
    return v.toString(16);
  });
}

export interface AgentAuthOk {
  protocolVersion: number;
  epoch: string;
  latestSeq: number;
  role: Role;
}

export interface AgentWsCallbacks {
  onStateChange: (state: ConnectionState, detail?: string) => void;
  onAuthOk: (info: AgentAuthOk, versionMismatch: boolean) => void;
  onEvent: (ev: AgentEvent) => void;
  onGap: (expectedSeq: number, latestSeq: number) => void;
}

interface PendingReq {
  resolve: (result: unknown) => void;
  reject: (err: Error) => void;
  timer: number;
}

export class AgentWsClient {
  private creds: PairingCredentials;
  private cb: AgentWsCallbacks;
  private ws: WebSocket | null = null;
  private disposed = false;
  private reconnectAttempt = 0;
  private reconnectTimer: number | null = null;
  private heartbeatTimer: number | null = null;
  private reqCounter = 0;
  private pending = new Map<string, PendingReq>();

  private epoch = '';
  private lastSeq = 0;
  private seenSeqs = new Set<number>();

  constructor(creds: PairingCredentials, cb: AgentWsCallbacks) {
    this.creds = creds;
    this.cb = cb;
  }

  connect(): void {
    this.disposed = false;
    this.openSocket();
  }

  disconnect(): void {
    this.disposed = true;
    this.clearTimers();
    this.rejectAllPending('Disconnected');
    if (this.ws) {
      this.ws.onclose = null;
      this.ws.close(1000, 'client_disconnect');
      this.ws = null;
    }
  }

  private openSocket(): void {
    if (this.disposed) return;
    this.clearTimers();
    this.cb.onStateChange(this.reconnectAttempt > 0 ? 'reconnecting' : 'connecting');

    const url = toWebSocketUrl(this.creds.hostUrl, '/ws/agent');
    const ws = new WebSocket(url);
    this.ws = ws;

    ws.onopen = () => {
      if (this.disposed || this.ws !== ws) return;
      this.cb.onStateChange('authenticating');
      ws.send(
        JSON.stringify({
          type: 'auth',
          token: this.creds.token,
          epoch: this.epoch,
          lastSeq: this.lastSeq,
        })
      );
    };

    ws.onmessage = (msg) => {
      if (this.disposed || this.ws !== ws) return;
      this.handleMessage(String(msg.data));
    };

    ws.onerror = () => {
      // onclose will handle reconnect
    };

    ws.onclose = (ev) => {
      if (this.disposed || this.ws !== ws) return;
      this.clearTimers();
      this.rejectAllPending('Connection closed');
      if (ev.code === 4001 || ev.code === 4003) {
        this.cb.onStateChange('error', ev.reason || 'Authentication failed');
        return;
      }
      this.scheduleReconnect();
    };
  }

  private handleMessage(raw: string): void {
    let frame: Record<string, unknown>;
    try {
      frame = JSON.parse(raw) as Record<string, unknown>;
    } catch {
      return;
    }

    const type = String(frame.type ?? '');

    switch (type) {
      case 'auth_ok': {
        this.reconnectAttempt = 0;
        const protocolVersion = Number(frame.protocolVersion ?? 0);
        const epoch = String(frame.epoch ?? '');
        const latestSeq = Number(frame.latestSeq ?? 0);
        const role = (frame.role === 'full_control' ? 'full_control' : 'view_only') as Role;

        if (epoch && epoch !== this.epoch) {
          this.epoch = epoch;
          this.lastSeq = 0;
          this.seenSeqs.clear();
        }

        const mismatch = protocolVersion !== EXPECTED_PROTOCOL_VERSION;
        this.cb.onStateChange('connected');
        this.cb.onAuthOk({ protocolVersion, epoch, latestSeq, role }, mismatch);
        this.startHeartbeat();
        break;
      }

      case 'event': {
        const epoch = String(frame.epoch ?? this.epoch);
        const seq = Number(frame.seq ?? 0);
        const eventType = String(frame.eventType ?? frame.event ?? frame.name ?? '');
        const payload = (frame.payload as Record<string, unknown>) ?? {};

        if (epoch && epoch !== this.epoch) {
          this.epoch = epoch;
          this.lastSeq = 0;
          this.seenSeqs.clear();
        }

        // Dedup by seq
        if (seq > 0) {
          if (this.seenSeqs.has(seq) || seq <= this.lastSeq) {
            return;
          }
          this.seenSeqs.add(seq);
          if (this.seenSeqs.size > 2000) {
            const min = Math.min(...this.seenSeqs);
            this.seenSeqs.delete(min);
          }
          if (seq > this.lastSeq) {
            this.lastSeq = seq;
          }
        }

        this.cb.onEvent({ epoch, seq, eventType, payload });
        break;
      }

      case 'gap': {
        const expectedSeq = Number(frame.expectedSeq ?? 0);
        const latestSeq = Number(frame.latestSeq ?? 0);
        this.lastSeq = latestSeq;
        this.seenSeqs.clear();
        this.cb.onGap(expectedSeq, latestSeq);
        break;
      }

      case 'res': {
        const id = String(frame.id ?? '');
        const pending = this.pending.get(id);
        if (!pending) return;
        this.pending.delete(id);
        window.clearTimeout(pending.timer);
        if (frame.ok) {
          pending.resolve(frame.result);
        } else {
          const errObj = frame.error as { message?: unknown; code?: unknown } | string | undefined;
          const errMsg =
            typeof errObj === 'string'
              ? errObj
              : String(errObj?.message ?? errObj?.code ?? 'Request failed');
          pending.reject(new Error(errMsg));
        }
        break;
      }

      case 'ping': {
        this.sendRaw({ type: 'pong' });
        break;
      }

      case 'pong': {
        break;
      }

      case 'error': {
        const msg = String(frame.message ?? frame.error ?? 'Server error');
        this.cb.onStateChange('error', msg);
        break;
      }
    }
  }

  request<T = unknown>(
    method: string,
    params?: Record<string, unknown>,
    mutating = false
  ): Promise<T> {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) {
      return Promise.reject(new Error('Agent WebSocket is not connected'));
    }

    const id = `req_${++this.reqCounter}`;
    const frame: Record<string, unknown> = {
      type: 'req',
      id,
      method,
      params: params ?? {},
    };
    if (mutating) {
      frame.commandId = makeUuid();
    }

    return new Promise<T>((resolve, reject) => {
      const timer = window.setTimeout(() => {
        this.pending.delete(id);
        reject(new Error(`Request ${method} timed out`));
      }, 15000);

      this.pending.set(id, {
        resolve: resolve as (v: unknown) => void,
        reject,
        timer,
      });

      this.sendRaw(frame);
    });
  }

  private sendRaw(obj: Record<string, unknown>): void {
    if (this.ws && this.ws.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify(obj));
    }
  }

  async listSessions(): Promise<{ sessions: AgentSessionSummary[]; projects?: string[] }> {
    const res = await this.request<{ sessions?: AgentSessionSummary[]; projects?: string[] } | AgentSessionSummary[]>('list_sessions');
    if (Array.isArray(res)) return { sessions: res };
    return { sessions: res?.sessions ?? [], projects: res?.projects };
  }

  async listModels(params?: { sessionId?: string; agentId?: string }): Promise<{ models: ModelSummary[]; activeModel: string }> {
    const res = await this.request<{ models?: ModelSummary[]; activeModel?: string }>('list_models', params ?? {});
    return { models: res?.models ?? [], activeModel: res?.activeModel ?? '' };
  }

  async listAgents(): Promise<{ agents: AgentSummary[]; activeAgent: string }> {
    const res = await this.request<{ agents?: AgentSummary[]; activeAgent?: string }>('list_agents');
    return { agents: res?.agents ?? [], activeAgent: res?.activeAgent ?? '' };
  }

  async createSession(
    params: { title?: string; model?: string; projectName?: string; agentId?: string } = {}
  ): Promise<AgentSessionSummary> {
    const res = await this.request<{ session?: AgentSessionSummary }>('create_session', params, true);
    if (!res?.session) throw new Error('create_session returned no session');
    return res.session;
  }

  async deleteSession(sessionId: string): Promise<void> {
    await this.request('delete_session', { sessionId }, true);
  }

  async getSessionHistory(sessionId: string): Promise<Record<string, unknown>[]> {
    const res = await this.request<{ messages?: Record<string, unknown>[] }>('get_session_history', { sessionId });
    return res?.messages ?? [];
  }

  async setModel(sessionId: string, model: string): Promise<void> {
    await this.request('set_model', { sessionId, model }, true);
  }

  async setAgent(sessionId: string, agentId: string): Promise<void> {
    await this.request('set_agent', { sessionId, agentId }, true);
  }

  private startHeartbeat(): void {
    if (this.heartbeatTimer !== null) window.clearInterval(this.heartbeatTimer);
    this.heartbeatTimer = window.setInterval(() => {
      this.sendRaw({ type: 'ping' });
    }, 15000);
  }

  private scheduleReconnect(): void {
    if (this.disposed) return;
    const delay = Math.min(1000 * Math.pow(2, this.reconnectAttempt), 15000);
    this.reconnectAttempt += 1;
    this.cb.onStateChange('reconnecting', `Retrying in ${Math.round(delay / 1000)}s`);
    this.reconnectTimer = window.setTimeout(() => this.openSocket(), delay);
  }

  private clearTimers(): void {
    if (this.reconnectTimer !== null) {
      window.clearTimeout(this.reconnectTimer);
      this.reconnectTimer = null;
    }
    if (this.heartbeatTimer !== null) {
      window.clearInterval(this.heartbeatTimer);
      this.heartbeatTimer = null;
    }
  }

  private rejectAllPending(reason: string): void {
    for (const [, p] of this.pending) {
      window.clearTimeout(p.timer);
      p.reject(new Error(reason));
    }
    this.pending.clear();
  }
}

export interface TerminalWsCallbacks {
  onStateChange: (state: ConnectionState, detail?: string) => void;
  onSessions: (sessions: PtySessionInfo[]) => void;
  onOutput: (sessionId: string, data: string) => void;
  onClosed: (sessionId: string) => void;
}

export class TerminalWsClient {
  private creds: PairingCredentials;
  private cb: TerminalWsCallbacks;
  private ws: WebSocket | null = null;
  private disposed = false;
  private reconnectAttempt = 0;
  private reconnectTimer: number | null = null;
  private heartbeatTimer: number | null = null;
  private reqCounter = 0;
  private pending = new Map<string, PendingReq>();

  constructor(creds: PairingCredentials, cb: TerminalWsCallbacks) {
    this.creds = creds;
    this.cb = cb;
  }

  connect(): void {
    this.disposed = false;
    this.openSocket();
  }

  disconnect(): void {
    this.disposed = true;
    this.clearTimers();
    for (const [, p] of this.pending) {
      window.clearTimeout(p.timer);
      p.reject(new Error('Disconnected'));
    }
    this.pending.clear();
    if (this.ws) {
      this.ws.onclose = null;
      this.ws.close(1000, 'client_disconnect');
      this.ws = null;
    }
  }

  private openSocket(): void {
    if (this.disposed) return;
    this.clearTimers();
    this.cb.onStateChange(this.reconnectAttempt > 0 ? 'reconnecting' : 'connecting');

    const ws = new WebSocket(toWebSocketUrl(this.creds.hostUrl, '/ws/terminal'));
    this.ws = ws;

    ws.onopen = () => {
      if (this.disposed || this.ws !== ws) return;
      this.cb.onStateChange('authenticating');
      ws.send(JSON.stringify({ type: 'auth', token: this.creds.token }));
    };

    ws.onmessage = (msg) => {
      if (this.disposed || this.ws !== ws) return;
      this.handleMessage(String(msg.data));
    };

    ws.onclose = (ev) => {
      if (this.disposed || this.ws !== ws) return;
      this.clearTimers();
      if (ev.code === 4001 || ev.code === 4003) {
        this.cb.onStateChange('error', ev.reason || 'Authentication failed');
        return;
      }
      const delay = Math.min(1000 * Math.pow(2, this.reconnectAttempt), 15000);
      this.reconnectAttempt += 1;
      this.cb.onStateChange('reconnecting');
      this.reconnectTimer = window.setTimeout(() => this.openSocket(), delay);
    };
  }

  private handleMessage(raw: string): void {
    let frame: Record<string, unknown>;
    try {
      frame = JSON.parse(raw) as Record<string, unknown>;
    } catch {
      return;
    }

    const type = String(frame.type ?? '');
    switch (type) {
      case 'auth_ok': {
        this.reconnectAttempt = 0;
        this.cb.onStateChange('connected');
        this.heartbeatTimer = window.setInterval(() => this.sendRaw({ type: 'ping' }), 15000);
        void this.list();
        break;
      }
      case 'res': {
        const id = String(frame.id ?? '');
        const pending = this.pending.get(id);
        if (!pending) return;
        this.pending.delete(id);
        window.clearTimeout(pending.timer);
        if (frame.ok) {
          pending.resolve(frame.result);
        } else {
          pending.reject(new Error(String(frame.error ?? 'Terminal request failed')));
        }
        break;
      }
      case 'sessions': {
        const sessions = (frame.sessions as PtySessionInfo[]) ?? [];
        this.cb.onSessions(sessions);
        break;
      }
      case 'output':
      case 'data': {
        const sid = String(frame.sessionId ?? frame.id ?? '');
        const data = String(frame.data ?? '');
        if (sid && data) {
          this.cb.onOutput(sid, data);
        }
        break;
      }
      case 'closed': {
        const sid = String(frame.sessionId ?? frame.id ?? '');
        if (sid) this.cb.onClosed(sid);
        break;
      }
      case 'ping':
        this.sendRaw({ type: 'pong' });
        break;
    }
  }

  private sendReq<T = unknown>(method: string, params?: Record<string, unknown>): Promise<T> {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) {
      return Promise.reject(new Error('Terminal WebSocket not connected'));
    }
    const id = `term_${++this.reqCounter}`;
    return new Promise<T>((resolve, reject) => {
      const timer = window.setTimeout(() => {
        this.pending.delete(id);
        reject(new Error(`Terminal ${method} timed out`));
      }, 10000);
      this.pending.set(id, {
        resolve: resolve as (v: unknown) => void,
        reject,
        timer,
      });
      this.sendRaw({ type: 'req', id, method, params: params ?? {} });
    });
  }

  async list(): Promise<PtySessionInfo[]> {
    const res = await this.sendReq<PtySessionInfo[] | { sessions?: PtySessionInfo[] }>('list');
    const list = Array.isArray(res) ? res : res?.sessions ?? [];
    this.cb.onSessions(list);
    return list;
  }

  create(cols = 80, rows = 24): Promise<PtySessionInfo> {
    return this.sendReq<PtySessionInfo>('create', { cols, rows });
  }

  attach(sessionId: string): Promise<unknown> {
    return this.sendReq('attach', { sessionId });
  }

  write(sessionId: string, data: string): void {
    this.sendRaw({ type: 'req', id: `w_${++this.reqCounter}`, method: 'write', params: { sessionId, data } });
  }

  resize(sessionId: string, cols: number, rows: number): void {
    this.sendRaw({ type: 'req', id: `r_${++this.reqCounter}`, method: 'resize', params: { sessionId, cols, rows } });
  }

  close(sessionId: string): Promise<unknown> {
    return this.sendReq('close', { sessionId });
  }

  private sendRaw(obj: Record<string, unknown>): void {
    if (this.ws && this.ws.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify(obj));
    }
  }

  private clearTimers(): void {
    if (this.reconnectTimer !== null) {
      window.clearTimeout(this.reconnectTimer);
      this.reconnectTimer = null;
    }
    if (this.heartbeatTimer !== null) {
      window.clearInterval(this.heartbeatTimer);
      this.heartbeatTimer = null;
    }
  }
}
