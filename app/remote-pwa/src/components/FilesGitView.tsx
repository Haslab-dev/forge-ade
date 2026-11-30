import { useCallback, useEffect, useState } from 'preact/hooks';
import {
  fetchFileRead,
  fetchFileTree,
  fetchGitDiff,
  fetchGitStatus,
  gitCommit,
  gitStageFiles,
  gitUnstageFiles,
  writeFileContent,
} from '../lib/api';
import type { DiffHunk, FileInfo, GitFileStatus, GitStatusResult, PairingCredentials, Role } from '../lib/types';

interface FilesGitViewProps {
  creds: PairingCredentials;
  role?: Role;
}

export function FilesGitView({ creds, role = 'full_control' }: FilesGitViewProps) {
  const [subTab, setSubTab] = useState<'files' | 'git'>('files');
  const [currentPath, setCurrentPath] = useState('');
  const [entries, setEntries] = useState<FileInfo[]>([]);
  const [selectedFile, setSelectedFile] = useState<{
    path: string;
    content: string;
    savedContent: string;
    editing: boolean;
  } | null>(null);
  const [gitStatus, setGitStatus] = useState<GitStatusResult | null>(null);
  const [selectedDiff, setSelectedDiff] = useState<{ path: string; hunks: DiffHunk[]; raw?: string } | null>(null);
  const [commitMsg, setCommitMsg] = useState('');
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const canMutate = role === 'full_control';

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
      setSelectedFile({
        path: entry.path,
        content: res.content,
        savedContent: res.content,
        editing: false,
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to read file');
    } finally {
      setLoading(false);
    }
  };

  const handleSaveFile = async () => {
    if (!selectedFile || !canMutate || busy) return;
    setBusy(true);
    setError(null);
    try {
      await writeFileContent(creds, selectedFile.path, selectedFile.content);
      setSelectedFile({ ...selectedFile, savedContent: selectedFile.content, editing: false });
      setNotice('File saved');
      window.setTimeout(() => setNotice(null), 1800);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save file');
    } finally {
      setBusy(false);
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

  const handleStage = async (paths: string[]) => {
    if (!canMutate || busy) return;
    setBusy(true);
    try {
      await gitStageFiles(creds, paths);
      await loadGit();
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
      await loadGit();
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
      setSelectedDiff(null);
      setNotice('Committed');
      window.setTimeout(() => setNotice(null), 1800);
      await loadGit();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Commit failed');
    } finally {
      setBusy(false);
    }
  };

  const goUp = () => {
    if (!currentPath) return;
    const parts = currentPath.split('/').filter(Boolean);
    parts.pop();
    void loadTree(parts.join('/'));
  };

  const renderGitGroup = (title: string, files: GitFileStatus[], staged: boolean) => {
    if (!files || files.length === 0) return null;
    return (
      <div class="card">
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '6px' }}>
          <strong style={{ fontSize: '12.5px' }}>{title} ({files.length})</strong>
          {canMutate && (
            <button
              class="btn btn-sm"
              disabled={busy}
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
          <div key={`${title}-${f.path}`} class="git-row" style={{ gap: '8px' }}>
            <div style={{ flex: 1, minWidth: 0, cursor: 'pointer' }} onClick={() => void openDiff(f.path)}>
              <div style={{ fontFamily: 'var(--mono)', fontSize: '12px', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                <span style={{ color: 'var(--amber)', marginRight: '6px' }}>{f.status || 'M'}</span>
                {f.path}
              </div>
            </div>
            {canMutate && (
              <button
                class="btn btn-sm"
                disabled={busy}
                onClick={() => (staged ? void handleUnstage([f.path]) : void handleStage([f.path]))}
                title={staged ? 'Unstage' : 'Stage'}
              >
                {staged ? '−' : '+'}
              </button>
            )}
          </div>
        ))}
      </div>
    );
  };

  const dirtyCount =
    (gitStatus?.staged?.length ?? 0) +
    (gitStatus?.unstaged?.length ?? 0) +
    (gitStatus?.untracked?.length ?? 0);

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
          Git {gitStatus?.branch ? `(${gitStatus.branch})` : ''}{dirtyCount > 0 ? ` · ${dirtyCount}` : ''}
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
      {notice && <div class="banner" style={{ background: 'var(--green-bg)', color: 'var(--green)' }}>{notice}</div>}

      <div class="scroll-pane">
        {loading && <div class="muted-center">Loading…</div>}

        {subTab === 'files' && selectedFile && (
          <div>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '8px', gap: '8px' }}>
              <button class="btn btn-sm" onClick={() => setSelectedFile(null)}>
                ← Back
              </button>
              <span style={{ fontFamily: 'var(--mono)', fontSize: '12px', color: 'var(--text-muted)', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', flex: 1 }}>
                {selectedFile.path}
              </span>
              {canMutate && (
                selectedFile.editing ? (
                  <button
                    class="btn btn-primary btn-sm"
                    disabled={busy || selectedFile.content === selectedFile.savedContent}
                    onClick={() => void handleSaveFile()}
                  >
                    {busy ? 'Saving…' : 'Save'}
                  </button>
                ) : (
                  <button
                    class="btn btn-sm"
                    onClick={() => setSelectedFile({ ...selectedFile, editing: true })}
                  >
                    Edit
                  </button>
                )
              )}
            </div>
            {selectedFile.editing ? (
              <textarea
                class="dt-git-commit-input"
                style={{ minHeight: '60vh', fontFamily: 'var(--mono)', fontSize: '12px', lineHeight: 1.5 }}
                value={selectedFile.content}
                onInput={(e) =>
                  setSelectedFile({
                    ...selectedFile,
                    content: (e.target as HTMLTextAreaElement).value,
                  })
                }
              />
            ) : (
              <pre class="code-viewer">{selectedFile.content}</pre>
            )}
          </div>
        )}

        {subTab === 'files' && !selectedFile && !loading && (
          <div>
            {currentPath && (
              <div style={{ display: 'flex', alignItems: 'center', gap: '8px', marginBottom: '8px' }}>
                <button class="btn btn-sm" onClick={goUp}>
                  ↑ Up
                </button>
                <span style={{ fontFamily: 'var(--mono)', fontSize: '12px', color: 'var(--text-muted)' }}>
                  /{currentPath}
                </span>
              </div>
            )}
            {entries.length === 0 ? (
              <div class="muted-center">Empty directory</div>
            ) : (
              <div class="card" style={{ padding: '4px 10px' }}>
                {entries.map((entry) => (
                  <div key={entry.path} class="tree-row" onClick={() => void openFile(entry)}>
                    <span>{entry.isDir ? '▸' : '·'}</span>
                    <span style={{ flex: 1, fontWeight: entry.isDir ? 600 : 400 }}>{entry.name}</span>
                    {entry.gitStatus && <span class="badge badge-amber">{entry.gitStatus}</span>}
                  </div>
                ))}
              </div>
            )}
          </div>
        )}

        {subTab === 'git' && selectedDiff && (
          <div>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '8px' }}>
              <button class="btn btn-sm" onClick={() => setSelectedDiff(null)}>
                ← Back
              </button>
              <span style={{ fontFamily: 'var(--mono)', fontSize: '12px', color: 'var(--text-muted)' }}>
                {selectedDiff.path}
              </span>
            </div>
            {selectedDiff.raw ? (
              <pre class="code-viewer">
                {selectedDiff.raw.split('\n').map((line, i) => {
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
            ) : selectedDiff.hunks.length > 0 ? (
              selectedDiff.hunks.map((h, i) => (
                <div key={i} class="card">
                  <div style={{ fontFamily: 'var(--mono)', fontSize: '12px', color: 'var(--accent)', marginBottom: '6px' }}>
                    {h.header}
                  </div>
                  <pre class="code-viewer" style={{ padding: '8px' }}>
                    {h.body.join('\n')}
                  </pre>
                </div>
              ))
            ) : (
              <div class="muted-center">No diff hunks</div>
            )}
          </div>
        )}

        {subTab === 'git' && !selectedDiff && !loading && (
          <div>
            {canMutate && (
              <div class="card" style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
                <textarea
                  class="dt-git-commit-input"
                  placeholder="Commit message…"
                  value={commitMsg}
                  onInput={(e) => setCommitMsg((e.target as HTMLTextAreaElement).value)}
                />
                <button
                  class="btn btn-primary btn-sm"
                  disabled={!commitMsg.trim() || !gitStatus?.staged?.length || busy}
                  onClick={() => void handleCommit()}
                >
                  {busy ? 'Committing…' : `Commit (${gitStatus?.staged?.length ?? 0} staged)`}
                </button>
              </div>
            )}

            {renderGitGroup('Staged', gitStatus?.staged ?? [], true)}
            {renderGitGroup('Unstaged', gitStatus?.unstaged ?? [], false)}
            {renderGitGroup('Untracked', gitStatus?.untracked ?? [], false)}

            {gitStatus && dirtyCount === 0 && (
              <div class="muted-center">Working tree clean on {gitStatus.branch}</div>
            )}
          </div>
        )}
      </div>
    </div>
  );
}
