#!/usr/bin/env python3
"""Download official Tabler UI SVG icons into assets/icons/tabler/ and generate
`src/ui/tabler_icons.blood` with O(1) enum-indexed TablerIcon support."""

import concurrent.futures
import pathlib
import re
import sys
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parent.parent
OUT_OUTLINE = ROOT / "assets" / "icons" / "tabler" / "outline"
OUT_FILLED = ROOT / "assets" / "icons" / "tabler" / "filled"
BASE_URL = "https://raw.githubusercontent.com/tabler/tabler-icons/v3.31.0/icons"

# Map ForgeADE PascalCase icon names -> (style, tabler-kebab-slug)
ICON_MAP = {
    "Activity": ("outline", "activity"),
    "Adjustments": ("outline", "adjustments-horizontal"),
    "AlertCircle": ("outline", "alert-circle"),
    "AlertTriangle": ("outline", "alert-triangle"),
    "Archive": ("outline", "archive"),
    "ArrowDown": ("outline", "arrow-down"),
    "ArrowDownLeft": ("outline", "arrow-down-left"),
    "ArrowDownToLine": ("outline", "arrow-bar-to-down"),
    "ArrowLeft": ("outline", "arrow-left"),
    "ArrowRight": ("outline", "arrow-right"),
    "ArrowUp": ("outline", "arrow-up"),
    "ArrowUpRight": ("outline", "arrow-up-right"),
    "ArrowsExchange": ("outline", "arrows-exchange"),
    "ArrowsMaximize": ("outline", "arrows-maximize"),
    "ArrowsMinimize": ("outline", "arrows-minimize"),
    "ArrowsShuffle": ("outline", "arrows-shuffle"),
    "Bell": ("outline", "bell"),
    "BellOff": ("outline", "bell-off"),
    "Bolt": ("outline", "bolt"),
    "Book": ("outline", "book"),
    "Bookmark": ("outline", "bookmark"),
    "Bot": ("outline", "robot"),
    "Braces": ("outline", "braces"),
    "Brain": ("outline", "brain"),
    "BrandCss3": ("outline", "brand-css3"),
    "BrandGithub": ("outline", "brand-github"),
    "BrandGolang": ("outline", "brand-golang"),
    "BrandHtml5": ("outline", "brand-html5"),
    "BrandJavascript": ("outline", "brand-javascript"),
    "BrandPython": ("outline", "brand-python"),
    "BrandTypescript": ("outline", "brand-typescript"),
    "Browser": ("outline", "browser"),
    "Brush": ("outline", "brush"),
    "Bug": ("outline", "bug"),
    "Calendar": ("outline", "calendar"),
    "ChartBar": ("outline", "chart-bar"),
    "Check": ("outline", "check"),
    "Checklist": ("outline", "checklist"),
    "ChevronDown": ("outline", "chevron-down"),
    "ChevronLeft": ("outline", "chevron-left"),
    "ChevronRight": ("outline", "chevron-right"),
    "ChevronUp": ("outline", "chevron-up"),
    "ChevronsDownUp": ("outline", "selector"),
    "Circle": ("outline", "circle"),
    "CircleCheck": ("outline", "circle-check"),
    "CircleDot": ("outline", "circle-dot"),
    "CirclePlus": ("outline", "circle-plus"),
    "CircleX": ("outline", "circle-x"),
    "Clock": ("outline", "clock"),
    "Code": ("outline", "code"),
    "ColorSwatch": ("outline", "color-swatch"),
    "Columns": ("outline", "columns-2"),
    "Command": ("outline", "command"),
    "Compass": ("outline", "compass"),
    "Copy": ("outline", "copy"),
    "CopyCheck": ("outline", "copy-check"),
    "Cpu": ("outline", "cpu"),
    "Database": ("outline", "database"),
    "DeviceFloppy": ("outline", "device-floppy"),
    "DeviceMobile": ("outline", "device-mobile"),
    "Dots": ("outline", "dots"),
    "DotsVertical": ("outline", "dots-vertical"),
    "Download": ("outline", "download"),
    "Edit": ("outline", "edit"),
    "Eraser": ("outline", "eraser"),
    "ExternalLink": ("outline", "external-link"),
    "Eye": ("outline", "eye"),
    "EyeOff": ("outline", "eye-off"),
    "File": ("outline", "file"),
    "FileCode": ("outline", "file-code"),
    "FileDiff": ("outline", "file-diff"),
    "FilePen": ("outline", "file-pencil"),
    "FilePlus": ("outline", "file-plus"),
    "FileSearch": ("outline", "file-search"),
    "FileText": ("outline", "file-text"),
    "FileZip": ("outline", "file-zip"),
    "Files": ("outline", "files"),
    "Filter": ("outline", "filter"),
    "Flame": ("outline", "flame"),
    "Flask": ("outline", "flask"),
    "Folder": ("outline", "folder"),
    "FolderOpen": ("outline", "folder-open"),
    "FolderPlus": ("outline", "folder-plus"),
    "FolderTree": ("outline", "folders"),
    "GitBranch": ("outline", "git-branch"),
    "GitCommit": ("outline", "git-commit"),
    "GitCompare": ("outline", "git-compare"),
    "GitFork": ("outline", "git-fork"),
    "GitMerge": ("outline", "git-merge"),
    "GitPullRequest": ("outline", "git-pull-request"),
    "GitPullRequestClosed": ("outline", "git-pull-request-closed"),
    "GitPullRequestDraft": ("outline", "git-pull-request-draft"),
    "Globe": ("outline", "world"),
    "GripVertical": ("outline", "grip-vertical"),
    "Hand": ("outline", "hand-stop"),
    "Hash": ("outline", "hash"),
    "Help": ("outline", "help"),
    "HelpCircle": ("outline", "help-circle"),
    "History": ("outline", "history"),
    "Inbox": ("outline", "inbox"),
    "InfoCircle": ("outline", "info-circle"),
    "Json": ("outline", "json"),
    "Key": ("outline", "key"),
    "Keyboard": ("outline", "keyboard"),
    "Layers": ("outline", "layers-subtract"),
    "LayoutGrid": ("outline", "layout-grid"),
    "LayoutKanban": ("outline", "layout-kanban"),
    "List": ("outline", "list"),
    "Loader": ("outline", "loader-2"),
    "Lock": ("outline", "lock"),
    "Markdown": ("outline", "markdown"),
    "Maximize2": ("outline", "arrows-maximize"),
    "Menu": ("outline", "menu-2"),
    "Message": ("outline", "message"),
    "Microphone": ("outline", "microphone"),
    "Minimize": ("outline", "minimize"),
    "Minimize2": ("outline", "arrows-minimize"),
    "Minus": ("outline", "minus"),
    "Moon": ("outline", "moon"),
    "Movie": ("outline", "movie"),
    "Music": ("outline", "music"),
    "Package": ("outline", "package"),
    "Palette": ("outline", "palette"),
    "PanelLeft": ("outline", "layout-sidebar"),
    "PanelRight": ("outline", "layout-sidebar-right"),
    "Paperclip": ("outline", "paperclip"),
    "Pencil": ("outline", "pencil"),
    "Photo": ("outline", "photo"),
    "Pin": ("outline", "pin"),
    "PinFilled": ("filled", "pin"),
    "PlayerPause": ("outline", "player-pause"),
    "PlayerPlay": ("outline", "player-play"),
    "PlayerStop": ("outline", "player-stop"),
    "PlayerTrackNext": ("outline", "player-track-next"),
    "PlayerTrackPrev": ("outline", "player-track-prev"),
    "Plug": ("outline", "plug"),
    "Plus": ("outline", "plus"),
    "Presentation": ("outline", "presentation"),
    "Puzzle": ("outline", "puzzle"),
    "Refresh": ("outline", "refresh"),
    "Repeat": ("outline", "repeat"),
    "Robot": ("outline", "robot"),
    "Rotate": ("outline", "rotate"),
    "Search": ("outline", "search"),
    "Send": ("outline", "send"),
    "Server": ("outline", "server"),
    "Settings": ("outline", "settings"),
    "Shield": ("outline", "shield"),
    "ShieldAlert": ("outline", "shield-exclamation"),
    "ShieldCheck": ("outline", "shield-check"),
    "Sparkles": ("outline", "sparkles"),
    "Square": ("outline", "square"),
    "Star": ("outline", "star"),
    "Sun": ("outline", "sun"),
    "Symbol": ("outline", "code-circle"),
    "Table": ("outline", "table"),
    "Terminal": ("outline", "terminal-2"),
    "ThumbDown": ("outline", "thumb-down"),
    "ThumbUp": ("outline", "thumb-up"),
    "Trash": ("outline", "trash"),
    "Unplug": ("outline", "plug-off"),
    "Upload": ("outline", "upload"),
    "User": ("outline", "user"),
    "Users": ("outline", "users"),
    "Volume": ("outline", "volume"),
    "Wand": ("outline", "wand"),
    "World": ("outline", "world"),
    "Wrench": ("outline", "tool"),
    "X": ("outline", "x"),
    "Zap": ("outline", "bolt"),
    "ZoomIn": ("outline", "zoom-in"),
    "ZoomOut": ("outline", "zoom-out"),
}


