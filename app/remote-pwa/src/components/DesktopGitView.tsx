import { useCallback, useEffect, useState } from 'preact/hooks';
import {
  fetchGitDiff,
  fetchGitStatus,
  gitCommit,
  gitStageFiles,
  gitUnstageFiles,
} from '../lib/api';
import type { DiffHunk, GitFileStatus, GitStatusResult, PairingCredentials, Role } from '../lib/types';

interface DesktopGitViewProps {
  creds: PairingCredentials;
  role: Role;
  onOpenFile: (path: string) => void;
}

export function DesktopGitView({ creds, role, onOpenFile }: DesktopGitViewProps) {
  const [status, setStatus] = useState<GitStatusResult | null>(null);
  const [selectedPath, setSelectedPath] = useState<string>('');
  const [diffRaw, setDiffRaw] = useState<string>('');
  const [diffHunks, setDiffHunks] = useState<DiffHunk[]>([]);
  const [commitMsg, setCommitMsg] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const canMutate = role === 'full_control';

  const refresh = useCallback(async () => {
    try {
      const res = await fetchGitStatus(creds);
      setStatus(res);
      setError(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load git status');
    }
  }, [creds]);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  useEffect(() => {
    if (!selectedPath) {
      setDiffRaw('');
      setDiffHunks([]);
      return;
    }
    let cancelled = false;
    fetchGitDiff(creds, selectedPath)
      .then((res) => {
        if (cancelled) return;
        setDiffHunks(res.hunks ?? []);
        setDiffRaw(res.raw ?? '');
      })
      .catch(() => {
        if (!cancelled) {
          setDiffHunks([]);
          setDiffRaw('');
        }
      });
    return () => {
      cancelled = true;
    };
  }, [creds, selectedPath]);

  const handleStage = async (paths: string[]) => {
    if (!canMutate || busy) return;
    setBusy(true);
    try {
      await gitStageFiles(creds, paths);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Stage failed');
    } finally {
      setBusy(false);
    }
  };

  const handleUnstage = async (paths: string[]) => {
    if (!canMutate || busy) return;
    setBusy(true);
    try {
      await gitUnstageFiles(creds, paths);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unstage failed');
    } finally {
      setBusy(false);
    }
  };

  const handleCommit = async () => {
    const msg = commitMsg.trim();
    if (!canMutate || !msg || busy) return;
    setBusy(true);
    try {
      await gitCommit(creds, msg);
      setCommitMsg('');
      setSelectedPath('');
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Commit failed');
    } finally {
      setBusy(false);
    }
  };

  const renderFileGroup = (title: string, files: GitFileStatus[], staged: boolean) => {
    if (!files || files.length === 0) return null;
    return (
      <div style={{ marginBottom: '12px' }}>
        <div
          style={{
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            padding: '4px 10px',
            fontSize: '11px',
            fontWeight: 600,
            color: 'var(--text-muted)',
            textTransform: 'uppercase',
          }}
        >
          <span>
            {title} ({files.length})
          </span>
          {canMutate && (
            <button
              class="btn btn-sm"
              style={{ height: '20px', padding: '0 6px', fontSize: '10.5px' }}
              onClick={() =>
                staged
                  ? void handleUnstage(files.map((f) => f.path))
                  : void handleStage(files.map((f) => f.path))
              }
            >
              {staged ? 'Unstage all' : 'Stage all'}
            </button>
          )}
        </div>
        {files.map((f) => (
          <div
            key={`${title}-${f.path}`}
            class={`dt-tree-row ${selectedPath === f.path ? 'active' : ''}`}
            style={{ justifyContent: 'space-between', paddingRight: '6px' }}
            onClick={() => setSelectedPath(f.path)}
          >
            <span style={{ overflow: 'hidden', textOverflow: 'ellipsis' }} title={f.path}>
              <span style={{ color: 'var(--amber)', marginRight: '6px', fontFamily: 'var(--mono)' }}>
                {f.status || 'M'}
              </span>
              {f.path}
            </span>
            <span style={{ display: 'flex', gap: '4px', flexShrink: 0 }}>
              <button
                class="dt-icon-btn"
                style={{ width: '20px', height: '20px', fontSize: '11px' }}
                title="Open in Editor"
                onClick={(e) => {
                  e.stopPropagation();
                  onOpenFile(f.path);
                }}
              >
                ↗
              </button>
              {canMutate && (
                <button
                  class="dt-icon-btn"
                  style={{ width: '20px', height: '20px', fontSize: '13px' }}
                  title={staged ? 'Unstage' : 'Stage'}
                  onClick={(e) => {
                    e.stopPropagation();
                    staged ? void handleUnstage([f.path]) : void handleStage([f.path]);
                  }}
                >
                  {staged ? '−' : '+'}
                </button>
              )}
            </span>
          </div>
        ))}
      </div>
    );
  };

  return (
    <div class="dt-git-view">
      <div class="dt-git-sidebar">
        <div
          style={{
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            padding: '8px 10px',
            borderBottom: '1px solid var(--border)',
          }}
        >
          <span style={{ fontWeight: 600, fontSize: '12.5px' }}>
            Git · {status?.branch || 'HEAD'}
          </span>
          <button class="btn btn-sm" onClick={() => void refresh()}>
            Refresh
          </button>
        </div>

        {canMutate && (
          <div class="dt-git-commit-box">
            <textarea
              class="dt-git-commit-input"
              placeholder="Commit message…"
              value={commitMsg}
              onInput={(e) => setCommitMsg((e.target as HTMLTextAreaElement).value)}
            />
            <button
              class="btn btn-primary btn-sm"
              disabled={!commitMsg.trim() || !status?.staged?.length || busy}
              onClick={() => void handleCommit()}
            >
              {busy ? 'Working…' : `Commit (${status?.staged?.length ?? 0} staged)`}
            </button>
          </div>
        )}

        {error && (
          <div style={{ padding: '8px 10px', color: 'var(--red)', fontSize: '12px' }}>{error}</div>
        )}

        <div style={{ flex: 1, overflowY: 'auto', padding: '6px 0' }}>
          {renderFileGroup('Staged', status?.staged ?? [], true)}
          {renderFileGroup('Changes', status?.unstaged ?? [], false)}
          {renderFileGroup('Untracked', status?.untracked ?? [], false)}
          {status &&
            status.staged.length === 0 &&
            status.unstaged.length === 0 &&
            status.untracked.length === 0 && (
              <div style={{ padding: '16px', color: 'var(--text-muted)', fontSize: '12px' }}>
                Working tree clean.
              </div>
            )}
        </div>
      </div>

      <div class="dt-git-diff-pane">
        {!selectedPath ? (
          <div style={{ color: 'var(--text-muted)', padding: '24px' }}>
            Select a changed file to inspect its diff.
          </div>
        ) : diffRaw ? (
          <pre
            style={{
              margin: 0,
              fontFamily: 'var(--mono)',
              fontSize: '12px',
              lineHeight: 1.5,
              whiteSpace: 'pre-wrap',
            }}
          >
            {diffRaw.split('\n').map((line, i) => {
              const color = line.startsWith('+')
                ? 'var(--green)'
                : line.startsWith('-')
                ? 'var(--red)'
                : line.startsWith('@@')
                ? 'var(--accent)'
                : 'var(--text)';
              return (
                <div key={i} style={{ color }}>
                  {line}
                </div>
              );
            })}
          </pre>
        ) : diffHunks.length > 0 ? (
          diffHunks.map((h, i) => (
            <div key={i} style={{ marginBottom: '12px' }}>
              <div style={{ color: 'var(--accent)', fontFamily: 'var(--mono)', fontSize: '12px' }}>
                {h.header}
              </div>
              <pre style={{ margin: '4px 0 0', fontFamily: 'var(--mono)', fontSize: '12px' }}>
                {h.body.join('\n')}
              </pre>
            </div>
          ))
        ) : (
          <div style={{ color: 'var(--text-muted)' }}>No diff available for {selectedPath}.</div>
        )}
      </div>
    </div>
  );
}
