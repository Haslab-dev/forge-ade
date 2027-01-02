/*
 * ForgeADE Blood — Cross-Platform Linux Bridge (`native/linux_bridge.c`)
 * Implements the exact 38 ABI symbols declared in `src/core/wkwebview_ffi.blood`
 * with zero mandatory GTK/WebKit header dependencies so builds succeed cleanly
 * on any POSIX/Linux toolchain. Uses `zenity`/`kdialog` for native dialogs and
 * `xdg-open` for external preview/URL opening.
 */
#include <stdint.h>
#include <stddef.h>
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/types.h>
#include <sys/wait.h>
#include <unistd.h>

static int32_t copy_str_out(const char *src, uint8_t *out_buf, size_t out_cap) {
    if (!src || !out_buf || out_cap == 0) return 0;
    size_t len = strlen(src);
    while (len > 0 && (src[len - 1] == '\n' || src[len - 1] == '\r')) len--;
    if (len >= out_cap) len = out_cap - 1;
    memcpy(out_buf, src, len);
    out_buf[len] = '\0';
    return (int32_t)len;
}

static int32_t run_dialog_cmd(const char *cmd, uint8_t *out_buf, size_t out_cap) {
    FILE *fp = popen(cmd, "r");
    if (!fp) return 0;
    char buf[4096];
    buf[0] = '\0';
    size_t n = fread(buf, 1, sizeof(buf) - 1, fp);
    buf[n] = '\0';
    int rc = pclose(fp);
    if (rc != 0 || n == 0) return 0;
    return copy_str_out(buf, out_buf, out_cap);
}

static void shell_escape_arg(const uint8_t *ptr, size_t len, char *out, size_t cap) {
    size_t o = 0;
    if (o + 1 < cap) out[o++] = '\'';
    for (size_t i = 0; i < len && o + 5 < cap; i++) {
        uint8_t c = ptr[i];
        if (c == '\'') {
            out[o++] = '\''; out[o++] = '\\'; out[o++] = '\''; out[o++] = '\'';
        } else if (c >= 32 && c != 127) {
            out[o++] = (char)c;
        }
    }
    if (o + 1 < cap) out[o++] = '\'';
    out[o] = '\0';
}

static void xdg_open_bytes(const uint8_t *ptr, size_t len) {
    if (!ptr || len == 0) return;
    char esc[2048];
    shell_escape_arg(ptr, len, esc, sizeof(esc));
    char cmd[2200];
    snprintf(cmd, sizeof(cmd), "xdg-open %s >/dev/null 2>&1 &", esc);
    (void)system(cmd);
}

int32_t forge_wkwebview_create(int32_t slot, double x, double y, double w, double h) {
    (void)slot; (void)x; (void)y; (void)w; (void)h;
    return 0; /* Headless/external browser fallback unless WebKit2GTK addon is linked. */
}

void forge_wkwebview_set_frame(int32_t slot, double x, double y, double w, double h, int32_t visible) {
    (void)slot; (void)x; (void)y; (void)w; (void)h; (void)visible;
}

void forge_wkwebview_load_file(int32_t slot, const uint8_t *fp_ptr, size_t fp_len, const uint8_t *rd_ptr, size_t rd_len) {
    (void)slot; (void)rd_ptr; (void)rd_len;
    xdg_open_bytes(fp_ptr, fp_len);
}

void forge_wkwebview_load_url(int32_t slot, const uint8_t *url_ptr, size_t url_len) {
    (void)slot;
    xdg_open_bytes(url_ptr, url_len);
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
    char exe[4096];
    ssize_t n = readlink("/proc/self/exe", exe, sizeof(exe) - 1);
    if (n <= 0) return 0;
    exe[n] = '\0';
    char *slash = strrchr(exe, '/');
    if (slash) *slash = '\0';
    return copy_str_out(exe, out_buf, out_cap);
}

void forge_macos_set_cursor(int32_t kind) {
    (void)kind;
}

double forge_macos_titlebar_left_inset(void) {
    return 0.0; /* No macOS traffic-light buttons on Linux. */
}

void forge_macos_set_vibrancy(int32_t enabled, double opacity, int32_t dark) {
    (void)enabled; (void)opacity; (void)dark;
}

void forge_macos_toggle_fullscreen(void) {
}

int32_t forge_macos_pick_folder(const uint8_t *title_ptr, size_t title_len, uint8_t *out_buf, size_t out_cap) {
    char esc[512];
    shell_escape_arg(title_ptr, title_len, esc, sizeof(esc));
    char cmd[1024];
    snprintf(cmd, sizeof(cmd),
             "zenity --file-selection --directory --title=%s 2>/dev/null || kdialog --getexistingdirectory . --title %s 2>/dev/null",
             esc, esc);
    return run_dialog_cmd(cmd, out_buf, out_cap);
}

