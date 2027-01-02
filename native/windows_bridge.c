/*
 * ForgeADE Blood — Cross-Platform Windows Bridge (`native/windows_bridge.c`)
 * Implements the exact 38 ABI symbols declared in `src/core/wkwebview_ffi.blood`
 * using standard Win32 APIs (cursors, fullscreen toggle, executable dir, shell open).
 */
#include <stdint.h>
#include <stddef.h>
#include <string.h>

#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <commdlg.h>
#include <mmsystem.h>
#include <shellapi.h>
#include <shlobj.h>
#include <stdio.h>

static int32_t copy_wide_utf8(const wchar_t *ws, uint8_t *out_buf, size_t out_cap) {
    if (!ws || !out_buf || out_cap == 0) return 0;
    int n = WideCharToMultiByte(CP_UTF8, 0, ws, -1, (char *)out_buf, (int)out_cap, NULL, NULL);
    return n > 1 ? (int32_t)(n - 1) : 0;
}

static void utf8_to_wide(const uint8_t *ptr, size_t len, wchar_t *wbuf, size_t wcap) {
    if (!wbuf || wcap == 0) return;
    wbuf[0] = L'\0';
    if (!ptr || len == 0) return;
    int n = MultiByteToWideChar(CP_UTF8, 0, (const char *)ptr, (int)len, wbuf, (int)wcap - 1);
    if (n > 0) wbuf[n] = L'\0';
}

static void win_open_utf8(const uint8_t *ptr, size_t len) {
    if (!ptr || len == 0) return;
    wchar_t wbuf[2048];
    utf8_to_wide(ptr, len, wbuf, 2048);
    if (wbuf[0] != L'\0') ShellExecuteW(NULL, L"open", wbuf, NULL, NULL, SW_SHOWNORMAL);
}
#endif

int32_t forge_wkwebview_create(int32_t slot, double x, double y, double w, double h) {
    (void)slot; (void)x; (void)y; (void)w; (void)h;
    return 0;
}

void forge_wkwebview_set_frame(int32_t slot, double x, double y, double w, double h, int32_t visible) {
    (void)slot; (void)x; (void)y; (void)w; (void)h; (void)visible;
}

void forge_wkwebview_load_file(int32_t slot, const uint8_t *fp_ptr, size_t fp_len, const uint8_t *rd_ptr, size_t rd_len) {
    (void)slot; (void)rd_ptr; (void)rd_len;
#ifdef _WIN32
    win_open_utf8(fp_ptr, fp_len);
#else
    (void)fp_ptr; (void)fp_len;
#endif
}

void forge_wkwebview_load_url(int32_t slot, const uint8_t *url_ptr, size_t url_len) {
    (void)slot;
#ifdef _WIN32
    win_open_utf8(url_ptr, url_len);
#else
    (void)url_ptr; (void)url_len;
#endif
}

void forge_wkwebview_load_html(int32_t slot, const uint8_t *html_ptr, size_t html_len, const uint8_t *base_ptr, size_t base_len) {
    (void)slot; (void)html_ptr; (void)html_len; (void)base_ptr; (void)base_len;
}

void forge_wkwebview_eval_js(int32_t slot, const uint8_t *js_ptr, size_t js_len) {
    (void)slot; (void)js_ptr; (void)js_len;
}

void forge_wkwebview_nav(int32_t slot, int32_t action) {
    (void)slot; (void)action;
}

void forge_wkwebview_set_zoom(int32_t slot, double zoom) {
    (void)slot; (void)zoom;
}

int32_t forge_wkwebview_poll_message(int32_t slot, uint8_t *out_buf, size_t out_cap) {
    (void)slot; (void)out_buf; (void)out_cap;
    return 0;
}

void forge_wkwebview_destroy(int32_t slot) {
    (void)slot;
}

int32_t forge_wkwebview_bundle_resource_path(uint8_t *out_buf, size_t out_cap) {
#ifdef _WIN32
    wchar_t path[MAX_PATH];
    DWORD n = GetModuleFileNameW(NULL, path, MAX_PATH);
    if (n == 0 || n >= MAX_PATH) return 0;
    wchar_t *slash = wcsrchr(path, L'\\');
    if (slash) *slash = L'\0';
    return copy_wide_utf8(path, out_buf, out_cap);
#else
    (void)out_buf; (void)out_cap;
    return 0;
#endif
}

void forge_macos_set_cursor(int32_t kind) {
#ifdef _WIN32
    LPCWSTR cid = IDC_ARROW;
    switch (kind) {
        case 1: cid = IDC_HAND; break;
        case 2: cid = IDC_IBEAM; break;
        case 3: cid = IDC_SIZEWE; break;
        case 4: cid = IDC_SIZENS; break;
        case 5: cid = IDC_CROSS; break;
        case 6:
        case 7: cid = IDC_SIZEALL; break;
        case 8: cid = IDC_NO; break;
        default: cid = IDC_ARROW; break;
    }
    SetCursor(LoadCursorW(NULL, cid));
#else
    (void)kind;
#endif
}