def download_one(item):
    style, slug = item
    out_dir = OUT_FILLED if style == "filled" else OUT_OUTLINE
    out_dir.mkdir(parents=True, exist_ok=True)
    dest = out_dir / f"{slug}.svg"
    if dest.exists() and dest.stat().st_size > 60:
        return (style, slug, True, "cached")
    url = f"{BASE_URL}/{style}/{slug}.svg"
    req = urllib.request.Request(url, headers={"User-Agent": "forge-ade-blood/1.0"})
    try:
        with urllib.request.urlopen(req, timeout=15) as resp:
            data = resp.read().decode("utf-8")
        if "<svg" not in data:
            return (style, slug, False, "invalid svg")
        dest.write_text(data, encoding="utf-8")
        return (style, slug, True, "downloaded")
    except Exception as exc:
        return (style, slug, False, str(exc))


def compact_svg(raw: str) -> str:
    # Remove XML comments and collapse whitespace so Blood pkg/svg parses cleanly and fast.
    s = re.sub(r"<!--.*?-->", "", raw, flags=re.S)
    s = re.sub(r"\s+", " ", s).strip()
    s = s.replace("> <", "><")
    return s


def main() -> int:
    unique_targets = sorted(set(ICON_MAP.values()))
    failed = []
    downloaded = 0
    cached = 0
    with concurrent.futures.ThreadPoolExecutor(max_workers=16) as pool:
        for style, slug, ok, status in pool.map(download_one, unique_targets):
            if not ok:
                failed.append((style, slug, status))
            elif status == "downloaded":
                downloaded += 1
            else:
                cached += 1
    print(f"Tabler SVGs: {downloaded} downloaded, {cached} cached, {len(failed)} failed (total {len(unique_targets)})")
    if failed:
        for f in failed:
            print("FAILED:", f)
        return 1

    # Generate src/ui/tabler_icons.blood with typed TablerIcon enum, O(1) index, asset path, and embedded fallback SVG.
    names = sorted(ICON_MAP.keys())
    lines = [
        "namespace forge_ade_blood.ui.tabler",
        "",
        "// Official Tabler Icons v3.31.0 catalog (downloaded into `assets/icons/tabler/`).",
        "// Generated by `tools/download_tabler_icons.py`. Do not hand-edit.",
        "",
        f"pub const ICON_COUNT: u64 = {len(names)}",
        "",
        "@derive(Copy, Eq, Hash, Show)",
        "pub enum TablerIcon {",
    ]
    for n in names:
        lines.append(f"    {n}")
    lines.append("}")
    lines.append("")
    lines.append("/// O(1) dense index in `0..ICON_COUNT` for direct GPU atlas array lookup.")
    lines.append("pub fn TablerIcon.index(ic: TablerIcon) -> u64 {")
    lines.append("    match ic {")
    for idx, n in enumerate(names):
        lines.append(f"        .{n} => {idx},")
    lines.append("    }")
    lines.append("}")
    lines.append("")
    lines.append("/// All TablerIcon variants in dense index order.")
    lines.append("pub fn all_icons() -> Vec<TablerIcon> {")
    lines.append("    [")
    for n in names:
        lines.append(f"        .{n},")
    lines.append("    ]")
    lines.append("}")
    lines.append("")
    lines.append("/// Relative path to the downloaded official Tabler SVG file under `assets/icons/tabler/`.")
    lines.append("pub fn TablerIcon.asset_rel_path(ic: TablerIcon) -> str {")
    lines.append("    match ic {")
    for n in names:
        style, slug = ICON_MAP[n]
        lines.append(f'        .{n} => "assets/icons/tabler/{style}/{slug}.svg",')
    lines.append("    }")
    lines.append("}")
    lines.append("")
    lines.append("/// Canonical PascalCase name.")
    lines.append("pub fn TablerIcon.name(ic: TablerIcon) -> str {")
    lines.append("    match ic {")
    for n in names:
        lines.append(f'        .{n} => "{n}",')
    lines.append("    }")
    lines.append("}")
    lines.append("")
    lines.append("/// Resolve a string icon name (PascalCase or legacy alias) to `TablerIcon`.")
    lines.append("pub fn from_name(name: str) -> Option<TablerIcon> {")
    lines.append("    match name {")
    for n in names:
        lines.append(f'        "{n}" => .Some(.{n}),')
    # Common lowercase aliases used across legacy UI calls
    aliases = {
        "sparkles": "Sparkles",
        "brand": "Sparkles",
        "agent": "Bolt",
        "chat": "Message",
        "message": "Message",
        "bots": "Users",
        "bot": "Robot",
        "board": "LayoutKanban",
        "kanban": "LayoutKanban",
        "editor": "Code",
        "code": "Code",
        "studio": "Palette",
        "palette": "Palette",
        "git": "GitBranch",
        "branch": "GitBranch",
        "settings": "Settings",
        "gear": "Settings",
        "folder": "Folder",
        "file": "File",
        "terminal": "Terminal",
        "bash": "Terminal",
        "search": "Search",
        "check": "Check",
        "close": "X",
        "x": "X",
        "plus": "Plus",
        "minus": "Minus",
        "chevron_down": "ChevronDown",
        "chevron_right": "ChevronRight",
        "chevron_left": "ChevronLeft",
        "chevron_up": "ChevronUp",
        "tool": "Wrench",
        "wrench": "Wrench",
    }
    for alias, target in sorted(aliases.items()):
        lines.append(f'        "{alias}" => .Some(.{target}),')
    lines.append("        _ => .None,")
    lines.append("    }")
    lines.append("}")
    lines.append("")
    lines.append("/// Official downloaded Tabler SVG markup for `ic` (used when disk asset is unavailable or for instant zero-I/O startup).")
    lines.append("pub fn TablerIcon.svg(ic: TablerIcon) -> str {")
    lines.append("    match ic {")
    for n in names:
        style, slug = ICON_MAP[n]
        raw = (OUT_FILLED if style == "filled" else OUT_OUTLINE) / f"{slug}.svg"
        svg = compact_svg(raw.read_text(encoding="utf-8")).replace("\\", "\\\\").replace('"', '\\"')
        lines.append(f'        .{n} => "{svg}",')
    lines.append("    }")
    lines.append("}")
    lines.append("")
    lines.append("/// Backward-compatible lookup by PascalCase or lowercase name.")
    lines.append("pub fn svg_for(name: str) -> str {")
    lines.append("    if from_name(name) is .Some(ic) {")
    lines.append("        ic.svg()")
    lines.append("    } else {")
    lines.append('        ""')
    lines.append("    }")
    lines.append("}")
    lines.append("")
    lines.append("/// Backward-compatible list of all icon names.")
    lines.append("pub fn all_names() -> Vec<str> {")
    lines.append("    [")
    for n in names:
        lines.append(f'        "{n}",')
    lines.append("    ]")
    lines.append("}")
    lines.append("")

    target_blood = ROOT / "src" / "ui" / "tabler_icons.blood"
    target_blood.write_text("\n".join(lines), encoding="utf-8")
    print(f"Generated {target_blood} ({len(names)} icons)")
    return 0


if __name__ == "__main__":
    sys.exit(main())
