import { useEffect, useRef, useState } from 'preact/hooks';
import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import '@xterm/xterm/css/xterm.css';
import type { ConnectionState, PtySessionInfo, Role } from '../lib/types';
import type { TerminalWsClient } from '../lib/ws-client';

interface TerminalViewProps {
  client: TerminalWsClient | null;
  state: ConnectionState;
  sessions: PtySessionInfo[];
  role: Role;
  onRegisterOutput: (cb: (sessionId: string, data: string) => void) => void;
}

export function TerminalView({
  client,
  state,
  sessions,
  role,
  onRegisterOutput,
}: TerminalViewProps) {
  const containerRef = useRef<HTMLDivElement>(null);
  const termRef = useRef<Terminal | null>(null);
  const fitRef = useRef<FitAddon | null>(null);
  const [activeId, setActiveId] = useState<string>('');
  const [ctrlMod, setCtrlMod] = useState(false);
  const activeIdRef = useRef('');
  const ctrlModRef = useRef(false);

  activeIdRef.current = activeId;
  ctrlModRef.current = ctrlMod;

  const isReadOnly = role === 'view_only';

  // Auto-select first session when sessions arrive
  useEffect(() => {
    if (!activeId && sessions.length > 0) {
      const first = sessions[0].id;
      setActiveId(first);
      if (client && state === 'connected') {
        void client.attach(first);
      }
    }
  }, [sessions, activeId, client, state]);

  // Initialize xterm.js once
  useEffect(() => {
    if (!containerRef.current) return;

    const term = new Terminal({
      cursorBlink: true,
      fontSize: 13,
      fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace',
      theme: {
        background: '#0d1117',
        foreground: '#e6edf3',
        cursor: '#58a6ff',
        selectionBackground: 'rgba(88, 166, 255, 0.3)',
      },
      scrollback: 2500,
    });
    const fitAddon = new FitAddon();
    term.loadAddon(fitAddon);
    term.open(containerRef.current);
    fitAddon.fit();

    termRef.current = term;
    fitRef.current = fitAddon;

    const disposable = term.onData((data) => {
      if (isReadOnly || !client || !activeIdRef.current) return;
      let out = data;
      if (ctrlModRef.current && data.length === 1) {
        const code = data.toUpperCase().charCodeAt(0);
        if (code >= 64 && code <= 95) {
          out = String.fromCharCode(code - 64);
        }
        setCtrlMod(false);
      }
      client.write(activeIdRef.current, out);
    });

    const handleResize = () => {
      fitAddon.fit();
      if (client && activeIdRef.current && term.cols && term.rows) {
        client.resize(activeIdRef.current, term.cols, term.rows);
      }
    };

    window.addEventListener('resize', handleResize);
    return () => {
      window.removeEventListener('resize', handleResize);
      disposable.dispose();
      term.dispose();
      termRef.current = null;
      fitRef.current = null;
    };
  }, [client, isReadOnly]);

  // Subscribe to PTY output
  useEffect(() => {
    onRegisterOutput((sid, data) => {
      if (sid === activeIdRef.current) {
        termRef.current?.write(data);
      }
    });
  }, [onRegisterOutput]);

  const sendSequence = (seq: string) => {
    if (isReadOnly || !client || !activeId) return;
    client.write(activeId, seq);
    termRef.current?.focus();
  };

  const handleCreate = async () => {
    if (isReadOnly || !client) return;
    const cols = termRef.current?.cols ?? 80;
    const rows = termRef.current?.rows ?? 24;
    const created = await client.create(cols, rows);
    if (created?.id) {
      setActiveId(created.id);
      termRef.current?.clear();
      await client.attach(created.id);
      await client.list();
    }
  };

  const handleSelect = async (sid: string) => {
    setActiveId(sid);
    termRef.current?.clear();
    if (client) {
      await client.attach(sid);
    }
    fitRef.current?.fit();
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0 }}>
      <div
        style={{
          display: 'flex',
          alignItems: 'center',
          gap: '6px',
          padding: '6px 10px',
          background: 'var(--surface)',
          borderBottom: '1px solid var(--border)',
          overflowX: 'auto',
          flexShrink: 0,
        }}
      >
        <span class={`badge ${state === 'connected' ? 'badge-green' : 'badge-amber'}`}>
          PTY: {state}
        </span>
        {sessions.map((s) => (
          <button
            key={s.id}
            class={`btn btn-sm ${s.id === activeId ? 'btn-primary' : ''}`}
            onClick={() => void handleSelect(s.id)}
          >
            {s.title || s.id.slice(0, 8)}
          </button>
        ))}
        {!isReadOnly && (
          <button class="btn btn-sm" onClick={() => void handleCreate()} disabled={state !== 'connected'}>
            + Shell
          </button>
        )}
      </div>

      <div class="term-wrap" ref={containerRef} />

      <div class="extra-keys">
        <button class="key-btn" disabled={isReadOnly} onClick={() => sendSequence('\x1b')}>
          Esc
        </button>
        <button class="key-btn" disabled={isReadOnly} onClick={() => sendSequence('\t')}>
          Tab
        </button>
        <button
          class={`key-btn ${ctrlMod ? 'active' : ''}`}
          disabled={isReadOnly}
          onClick={() => setCtrlMod((v) => !v)}
        >
          Ctrl
        </button>
        <button class="key-btn" disabled={isReadOnly} onClick={() => sendSequence('\x1b[A')}>
          ↑
        </button>
        <button class="key-btn" disabled={isReadOnly} onClick={() => sendSequence('\x1b[B')}>
          ↓
        </button>
        <button class="key-btn" disabled={isReadOnly} onClick={() => sendSequence('\x1b[D')}>
          ←
        </button>
        <button class="key-btn" disabled={isReadOnly} onClick={() => sendSequence('\x1b[C')}>
          →
        </button>
        <button class="key-btn" disabled={isReadOnly} onClick={() => sendSequence('\x03')}>
          Ctrl+C
        </button>
      </div>
    </div>
  );
}