double forge_macos_titlebar_left_inset(void) {
    return 0.0; /* No macOS traffic-light buttons on Windows. */
}

void forge_macos_set_vibrancy(int32_t enabled, double opacity, int32_t dark) {
    (void)enabled; (void)opacity; (void)dark;
}

void forge_macos_toggle_fullscreen(void) {
#ifdef _WIN32
    HWND hwnd = GetActiveWindow();
    if (!hwnd) return;
    if (IsZoomed(hwnd)) {
        ShowWindow(hwnd, SW_RESTORE);
    } else {
        ShowWindow(hwnd, SW_MAXIMIZE);
    }
#endif
}

int32_t forge_macos_pick_folder(const uint8_t *title_ptr, size_t title_len, uint8_t *out_buf, size_t out_cap) {
#ifdef _WIN32
    wchar_t wtitle[256];
    utf8_to_wide(title_ptr, title_len, wtitle, 256);
    BROWSEINFOW bi;
    memset(&bi, 0, sizeof(bi));
    bi.hwndOwner = GetActiveWindow();
    bi.lpszTitle = wtitle[0] ? wtitle : L"Select Folder";
    bi.ulFlags = BIF_RETURNONLYFSDIRS | BIF_NEWDIALOGSTYLE;
    PIDLIST_ABSOLUTE pidl = SHBrowseForFolderW(&bi);
    if (!pidl) return 0;
    wchar_t path[MAX_PATH];
    int32_t res = 0;
    if (SHGetPathFromIDListW(pidl, path)) {
        res = copy_wide_utf8(path, out_buf, out_cap);
    }
    CoTaskMemFree(pidl);
    return res;
#else
    (void)title_ptr; (void)title_len; (void)out_buf; (void)out_cap;
    return 0;
#endif
}

int32_t forge_macos_pick_file(const uint8_t *title_ptr, size_t title_len, const uint8_t *ext_ptr, size_t ext_len, uint8_t *out_buf, size_t out_cap) {
#ifdef _WIN32
    (void)ext_ptr; (void)ext_len;
    wchar_t wtitle[256], wfile[MAX_PATH];
    utf8_to_wide(title_ptr, title_len, wtitle, 256);
    wfile[0] = L'\0';
    OPENFILENAMEW ofn;
    memset(&ofn, 0, sizeof(ofn));
    ofn.lStructSize = sizeof(ofn);
    ofn.hwndOwner = GetActiveWindow();
    ofn.lpstrFile = wfile;
    ofn.nMaxFile = MAX_PATH;
    ofn.lpstrTitle = wtitle[0] ? wtitle : L"Open File";
    ofn.lpstrFilter = L"All Files\0*.*\0";
    ofn.Flags = OFN_PATHMUSTEXIST | OFN_FILEMUSTEXIST | OFN_NOCHANGEDIR;
    if (!GetOpenFileNameW(&ofn)) return 0;
    return copy_wide_utf8(wfile, out_buf, out_cap);
#else
    (void)title_ptr; (void)title_len; (void)ext_ptr; (void)ext_len; (void)out_buf; (void)out_cap;
    return 0;
#endif
}

int32_t forge_macos_save_panel(const uint8_t *title_ptr, size_t title_len, const uint8_t *name_ptr, size_t name_len, uint8_t *out_buf, size_t out_cap) {
#ifdef _WIN32
    wchar_t wtitle[256], wfile[MAX_PATH];
    utf8_to_wide(title_ptr, title_len, wtitle, 256);
    utf8_to_wide(name_ptr, name_len, wfile, MAX_PATH);
    OPENFILENAMEW ofn;
    memset(&ofn, 0, sizeof(ofn));
    ofn.lStructSize = sizeof(ofn);
    ofn.hwndOwner = GetActiveWindow();
    ofn.lpstrFile = wfile;
    ofn.nMaxFile = MAX_PATH;
    ofn.lpstrTitle = wtitle[0] ? wtitle : L"Save File";
    ofn.lpstrFilter = L"All Files\0*.*\0";
    ofn.Flags = OFN_OVERWRITEPROMPT | OFN_NOCHANGEDIR;
    if (!GetSaveFileNameW(&ofn)) return 0;
    return copy_wide_utf8(wfile, out_buf, out_cap);
#else
    (void)title_ptr; (void)title_len; (void)name_ptr; (void)name_len; (void)out_buf; (void)out_cap;
    return 0;
#endif
}

int32_t forge_macos_pick_files(const uint8_t *title_ptr, size_t title_len, uint8_t *out_buf, size_t out_cap) {
    return forge_macos_pick_file(title_ptr, title_len, NULL, 0, out_buf, out_cap);
}

