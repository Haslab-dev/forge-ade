import type { ThemeSummary } from './types';

const DEFAULT_THEME_COLOR = '#0d1117';

const MANAGED_CSS_VARS = [
  '--bg',
  '--surface',
  '--surface-2',
  '--surface-overlay',
  '--surface-glass',
  '--surface-2-glass',
  '--border',
  '--text',
  '--text-muted',
  '--accent',
  '--accent-dim',
  '--green',
  '--green-bg',
  '--amber',
  '--amber-bg',
  '--red',
  '--red-bg',
] as const;

export function withAlpha(color: string, alpha: number): string {
  const trimmed = color.trim();
  const hex = trimmed.startsWith('#') ? trimmed.slice(1) : '';
  if (hex.length === 3 || hex.length === 4) {
    const r = parseInt(hex[0] + hex[0], 16);
    const g = parseInt(hex[1] + hex[1], 16);
    const b = parseInt(hex[2] + hex[2], 16);
    if (!Number.isNaN(r) && !Number.isNaN(g) && !Number.isNaN(b)) {
      return `rgba(${r}, ${g}, ${b}, ${alpha})`;
    }
  }
  if (hex.length === 6 || hex.length === 8) {
    const r = parseInt(hex.slice(0, 2), 16);
    const g = parseInt(hex.slice(2, 4), 16);
    const b = parseInt(hex.slice(4, 6), 16);
    if (!Number.isNaN(r) && !Number.isNaN(g) && !Number.isNaN(b)) {
      return `rgba(${r}, ${g}, ${b}, ${alpha})`;
    }
  }
  return `color-mix(in srgb, ${trimmed} ${Math.round(alpha * 100)}%, transparent)`;
}

function setMetaThemeColor(color: string): void {
  const meta = document.querySelector('meta[name="theme-color"]');
  if (meta) {
    meta.setAttribute('content', color);
  }
}

export function applyThemeToDocument(theme: ThemeSummary): void {
  const root = document.documentElement;
  const c = theme.colors ?? {};

  const directMap: Array<[string, string | undefined]> = [
    ['--bg', c.bg],
    ['--surface', c.surface],
    ['--surface-2', c.surfaceRaised],
    ['--surface-overlay', c.surfaceOverlay],
    ['--border', c.border],
    ['--text', c.text],
    ['--text-muted', c.textMuted],
    ['--accent', c.accent],
    ['--green', c.success],
    ['--amber', c.warning],
    ['--red', c.error],
  ];

  for (const [varName, value] of directMap) {
    if (value) {
      root.style.setProperty(varName, value);
    } else {
      root.style.removeProperty(varName);
    }
  }

  if (c.accent) root.style.setProperty('--accent-dim', withAlpha(c.accent, 0.14));
  if (c.success) root.style.setProperty('--green-bg', withAlpha(c.success, 0.16));
  if (c.warning) root.style.setProperty('--amber-bg', withAlpha(c.warning, 0.16));
  if (c.error) root.style.setProperty('--red-bg', withAlpha(c.error, 0.16));

  const glassAlpha =
    typeof theme.glassOpacity === 'number' && theme.glassOpacity > 0
      ? Math.min(0.92, Math.max(0.45, theme.glassOpacity))
      : 0.78;
  const surfaceBase = c.surface || '#161b22';
  const surfaceRaisedBase = c.surfaceRaised || surfaceBase;
  root.style.setProperty('--surface-glass', withAlpha(surfaceBase, glassAlpha));
  root.style.setProperty('--surface-2-glass', withAlpha(surfaceRaisedBase, glassAlpha));

  root.style.colorScheme = theme.appearance === 'light' ? 'light' : 'dark';
  setMetaThemeColor(c.bg || c.surface || DEFAULT_THEME_COLOR);
}

export function resetThemeOnDocument(): void {
  const root = document.documentElement;
  for (const varName of MANAGED_CSS_VARS) {
    root.style.removeProperty(varName);
  }
  root.style.colorScheme = '';
  setMetaThemeColor(DEFAULT_THEME_COLOR);
}