int32_t forge_macos_pick_file(const uint8_t *title_ptr, size_t title_len, const uint8_t *ext_ptr, size_t ext_len, uint8_t *out_buf, size_t out_cap) {
    char esc[512];
    shell_escape_arg(title_ptr, title_len, esc, sizeof(esc));
    char flt[256];
    flt[0] = '\0';
    if (ext_ptr && ext_len > 0 && ext_len < 64) {
        char ext_clean[80];
        size_t o = 0;
        for (size_t i = 0; i < ext_len && o + 1 < sizeof(ext_clean); i++) {
            uint8_t c = ext_ptr[i];
            if ((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.') {
                ext_clean[o++] = (char)c;
            }
        }
        ext_clean[o] = '\0';
        if (o > 0) {
            snprintf(flt, sizeof(flt), "--file-filter='*.%s'", ext_clean[0] == '.' ? ext_clean + 1 : ext_clean);
        }
    }
    char cmd[1280];
    snprintf(cmd, sizeof(cmd),
             "zenity --file-selection --title=%s %s 2>/dev/null || kdialog --getopenfilename . --title %s 2>/dev/null",
             esc, flt, esc);
    return run_dialog_cmd(cmd, out_buf, out_cap);
}

int32_t forge_macos_save_panel(const uint8_t *title_ptr, size_t title_len, const uint8_t *name_ptr, size_t name_len, uint8_t *out_buf, size_t out_cap) {
    char et[512], en[512];
    shell_escape_arg(title_ptr, title_len, et, sizeof(et));
    shell_escape_arg(name_ptr, name_len, en, sizeof(en));
    char cmd[1400];
    snprintf(cmd, sizeof(cmd),
             "zenity --file-selection --save --confirm-overwrite --title=%s --filename=%s 2>/dev/null || kdialog --getsavefilename %s --title %s 2>/dev/null",
             et, en, en, et);
    return run_dialog_cmd(cmd, out_buf, out_cap);
}

int32_t forge_macos_pick_files(const uint8_t *title_ptr, size_t title_len, uint8_t *out_buf, size_t out_cap) {
    char esc[512];
    shell_escape_arg(title_ptr, title_len, esc, sizeof(esc));
    char cmd[1024];
    snprintf(cmd, sizeof(cmd), "zenity --file-selection --multiple --separator='\\n' --title=%s 2>/dev/null", esc);
    return run_dialog_cmd(cmd, out_buf, out_cap);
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
static pid_t g_linux_audio_pid = 0;
static int32_t g_linux_audio_paused = 0;
static int32_t g_linux_audio_finished = 0;

static void linux_audio_reap(void) {
    if (g_linux_audio_pid > 0) {
        int st = 0;
        pid_t r = waitpid(g_linux_audio_pid, &st, WNOHANG);
        if (r == g_linux_audio_pid || r < 0) {
            g_linux_audio_pid = 0;
            g_linux_audio_paused = 0;
            g_linux_audio_finished = 1;
        }
    }
}

void forge_macos_audio_stop(void) {
    if (g_linux_audio_pid > 0) {
        kill(g_linux_audio_pid, SIGTERM);
        int st = 0;
        (void)waitpid(g_linux_audio_pid, &st, WNOHANG);
        g_linux_audio_pid = 0;
    }
    g_linux_audio_paused = 0;
    g_linux_audio_finished = 0;
}

int32_t forge_macos_audio_play(const uint8_t *ptr, size_t len, double volume) {
    if (!ptr || len == 0) return 0;
    forge_macos_audio_stop();
    char path[2048];
    size_t n = len < sizeof(path) - 1 ? len : sizeof(path) - 1;
    memcpy(path, ptr, n);
    path[n] = '\0';
    int vol_pct = (int)(volume * 100.0);
    if (vol_pct < 0) vol_pct = 0;
    if (vol_pct > 100) vol_pct = 100;
    char vol_arg[32];
    snprintf(vol_arg, sizeof(vol_arg), "--volume=%d", vol_pct);
    pid_t pid = fork();
    if (pid == 0) {
        execlp("mpv", "mpv", "--no-video", "--really-quiet", vol_arg, path, (char *)NULL);
        execlp("ffplay", "ffplay", "-nodisp", "-autoexit", "-loglevel", "quiet", path, (char *)NULL);
        execlp("paplay", "paplay", path, (char *)NULL);
        _exit(127);
    }
    if (pid > 0) {
        g_linux_audio_pid = pid;
        g_linux_audio_paused = 0;
        g_linux_audio_finished = 0;
        return 1;
    }
    return 0;
}

int32_t forge_macos_audio_toggle_pause(const uint8_t *ptr, size_t len, double volume) {
    linux_audio_reap();
    if (g_linux_audio_pid <= 0) {
        return forge_macos_audio_play(ptr, len, volume);
    }
    if (g_linux_audio_paused) {
        kill(g_linux_audio_pid, SIGCONT);
        g_linux_audio_paused = 0;
        return 1;
    }
    kill(g_linux_audio_pid, SIGSTOP);
    g_linux_audio_paused = 1;
    return 0;
}

void forge_macos_audio_set_volume(double volume) { (void)volume; }

int32_t forge_macos_audio_is_playing(void) {
    linux_audio_reap();
    return (g_linux_audio_pid > 0 && !g_linux_audio_paused) ? 1 : 0;
}

int32_t forge_macos_audio_poll_finished(void) {
    linux_audio_reap();
    if (g_linux_audio_finished) {
        g_linux_audio_finished = 0;
        return 1;
    }
    return 0;
}
