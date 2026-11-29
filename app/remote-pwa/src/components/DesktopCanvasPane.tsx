import { useCallback, useEffect, useMemo, useState } from 'preact/hooks';
import { fetchFileRead, fetchFileTree } from '../lib/api';
import type { FileInfo, PairingCredentials } from '../lib/types';

interface DesktopCanvasPaneProps {
  creds: PairingCredentials;
  activeEditorPath?: string;
  onOpenInEditor: (path: string) => void;
  onAskAgent?: (prompt: string) => void;
}

type StagePreset = 'fill' | '16:9' | 'mobile';

function collectCanvasFiles(nodes: FileInfo[], acc: string[] = []): string[] {
  for (const n of nodes) {
    if (n.isDir && n.children) {
      collectCanvasFiles(n.children, acc);
    } else if (!n.isDir) {
      const lower = n.path.toLowerCase();
      if (lower.endsWith('.html') || lower.endsWith('.htm') || lower.endsWith('.svg')) {
        acc.push(n.path);
      }
    }
  }
  return acc;
}

export function DesktopCanvasPane({
  creds,
  activeEditorPath,
  onOpenInEditor,
  onAskAgent,
}: DesktopCanvasPaneProps) {
  const [files, setFiles] = useState<string[]>([]);
  const [selectedPath, setSelectedPath] = useState<string>('');
  const [content, setContent] = useState<string>('');
  const [loadingList, setLoadingList] = useState(false);
  const [loadingFile, setLoadingFile] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [preset, setPreset] = useState<StagePreset>('fill');
  const [reloadNonce, setReloadNonce] = useState(0);

  const loadFiles = useCallback(async () => {
    setLoadingList(true);
    setError(null);
    try {
      const [rootTree, studioTree] = await Promise.all([
        fetchFileTree(creds, '').catch(() => [] as FileInfo[]),
        fetchFileTree(creds, '.forge/studio').catch(() => [] as FileInfo[]),
      ]);
      const merged = Array.from(
        new Set([...collectCanvasFiles(studioTree), ...collectCanvasFiles(rootTree)])
      );
      setFiles(merged);
      setSelectedPath((prev) => {
        if (prev && merged.includes(prev)) return prev;
        if (activeEditorPath && merged.includes(activeEditorPath)) return activeEditorPath;
        return merged[0] ?? '';
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to list canvas files');
    } finally {
      setLoadingList(false);
    }
  }, [creds, activeEditorPath]);

  useEffect(() => {
    void loadFiles();
  }, [loadFiles]);

  useEffect(() => {
    if (activeEditorPath) {
      const lower = activeEditorPath.toLowerCase();
      if (lower.endsWith('.html') || lower.endsWith('.htm') || lower.endsWith('.svg')) {
        setSelectedPath(activeEditorPath);
      }
    }
  }, [activeEditorPath]);

  useEffect(() => {
    if (!selectedPath) {
      setContent('');
      return;
    }
    let cancelled = false;
    setLoadingFile(true);
    setError(null);
    fetchFileRead(creds, selectedPath)
      .then((res) => {
        if (!cancelled) setContent(res.content);
      })
      .catch((err: Error) => {
        if (!cancelled) setError(err.message);
      })
      .finally(() => {
        if (!cancelled) setLoadingFile(false);
      });
    return () => {
      cancelled = true;
    };
  }, [creds, selectedPath, reloadNonce]);

  const isSvg = selectedPath.toLowerCase().endsWith('.svg');

  const stageStyle = useMemo(() => {
    if (preset === '16:9') {
      return {
        width: 'min(100%, calc((100vh - 180px) * 16 / 9))',
        aspectRatio: '16 / 9',
        maxHeight: '100%',
        borderRadius: '10px',
        border: '1px solid var(--border)',
        boxShadow: '0 16px 40px rgba(0, 0, 0, 0.35)',
        overflow: 'hidden',
        background: '#0b0e14',
      };
    }
    if (preset === 'mobile') {
      return {
        width: '390px',
        height: 'min(760px, 100%)',
        borderRadius: '18px',
        border: '1px solid var(--border)',
        boxShadow: '0 16px 40px rgba(0, 0, 0, 0.35)',
        overflow: 'hidden',
        background: '#0b0e14',
      };
    }
    return {
      width: '100%',
      height: '100%',
      border: 'none',
      background: '#0b0e14',
    };
  }, [preset]);

  return (
    <div class="dt-canvas">
      <div class="dt-editor-tabs">
        <div style={{ display: 'flex', alignItems: 'center', gap: '8px', minWidth: 0, flex: 1 }}>
          <span
            style={{
              fontSize: '11px',
              fontWeight: 700,
              letterSpacing: '0.08em',
              textTransform: 'uppercase',
              color: 'var(--accent)',
              flexShrink: 0,
            }}
          >
            Canvas
          </span>
          <select
            class="dt-canvas-select"
            value={selectedPath}
            onChange={(e) => setSelectedPath((e.target as HTMLSelectElement).value)}
            disabled={loadingList || files.length === 0}
          >
            {files.length === 0 ? (
              <option value="">No HTML / SVG canvas artifacts found</option>
            ) : (
              files.map((f) => (
                <option key={f} value={f}>
                  {f}
                </option>
              ))
            )}
          </select>
        </div>

        <div style={{ display: 'flex', alignItems: 'center', gap: '6px', flexShrink: 0 }}>
          {(['fill', '16:9', 'mobile'] as StagePreset[]).map((p) => (
            <button
              key={p}
              class={`btn btn-sm ${preset === p ? 'btn-primary' : ''}`}
              style={{ height: '24px', padding: '0 8px', fontSize: '11px' }}
              onClick={() => setPreset(p)}
            >
              {p === 'fill' ? 'Fill' : p === '16:9' ? '16:9' : 'Mobile'}
            </button>
          ))}
          <button
            class="btn btn-sm"
            style={{ height: '24px', padding: '0 8px', fontSize: '11px' }}
            onClick={() => {
              void loadFiles();
              setReloadNonce((n) => n + 1);
            }}
            title="Reload Canvas"
          >
            ↻ Reload
          </button>
          {selectedPath && (
            <button
              class="btn btn-sm"
              style={{ height: '24px', padding: '0 8px', fontSize: '11px' }}
              onClick={() => onOpenInEditor(selectedPath)}
              title="Edit source in Editor Mode"
            >
              Edit Source
            </button>
          )}
        </div>
      </div>

      <div class="dt-canvas-stage-wrap">
        {loadingFile ? (
          <div style={{ color: 'var(--text-muted)', fontSize: '13px' }}>Loading {selectedPath}…</div>
        ) : error ? (
          <div style={{ color: 'var(--red)', fontSize: '13px', padding: '16px' }}>{error}</div>
        ) : !selectedPath ? (
          <div style={{ textAlign: 'center', maxWidth: '380px', padding: '24px' }}>
            <div style={{ fontSize: '16px', fontWeight: 600, color: 'var(--text)', marginBottom: '8px' }}>
              Interactive Canvas Mode
            </div>
            <div style={{ fontSize: '12.5px', color: 'var(--text-muted)', lineHeight: 1.5, marginBottom: '16px' }}>
              Preview 3D Three.js scenes, 16:9 presentation slides, HTML5 motion compositions, and SVGs directly in your workspace.
            </div>
            {onAskAgent && (
              <div style={{ display: 'flex', gap: '8px', justifyContent: 'center', flexWrap: 'wrap' }}>
                <button
                  class="btn btn-primary btn-sm"
                  onClick={() => onAskAgent('Create an interactive 3D Three.js scene in .forge/studio/3d/')}
                >
                  + Generate 3D Canvas
                </button>
                <button
                  class="btn btn-sm"
                  onClick={() => onAskAgent('Create a 16:9 presentation slide deck in .forge/studio/slides/')}
                >
                  + Generate Slides
                </button>
              </div>
            )}
          </div>
        ) : isSvg ? (
          <div style={{ ...stageStyle, display: 'flex', alignItems: 'center', justifyContent: 'center', padding: '24px', background: '#141922' }}>
            <div
              style={{ maxWidth: '100%', maxHeight: '100%' }}
              dangerouslySetInnerHTML={{ __html: content }}
            />
          </div>
        ) : (
          <div style={stageStyle}>
            <iframe
              key={`${selectedPath}-${reloadNonce}`}
              srcDoc={content}
              title={selectedPath}
              sandbox="allow-scripts allow-same-origin allow-forms"
              style={{ width: '100%', height: '100%', border: 'none', display: 'block', background: '#fff' }}
            />
          </div>
        )}
      </div>
    </div>
  );
}
