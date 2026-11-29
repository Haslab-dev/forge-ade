import { useCallback, useEffect, useState } from 'preact/hooks';
import { fetchFileRead, fetchFileTree, fetchGitDiff, fetchGitStatus } from '../lib/api';
import type { DiffHunk, FileInfo, GitStatusResult, PairingCredentials } from '../lib/types';

interface FilesGitViewProps {
  creds: PairingCredentials;
}

export function FilesGitView({ creds }: FilesGitViewProps) {
  const [subTab, setSubTab] = useState<'files' | 'git'>('files');
  const [currentPath, setCurrentPath] = useState('');
  const [entries, setEntries] = useState<FileInfo[]>([]);
  const [selectedFile, setSelectedFile] = useState<{ path: string; content: string } | null>(null);
  const [gitStatus, setGitStatus] = useState<GitStatusResult | null>(null);
  const [selectedDiff, setSelectedDiff] = useState<{ path: string; hunks: DiffHunk[]; raw?: string } | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const loadTree = useCallback(
    async (dirPath: string) => {
      setLoading(true);
      setError(null);
      try {
        const list = await fetchFileTree(creds, dirPath);
        setEntries(list);
        setCurrentPath(dirPath);
      } catch (err) {
        setError(err instanceof Error ? err.message : 'Failed to load files');
      } finally {
        setLoading(false);
      }
    },
    [creds]
  );

  const loadGit = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const status = await fetchGitStatus(creds);
      setGitStatus(status);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load git status');
    } finally {
      setLoading(false);
    }
  }, [creds]);

  useEffect(() => {
    if (subTab === 'files') {
      void loadTree(currentPath);
    } else {
      void loadGit();
    }
  }, [subTab, loadTree, loadGit, currentPath]);

  const openFile = async (entry: FileInfo) => {
    if (entry.isDir) {
      await loadTree(entry.path);
      return;
    }
    setLoading(true);
    setError(null);
    try {
      const res = await fetchFileRead(creds, entry.path);
      setSelectedFile({ path: entry.path, content: res.content });
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to read file');
    } finally {
      setLoading(false);
    }
  };

  const openDiff = async (filePath: string) => {
    setLoading(true);
    setError(null);
    try {
      const diff = await fetchGitDiff(creds, filePath);
      setSelectedDiff({ path: filePath, ...diff });
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load diff');
    } finally {
      setLoading(false);
    }
  };

  const goUp = () => {
    if (!currentPath) return;
    const parts = currentPath.split('/').filter(Boolean);
    parts.pop();
    void loadTree(parts.join('/'));
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', flex: 1, minHeight: 0 }}>
      <div class="subtabs">
        <button
          class={`btn btn-sm ${subTab === 'files' ? 'btn-primary' : ''}`}
          onClick={() => {
            setSubTab('files');
            setSelectedDiff(null);
          }}
        >
          Files
        </button>
        <button
          class={`btn btn-sm ${subTab === 'git' ? 'btn-primary' : ''}`}
          onClick={() => {
            setSubTab('git');
            setSelectedFile(null);
          }}
        >
          Git {gitStatus?.branch ? `(${gitStatus.branch})` : ''}
        </button>
        <button
          class="btn btn-sm"
          style={{ marginLeft: 'auto' }}
          onClick={() => (subTab === 'files' ? void loadTree(currentPath) : void loadGit())}
        >
          Refresh
        </button>
      </div>

      {error && <div class="banner banner-error">{error}</div>}

      <div class="scroll-pane">
        {loading && <div style={{ color: 'var(--text-muted)', padding: '8px 0' }}>Loading…</div>}

        {subTab === 'files' && selectedFile && (
          <div>
            <div style={{ display: 'flex', alignItems: 'center', gap: '8px', marginBottom: '10px' }}>
              <button class="btn btn-sm" onClick={() => setSelectedFile(null)}>
                ← Back
              </button>
              <span style={{ fontFamily: 'var(--mono)', fontSize: '12px', overflow: 'hidden', textOverflow: 'ellipsis' }}>
                {selectedFile.path}
              </span>
            </div>
            <pre class="code-block">{selectedFile.content}</pre>
          </div>
        )}

        {subTab === 'files' && !selectedFile && (
          <div>
            {currentPath && (
              <div class="file-row" onClick={goUp}>
                <span>.. (up)</span>
                <span style={{ color: 'var(--text-muted)', fontSize: '12px' }}>/{currentPath}</span>
              </div>
            )}
            {entries.map((entry) => (
              <div key={entry.path} class="file-row" onClick={() => void openFile(entry)}>
                <span style={{ fontFamily: 'var(--mono)', fontSize: '13px' }}>
                  {entry.isDir ? '📁 ' : '📄 '}
                  {entry.name}
                </span>
                <span style={{ color: 'var(--text-muted)', fontSize: '12px' }}>
                  {entry.gitStatus && <span class="badge badge-amber">{entry.gitStatus}</span>}
                </span>
              </div>
            ))}
            {!loading && entries.length === 0 && (
              <div style={{ color: 'var(--text-muted)' }}>Directory is empty.</div>
            )}
          </div>
        )}

        {subTab === 'git' && selectedDiff && (
          <div>
            <div style={{ display: 'flex', alignItems: 'center', gap: '8px', marginBottom: '10px' }}>
              <button class="btn btn-sm" onClick={() => setSelectedDiff(null)}>
                ← Back
              </button>
              <span style={{ fontFamily: 'var(--mono)', fontSize: '12px' }}>{selectedDiff.path}</span>
            </div>

            {selectedDiff.hunks.length > 0 ? (
              <div class="card" style={{ padding: '6px 0', overflowX: 'auto' }}>
                {selectedDiff.hunks.map((hunk, i) => (
                  <div key={i}>
                    <div class="diff-line diff-hunk">{hunk.header}</div>
                    {hunk.body.map((line, j) => {
                      const cls = line.startsWith('+')
                        ? 'diff-add'
                        : line.startsWith('-')
                          ? 'diff-del'
                          : '';
                      return (
                        <div key={j} class={`diff-line ${cls}`}>
                          {line}
                        </div>
                      );
                    })}
                  </div>
                ))}
              </div>
            ) : selectedDiff.raw ? (
              <div class="card" style={{ padding: '6px 0', overflowX: 'auto' }}>
                {selectedDiff.raw.split('\n').map((line, idx) => {
                  const cls = line.startsWith('+')
                    ? 'diff-add'
                    : line.startsWith('-')
                      ? 'diff-del'
                      : line.startsWith('@@')
                        ? 'diff-hunk'
                        : '';
                  return (
                    <div key={idx} class={`diff-line ${cls}`}>
                      {line}
                    </div>
                  );
                })}
              </div>
            ) : (
              <div style={{ color: 'var(--text-muted)' }}>No diff hunks available.</div>
            )}
          </div>
        )}

        {subTab === 'git' && !selectedDiff && gitStatus && (
          <div>
            {[
              { label: 'Staged', items: gitStatus.staged ?? [] },
              { label: 'Unstaged', items: gitStatus.unstaged ?? [] },
              { label: 'Untracked', items: gitStatus.untracked ?? [] },
              { label: 'Conflicts', items: gitStatus.conflicts ?? [] },
            ].map((group) =>
              group.items.length > 0 ? (
                <div key={group.label} style={{ marginBottom: '14px' }}>
                  <div class="board-col-title">{group.label}</div>
                  {group.items.map((item) => (
                    <div
                      key={`${group.label}-${item.path}`}
                      class="file-row"
                      onClick={() => void openDiff(item.path)}
                    >
                      <span style={{ fontFamily: 'var(--mono)', fontSize: '12px', overflow: 'hidden', textOverflow: 'ellipsis' }}>
                        {item.path}
                      </span>
                      <span style={{ display: 'flex', gap: '6px', flexShrink: 0, fontSize: '12px' }}>
                        {item.additions > 0 && <span style={{ color: 'var(--green)' }}>+{item.additions}</span>}
                        {item.deletions > 0 && <span style={{ color: 'var(--red)' }}>-{item.deletions}</span>}
                        <span class="badge">{item.status}</span>
                      </span>
                    </div>
                  ))}
                </div>
              ) : null
            )}
            {!(
              gitStatus.staged?.length ||
              gitStatus.unstaged?.length ||
              gitStatus.untracked?.length ||
              gitStatus.conflicts?.length
            ) && <div style={{ color: 'var(--text-muted)' }}>Working tree clean.</div>}
          </div>
        )}
      </div>
    </div>
  );
}
