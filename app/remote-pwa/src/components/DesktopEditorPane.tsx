import { useCallback, useEffect, useMemo, useRef, useState } from 'preact/hooks';
import { fetchFileRead, writeFileContent } from '../lib/api';
import type { PairingCredentials, Role } from '../lib/types';

export interface OpenEditorTab {
  path: string;
  content: string;
  savedContent: string;
  loading?: boolean;
  error?: string;
}

interface DesktopEditorPaneProps {
  creds: PairingCredentials;
  role: Role;
  tabs: OpenEditorTab[];
  activePath: string;
  onSelectTab: (path: string) => void;
  onCloseTab: (path: string) => void;
  onUpdateTabs: (updater: (prev: OpenEditorTab[]) => OpenEditorTab[]) => void;
  onOpenInCanvas?: (path: string) => void;
}

export function DesktopEditorPane({
  creds,
  role,
  tabs,
  activePath,
  onSelectTab,
  onCloseTab,
  onUpdateTabs,
  onOpenInCanvas,
}: DesktopEditorPaneProps) {
  const [saving, setSaving] = useState(false);
  const [saveMsg, setSaveMsg] = useState<string | null>(null);
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const gutterRef = useRef<HTMLDivElement>(null);
  const canEdit = role === 'full_control';

  const activeTab = tabs.find((t) => t.path === activePath) ?? tabs[0];

  useEffect(() => {
    if (!activeTab || !activeTab.loading) return;
    let cancelled = false;
    fetchFileRead(creds, activeTab.path)
      .then((res) => {
        if (cancelled) return;
        onUpdateTabs((prev) =>
          prev.map((t) =>
            t.path === activeTab.path
              ? { ...t, content: res.content, savedContent: res.content, loading: false, error: undefined }
              : t
          )
        );
      })
      .catch((err: Error) => {
        if (cancelled) return;
        onUpdateTabs((prev) =>
          prev.map((t) =>
            t.path === activeTab.path ? { ...t, loading: false, error: err.message } : t
          )
        );
      });
    return () => {
      cancelled = true;
    };
  }, [activeTab?.path, activeTab?.loading, creds, onUpdateTabs]);

  const handleSave = useCallback(async () => {
    if (!activeTab || !canEdit || saving) return;
    setSaving(true);
    setSaveMsg(null);
    try {
      await writeFileContent(creds, activeTab.path, activeTab.content);
      onUpdateTabs((prev) =>
        prev.map((t) => (t.path === activeTab.path ? { ...t, savedContent: t.content } : t))
      );
      setSaveMsg('Saved');
      setTimeout(() => setSaveMsg(null), 1800);
    } catch (err) {
      setSaveMsg(err instanceof Error ? err.message : 'Save failed');
    } finally {
      setSaving(false);
    }
  }, [activeTab, canEdit, saving, creds, onUpdateTabs]);

  useEffect(() => {
    const onWinKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 's' && activeTab) {
        e.preventDefault();
        void handleSave();
      }
    };
    window.addEventListener('keydown', onWinKey);
    return () => window.removeEventListener('keydown', onWinKey);
  }, [activeTab, handleSave]);

  const lineCount = useMemo(() => {
    if (!activeTab?.content) return 1;
    return activeTab.content.split('\n').length;
  }, [activeTab?.content]);

  const isCanvasPreviewable = Boolean(
    activeTab &&
      (activeTab.path.toLowerCase().endsWith('.html') ||
        activeTab.path.toLowerCase().endsWith('.htm') ||
        activeTab.path.toLowerCase().endsWith('.svg'))
  );

  if (tabs.length === 0) {
    return (
      <div class="dt-editor" style={{ alignItems: 'center', justifyContent: 'center', color: 'var(--text-muted)' }}>
        <div style={{ textAlign: 'center', maxWidth: '320px', padding: '24px' }}>
          <div style={{ fontSize: '15px', fontWeight: 600, color: 'var(--text)', marginBottom: '6px' }}>
            No file open
          </div>
          <div style={{ fontSize: '12.5px' }}>
            Select any file from the Right Drawer Explorer or Git panel to view or edit it here.
          </div>
        </div>
      </div>
    );
  }

  const isDirty = activeTab ? activeTab.content !== activeTab.savedContent : false;

  return (
    <div class="dt-editor">
      <div class="dt-editor-tabs">
        <div class="dt-editor-tab-list">
          {tabs.map((tab) => {
            const dirty = tab.content !== tab.savedContent;
            const name = tab.path.split('/').pop() || tab.path;
            return (
              <div
                key={tab.path}
                class={`dt-editor-tab ${tab.path === activeTab?.path ? 'active' : ''}`}
                onClick={() => onSelectTab(tab.path)}
                title={tab.path}
              >
                <span>
                  {name}
                  {dirty ? ' •' : ''}
                </span>
                <button
                  class="dt-session-tab-close"
                  onClick={(e) => {
                    e.stopPropagation();
                    onCloseTab(tab.path);
                  }}
                  aria-label={`Close ${name}`}
                >
                  ×
                </button>
              </div>
            );
          })}
        </div>

        <div style={{ display: 'flex', alignItems: 'center', gap: '6px', flexShrink: 0 }}>
          {saveMsg && <span style={{ fontSize: '11.5px', color: 'var(--text-muted)' }}>{saveMsg}</span>}
          {activeTab && isCanvasPreviewable && onOpenInCanvas && (
            <button
              class="btn btn-sm"
              onClick={() => onOpenInCanvas(activeTab.path)}
              style={{ height: '24px', padding: '0 8px', fontSize: '11px' }}
              title="Preview in Canvas Mode"
            >
              Preview Canvas
            </button>
          )}
          {activeTab && (
            <button
              class="btn btn-sm"
              onClick={() =>
                onUpdateTabs((prev) =>
                  prev.map((t) => (t.path === activeTab.path ? { ...t, loading: true, error: undefined } : t))
                )
              }
              style={{ height: '24px', padding: '0 8px', fontSize: '11px' }}
              title="Reload file from disk"
            >
              ↻
            </button>
          )}
          {canEdit && activeTab && (
            <button
              class={`btn btn-sm ${isDirty ? 'btn-primary' : ''}`}
              disabled={!isDirty || saving}
              onClick={() => void handleSave()}
              style={{ height: '24px', padding: '0 10px', fontSize: '11.5px' }}
            >
              {saving ? 'Saving…' : isDirty ? 'Save (⌘S)' : 'Saved'}
            </button>
          )}
        </div>
      </div>

      {activeTab?.loading ? (
        <div style={{ padding: '16px', color: 'var(--text-muted)' }}>Loading {activeTab.path}…</div>
      ) : activeTab?.error ? (
        <div style={{ padding: '16px', color: 'var(--red)' }}>{activeTab.error}</div>
      ) : (
        <div class="dt-editor-body">
          <div class="dt-editor-gutter" ref={gutterRef} aria-hidden="true">
            {Array.from({ length: lineCount }, (_, idx) => (
              <div key={idx}>{idx + 1}</div>
            ))}
          </div>
          <textarea
            ref={textareaRef}
            class="dt-editor-textarea"
            value={activeTab?.content ?? ''}
            readOnly={!canEdit}
            spellcheck={false}
            onScroll={(e) => {
              if (gutterRef.current) {
                gutterRef.current.scrollTop = (e.target as HTMLTextAreaElement).scrollTop;
              }
            }}
            onInput={(e) => {
              const val = (e.target as HTMLTextAreaElement).value;
              onUpdateTabs((prev) =>
                prev.map((t) => (t.path === activeTab.path ? { ...t, content: val } : t))
              );
            }}
            onKeyDown={(e) => {
              if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 's') {
                e.preventDefault();
                void handleSave();
              } else if (e.key === 'Tab' && canEdit) {
                e.preventDefault();
                const el = e.currentTarget;
                const start = el.selectionStart;
                const end = el.selectionEnd;
                const val = el.value;
                const next = val.slice(0, start) + '  ' + val.slice(end);
                onUpdateTabs((prev) =>
                  prev.map((t) => (t.path === activeTab.path ? { ...t, content: next } : t))
                );
                requestAnimationFrame(() => {
                  if (textareaRef.current) {
                    textareaRef.current.selectionStart = start + 2;
                    textareaRef.current.selectionEnd = start + 2;
                  }
                });
              }
            }}
          />
        </div>
      )}
    </div>
  );
}