void forge_macos_enable_file_drop(void) {}

int32_t forge_macos_is_dragging_file(void) { return 0; }

int32_t forge_macos_poll_dropped_file(uint8_t *out_buf, size_t out_cap) {
    (void)out_buf; (void)out_cap;
    return 0;
}

void forge_editor_set_frame(double x, double y, double w, double h, int32_t visible) {
    (void)x; (void)y; (void)w; (void)h; (void)visible;
}
void forge_editor_set_text(const uint8_t *ptr, size_t len, int32_t dark, double font_size, uint32_t bg_rgb, uint32_t fg_rgb) {
    (void)ptr; (void)len; (void)dark; (void)font_size; (void)bg_rgb; (void)fg_rgb;
}
int32_t forge_editor_get_text(uint8_t *out_buf, size_t out_cap) {
    (void)out_buf; (void)out_cap;
    return 0;
}
int32_t forge_editor_is_dirty(void) { return 0; }
void forge_editor_mark_clean(void) {}
int32_t forge_editor_caret_line(void) { return 1; }
int32_t forge_editor_caret_col(void) { return 1; }
void forge_editor_set_spans(const uint8_t *ptr, size_t len) { (void)ptr; (void)len; }
void forge_editor_select_range(int32_t utf8_start, int32_t utf8_len) { (void)utf8_start; (void)utf8_len; }
int32_t forge_editor_replace_all(const uint8_t *find_ptr, size_t find_len, const uint8_t *repl_ptr, size_t repl_len) {
    (void)find_ptr; (void)find_len; (void)repl_ptr; (void)repl_len;
    return 0;
}
#ifdef _WIN32
static int32_t g_win_audio_open = 0;
static int32_t g_win_audio_playing = 0;
#endif

void forge_macos_audio_stop(void) {
#ifdef _WIN32
    if (g_win_audio_open) {
        mciSendStringW(L"stop forge_bgm", NULL, 0, NULL);
        mciSendStringW(L"close forge_bgm", NULL, 0, NULL);
        g_win_audio_open = 0;
    }
    g_win_audio_playing = 0;
#endif
}

int32_t forge_macos_audio_play(const uint8_t *ptr, size_t len, double volume) {
#ifdef _WIN32
    if (!ptr || len == 0) return 0;
    forge_macos_audio_stop();
    wchar_t wpath[2048], cmd[2304];
    utf8_to_wide(ptr, len, wpath, 2048);
    swprintf(cmd, 2304, L"open \"%ls\" alias forge_bgm", wpath);
    if (mciSendStringW(cmd, NULL, 0, NULL) != 0) return 0;
    g_win_audio_open = 1;
    forge_macos_audio_set_volume(volume);
    if (mciSendStringW(L"play forge_bgm", NULL, 0, NULL) != 0) {
        forge_macos_audio_stop();
        return 0;
    }
    g_win_audio_playing = 1;
    return 1;
#else
    (void)ptr; (void)len; (void)volume;
    return 0;
#endif
}

int32_t forge_macos_audio_toggle_pause(const uint8_t *ptr, size_t len, double volume) {
#ifdef _WIN32
    if (!g_win_audio_open) return forge_macos_audio_play(ptr, len, volume);
    if (g_win_audio_playing) {
        mciSendStringW(L"pause forge_bgm", NULL, 0, NULL);
        g_win_audio_playing = 0;
        return 0;
    }
    mciSendStringW(L"resume forge_bgm", NULL, 0, NULL);
    g_win_audio_playing = 1;
    return 1;
#else
    (void)ptr; (void)len; (void)volume;
    return 0;
#endif
}

void forge_macos_audio_set_volume(double volume) {
#ifdef _WIN32
    if (!g_win_audio_open) return;
    int v = (int)(volume * 1000.0);
    if (v < 0) v = 0;
    if (v > 1000) v = 1000;
    wchar_t cmd[64];
    swprintf(cmd, 64, L"setaudio forge_bgm volume to %d", v);
    mciSendStringW(cmd, NULL, 0, NULL);
#else
    (void)volume;
#endif
}

int32_t forge_macos_audio_is_playing(void) {
#ifdef _WIN32
    return g_win_audio_playing;
#else
    return 0;
#endif
}

int32_t forge_macos_audio_poll_finished(void) {
#ifdef _WIN32
    if (!g_win_audio_open || !g_win_audio_playing) return 0;
    wchar_t buf[64];
    if (mciSendStringW(L"status forge_bgm mode", buf, 64, NULL) == 0 && wcscmp(buf, L"stopped") == 0) {
        g_win_audio_playing = 0;
        return 1;
    }
    return 0;
#else
    return 0;
#endif
}
