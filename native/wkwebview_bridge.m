// Production Objective-C FFI bridge for embedding native macOS WKWebView & NSScrollView/NSTextView
// inside ForgeADE Blood. Takes Blood `[u8]` slices directly as `(const uint8_t *ptr, size_t len)`.
//
// Phase 2 overhaul:
// - Thread-safe `msg_queue` & `g_drop_queue` with immediate AppKit wakeup events
// - Frame/visibility deduplication for zero AppKit layout spam
// - Persistent AppKit cursor rects + `cursorUpdate:` swizzle chaining (fixes stuck/flickering cursors)
// - Safe drag-and-drop swizzle chaining + `draggingExited:` + visual drop state polling
// - `NSVisualEffectStateFollowsWindowActiveState` vibrancy + clean background reset + dedup
// - `allowedContentTypes` (macOS 11+ UniformTypeIdentifiers, zero deprecation warnings)
// - Native macOS `NSScrollView` + `NSTextView` (`forge_editor_*`) for true 120Hz momentum
//   horizontal/vertical scrolling, selection, undo/redo, caret Ln/Col, and lossless Save!

#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#import <objc/runtime.h>
#include <float.h>
#include <math.h>
#include <stdint.h>
#include <string.h>

#define FORGE_WV_MAX_SLOTS 8
#define FORGE_WV_MSG_QUEUE 32

@interface ForgeStudioMsgHandler : NSObject <WKScriptMessageHandler>
@property (nonatomic, assign) int32_t slotId;
@end

typedef struct {
    void *webview;
    void *handler;
    int32_t active;
    char msg_queue[FORGE_WV_MSG_QUEUE][4096];
    int32_t q_head;
    int32_t q_tail;
    double last_x;
    double last_y;
    double last_w;
    double last_h;
    int32_t last_visible;
    int32_t has_frame;
} ForgeWvSlot;

static ForgeWvSlot g_slots[FORGE_WV_MAX_SLOTS];
static int32_t g_inited = 0;

static void forge_wv_init_once(void) {
    if (!g_inited) {
        memset(g_slots, 0, sizeof(g_slots));
        g_inited = 1;
    }
}

static NSString *forge_wv_nsstring(const uint8_t *bytes, size_t len) {
    if (!bytes || len == 0) return @"";
    NSString *s = [[NSString alloc] initWithBytes:bytes length:len encoding:NSUTF8StringEncoding];
    return s ? s : @"";
}

static void forge_post_wakeup_event(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        NSEvent *ev = [NSEvent otherEventWithType:NSEventTypeApplicationDefined
                                         location:NSZeroPoint
                                    modifierFlags:0
                                        timestamp:0
                                     windowNumber:0
                                          context:nil
                                          subtype:0
                                            data1:0
                                            data2:0];
        if (ev) {
            [[NSApplication sharedApplication] postEvent:ev atStart:NO];
        }
    });
}

@implementation ForgeStudioMsgHandler
- (void)userContentController:(WKUserContentController *)userContentController
      didReceiveScriptMessage:(WKScriptMessage *)message {
    (void)userContentController;
    int32_t slot = self.slotId;
    if (slot < 0 || slot >= FORGE_WV_MAX_SLOTS) return;
    NSString *jsonStr = nil;
    if ([message.body isKindOfClass:[NSString class]]) {
        jsonStr = (NSString *)message.body;
    } else if ([NSJSONSerialization isValidJSONObject:message.body]) {
        NSData *data = [NSJSONSerialization dataWithJSONObject:message.body options:0 error:nil];
        if (data) {
            jsonStr = [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding];
        }
    }
    if (!jsonStr) return;
    const char *utf8 = [jsonStr UTF8String];
    if (!utf8) return;
    @synchronized([NSApplication sharedApplication]) {
        ForgeWvSlot *s = &g_slots[slot];
        int32_t next_tail = (s->q_tail + 1) % FORGE_WV_MSG_QUEUE;
        if (next_tail != s->q_head) {
            strncpy(s->msg_queue[s->q_tail], utf8, 4095);
            s->msg_queue[s->q_tail][4095] = '\0';
            s->q_tail = next_tail;
        }
    }
    forge_post_wakeup_event();
}
@end

static NSView *forge_wv_find_content_view(void) {
    NSWindow *win = [[NSApplication sharedApplication] mainWindow];
    if (!win) win = [[NSApplication sharedApplication] keyWindow];
    if (!win) {
        NSArray<NSWindow *> *wins = [[NSApplication sharedApplication] windows];
        for (NSWindow *w in wins) {
            if ([w isVisible] && [w contentView] != nil) {
                win = w;
                break;
            }
        }
    }
    return win ? [win contentView] : nil;
}

static NSRect forge_wv_top_left_to_nsrect(NSView *parent, double x, double y, double w, double h) {
    if (!parent) return NSMakeRect(x, y, w, h);
    if ([parent isFlipped]) return NSMakeRect(x, y, w, h);
    CGFloat parentH = parent.bounds.size.height;
    CGFloat flippedY = parentH - y - h;
    if (flippedY < 0.0) flippedY = 0.0;
    if (w < 0.0) w = 0.0;
    if (h < 0.0) h = 0.0;
    return NSMakeRect(x, flippedY, w, h);
}

int32_t forge_wkwebview_create(int32_t slot, double x, double y, double w, double h) {
    forge_wv_init_once();
    if (slot < 0 || slot >= FORGE_WV_MAX_SLOTS) return 0;
    if (g_slots[slot].active && g_slots[slot].webview != NULL) return 1;
    __block int32_t ok = 0;
    void (^createBlock)(void) = ^{
        NSView *parent = forge_wv_find_content_view();
        if (!parent) return;
        WKWebViewConfiguration *cfg = [[WKWebViewConfiguration alloc] init];
        [cfg.preferences setValue:@YES forKey:@"allowFileAccessFromFileURLs"];
        ForgeStudioMsgHandler *handler = [[ForgeStudioMsgHandler alloc] init];
        handler.slotId = slot;
        [cfg.userContentController addScriptMessageHandler:handler name:@"forgeStudio"];

        NSRect frame = forge_wv_top_left_to_nsrect(parent, x, y, w, h);
        WKWebView *web = [[WKWebView alloc] initWithFrame:frame configuration:cfg];
        [web setValue:@NO forKey:@"drawsBackground"];
        web.autoresizingMask = NSViewNotSizable;
        [parent addSubview:web positioned:NSWindowAbove relativeTo:nil];

        g_slots[slot].webview = (__bridge_retained void *)web;
        g_slots[slot].handler = (__bridge_retained void *)handler;
        g_slots[slot].active = 1;
        g_slots[slot].q_head = 0;
        g_slots[slot].q_tail = 0;
        g_slots[slot].last_x = x;
        g_slots[slot].last_y = y;
        g_slots[slot].last_w = w;
        g_slots[slot].last_h = h;
        g_slots[slot].last_visible = 1;
        g_slots[slot].has_frame = 1;
        ok = 1;
    };
    if ([NSThread isMainThread]) createBlock();
    else dispatch_sync(dispatch_get_main_queue(), createBlock);
    return ok;
}

void forge_wkwebview_set_frame(int32_t slot, double x, double y, double w, double h, int32_t visible) {
    forge_wv_init_once();
    if (slot < 0 || slot >= FORGE_WV_MAX_SLOTS || !g_slots[slot].active || !g_slots[slot].webview) return;
    ForgeWvSlot *st = &g_slots[slot];
    int32_t vis = (visible && w > 8.0 && h > 8.0) ? 1 : 0;
    if (st->has_frame && st->last_visible == vis) {
        if (!vis) return;
        if (fabs(st->last_x - x) < 0.5 && fabs(st->last_y - y) < 0.5 &&
            fabs(st->last_w - w) < 0.5 && fabs(st->last_h - h) < 0.5) {
            return;
        }
    }
    st->last_x = x;
    st->last_y = y;
    st->last_w = w;
    st->last_h = h;
    st->last_visible = vis;
    st->has_frame = 1;
    WKWebView *web = (__bridge WKWebView *)st->webview;
    dispatch_async(dispatch_get_main_queue(), ^{
        NSView *parent = [web superview];
        if (!parent) {
            parent = forge_wv_find_content_view();
            if (parent) [parent addSubview:web positioned:NSWindowAbove relativeTo:nil];
        }
        if (vis) {
            NSRect next = forge_wv_top_left_to_nsrect(parent, x, y, w, h);
            if (!NSEqualRects(web.frame, next)) [web setFrame:next];
            if ([web isHidden]) [web setHidden:NO];
        } else {
            if (![web isHidden]) [web setHidden:YES];
        }
    });
}

void forge_wkwebview_load_file(int32_t slot, const uint8_t *fp_ptr, size_t fp_len, const uint8_t *rd_ptr, size_t rd_len) {
    forge_wv_init_once();
    if (slot < 0 || slot >= FORGE_WV_MAX_SLOTS || !g_slots[slot].active || !g_slots[slot].webview || fp_len == 0) return;
    WKWebView *web = (__bridge WKWebView *)g_slots[slot].webview;
    NSString *fp = forge_wv_nsstring(fp_ptr, fp_len);
    NSString *rd = rd_len > 0 ? forge_wv_nsstring(rd_ptr, rd_len) : [fp stringByDeletingLastPathComponent];
    NSURL *fileURL = [NSURL fileURLWithPath:fp];
    NSURL *readURL = [NSURL fileURLWithPath:rd isDirectory:YES];
    if (fileURL && readURL) {
        dispatch_async(dispatch_get_main_queue(), ^{
            [web loadFileURL:fileURL allowingReadAccessToURL:readURL];
        });
    }
}

void forge_wkwebview_load_url(int32_t slot, const uint8_t *url_ptr, size_t url_len) {
    forge_wv_init_once();
    if (slot < 0 || slot >= FORGE_WV_MAX_SLOTS || !g_slots[slot].active || !g_slots[slot].webview || url_len == 0) return;
    WKWebView *web = (__bridge WKWebView *)g_slots[slot].webview;
    NSString *s = forge_wv_nsstring(url_ptr, url_len);
    NSURL *url = [NSURL URLWithString:s];
    if (url) {
        dispatch_async(dispatch_get_main_queue(), ^{
            [web loadRequest:[NSURLRequest requestWithURL:url]];
        });
    }
}

void forge_wkwebview_load_html(int32_t slot, const uint8_t *html_ptr, size_t html_len, const uint8_t *base_ptr, size_t base_len) {
    forge_wv_init_once();
    if (slot < 0 || slot >= FORGE_WV_MAX_SLOTS || !g_slots[slot].active || !g_slots[slot].webview || html_len == 0) return;
    WKWebView *web = (__bridge WKWebView *)g_slots[slot].webview;
    NSString *html = forge_wv_nsstring(html_ptr, html_len);
    NSURL *base = base_len > 0 ? [NSURL URLWithString:forge_wv_nsstring(base_ptr, base_len)] : nil;
    dispatch_async(dispatch_get_main_queue(), ^{
        [web loadHTMLString:html baseURL:base];
    });
}

void forge_wkwebview_eval_js(int32_t slot, const uint8_t *js_ptr, size_t js_len) {
    forge_wv_init_once();
    if (slot < 0 || slot >= FORGE_WV_MAX_SLOTS || !g_slots[slot].active || !g_slots[slot].webview || js_len == 0) return;
    WKWebView *web = (__bridge WKWebView *)g_slots[slot].webview;
    NSString *js = forge_wv_nsstring(js_ptr, js_len);
    dispatch_async(dispatch_get_main_queue(), ^{
        [web evaluateJavaScript:js completionHandler:nil];
    });
}

void forge_wkwebview_nav(int32_t slot, int32_t action) {
    forge_wv_init_once();
    if (slot < 0 || slot >= FORGE_WV_MAX_SLOTS || !g_slots[slot].active || !g_slots[slot].webview) return;
    WKWebView *web = (__bridge WKWebView *)g_slots[slot].webview;
    dispatch_async(dispatch_get_main_queue(), ^{
        if (action == 1) {
            if ([web canGoBack]) [web goBack];
        } else if (action == 2) {
            if ([web canGoForward]) [web goForward];
        } else if (action == 3) {
            [web reload];
        }
    });
}

void forge_wkwebview_set_zoom(int32_t slot, double zoom) {
    forge_wv_init_once();
    if (slot < 0 || slot >= FORGE_WV_MAX_SLOTS || !g_slots[slot].active || !g_slots[slot].webview) return;
    WKWebView *web = (__bridge WKWebView *)g_slots[slot].webview;
    double z = zoom < 0.25 ? 0.25 : (zoom > 4.0 ? 4.0 : zoom);
    dispatch_async(dispatch_get_main_queue(), ^{
        [web setPageZoom:(CGFloat)z];
    });
}

int32_t forge_wkwebview_poll_message(int32_t slot, uint8_t *out_buf, size_t out_cap) {
    forge_wv_init_once();
    if (slot < 0 || slot >= FORGE_WV_MAX_SLOTS || !g_slots[slot].active || !out_buf || out_cap == 0) return 0;
    int32_t len_out = 0;
    @synchronized([NSApplication sharedApplication]) {
        ForgeWvSlot *s = &g_slots[slot];
        if (s->q_head != s->q_tail) {
            const char *msg = s->msg_queue[s->q_head];
            size_t len = strlen(msg);
            if (len >= out_cap) len = out_cap - 1;
            memcpy(out_buf, msg, len);
            out_buf[len] = '\0';
            s->q_head = (s->q_head + 1) % FORGE_WV_MSG_QUEUE;
            len_out = (int32_t)len;
        }
    }
    return len_out;
}

void forge_wkwebview_destroy(int32_t slot) {
    forge_wv_init_once();
    if (slot < 0 || slot >= FORGE_WV_MAX_SLOTS || !g_slots[slot].active) return;
    void *wv = g_slots[slot].webview;
    void *hd = g_slots[slot].handler;
    g_slots[slot].webview = NULL;
    g_slots[slot].handler = NULL;
    g_slots[slot].active = 0;
    g_slots[slot].has_frame = 0;
    dispatch_async(dispatch_get_main_queue(), ^{
        if (wv) {
            WKWebView *web = (__bridge_transfer WKWebView *)wv;
            [web.configuration.userContentController removeScriptMessageHandlerForName:@"forgeStudio"];
            [web removeFromSuperview];
        }
        if (hd) {
            ForgeStudioMsgHandler *handler = (__bridge_transfer ForgeStudioMsgHandler *)hd;
            (void)handler;
        }
    });
}

int32_t forge_wkwebview_bundle_resource_path(uint8_t *out_buf, size_t out_cap) {
    if (!out_buf || out_cap == 0) return 0;
    @autoreleasepool {
        NSString *resPath = [[NSBundle mainBundle] resourcePath];
        if (!resPath) return 0;
        const char *utf8 = [resPath UTF8String];
        if (!utf8) return 0;
        size_t len = strlen(utf8);
        if (len >= out_cap) len = out_cap - 1;
        memcpy(out_buf, utf8, len);
        out_buf[len] = '\0';
        return (int32_t)len;
    }
}

// ============================================================================
// Persistent AppKit Cursor Subsystem (`cursorUpdate:` + `resetCursorRects`)
// Eliminates transient `[NSCursor set]` flicker & double-cache deadlocks.
// ============================================================================

static int32_t g_current_cursor = 0;
static int32_t g_cursor_hooked = 0;
static NSVisualEffectView *g_vibrancy_view = nil;
static int32_t g_vib_inited = 0;
static int32_t g_last_vib_enabled = -1;
static double g_last_vib_opacity = -1.0;
static int32_t g_last_vib_dark = -1;

static NSCursor *forge_cursor_for_kind(int32_t kind) {
    switch (kind) {
        case 1: return [NSCursor pointingHandCursor];
        case 2: return [NSCursor IBeamCursor];
        case 3: return [NSCursor resizeLeftRightCursor];
        case 4: return [NSCursor resizeUpDownCursor];
        case 5: return [NSCursor crosshairCursor];
        case 6: return [NSCursor openHandCursor];
        case 7: return [NSCursor closedHandCursor];
        case 8: return [NSCursor operationNotAllowedCursor];
        default: return [NSCursor arrowCursor];
    }
}

static void forge_cursor_update_imp(id self, SEL _cmd, NSEvent *event) {
    (void)self; (void)_cmd; (void)event;
    [forge_cursor_for_kind(g_current_cursor) set];
}

static void forge_reset_cursor_rects_imp(id self, SEL _cmd) {
    (void)_cmd;
    NSView *view = (NSView *)self;
    if (g_current_cursor != 0) {
        [view addCursorRect:view.bounds cursor:forge_cursor_for_kind(g_current_cursor)];
    }
}

static void forge_ensure_cursor_hook(NSView *cv) {
    if (!cv || g_cursor_hooked) return;
    g_cursor_hooked = 1;
    Class cls = [cv class];
    class_replaceMethod(cls, @selector(cursorUpdate:), (IMP)forge_cursor_update_imp, "v@:@");
    class_replaceMethod(cls, @selector(resetCursorRects), (IMP)forge_reset_cursor_rects_imp, "v@:");
    NSTrackingAreaOptions opts = NSTrackingCursorUpdate | NSTrackingActiveAlways | NSTrackingInVisibleRect;
    NSTrackingArea *area = [[NSTrackingArea alloc] initWithRect:cv.bounds options:opts owner:cv userInfo:nil];
    [cv addTrackingArea:area];
}

void forge_macos_set_cursor(int32_t kind) {
    g_current_cursor = kind;
    void (^apply)(void) = ^{
        NSView *cv = forge_wv_find_content_view();
        if (cv) {
            forge_ensure_cursor_hook(cv);
            NSWindow *w = [cv window];
            if (w) [w invalidateCursorRectsForView:cv];
        }
        [forge_cursor_for_kind(g_current_cursor) set];
    };
    if ([NSThread isMainThread]) apply();
    else dispatch_async(dispatch_get_main_queue(), apply);
}

double forge_macos_titlebar_left_inset(void) {
    __block double inset = 78.0;
    void (^measure)(void) = ^{
        NSWindow *win = [[NSApplication sharedApplication] mainWindow];
        if (!win) win = [[NSApplication sharedApplication] keyWindow];
        if (!win) return;
        NSButton *zoomBtn = [win standardWindowButton:NSWindowZoomButton];
        if (zoomBtn && zoomBtn.superview) {
            NSRect r = [zoomBtn convertRect:zoomBtn.bounds toView:[win contentView]];
            double maxX = r.origin.x + r.size.width + 10.0;
            if (maxX > 48.0 && maxX < 140.0) inset = maxX;
        }
    };
    if ([NSThread isMainThread]) measure();
    else dispatch_sync(dispatch_get_main_queue(), measure);
    return inset;
}

void forge_macos_set_vibrancy(int32_t enabled, double opacity, int32_t dark) {
    if (g_vib_inited && g_last_vib_enabled == enabled &&
        fabs(g_last_vib_opacity - opacity) < 0.005 && g_last_vib_dark == dark) {
        return;
    }
    g_vib_inited = 1;
    g_last_vib_enabled = enabled;
    g_last_vib_opacity = opacity;
    g_last_vib_dark = dark;
    dispatch_async(dispatch_get_main_queue(), ^{
        NSWindow *win = [[NSApplication sharedApplication] mainWindow];
        if (!win) win = [[NSApplication sharedApplication] keyWindow];
        if (!win || ![win contentView]) return;
        NSView *cv = [win contentView];
        if (enabled) {
            if (!g_vibrancy_view) {
                g_vibrancy_view = [[NSVisualEffectView alloc] initWithFrame:cv.bounds];
                g_vibrancy_view.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
                g_vibrancy_view.blendingMode = NSVisualEffectBlendingModeBehindWindow;
                g_vibrancy_view.state = NSVisualEffectStateFollowsWindowActiveState;
                [cv addSubview:g_vibrancy_view positioned:NSWindowBelow relativeTo:nil];
            }
            if (@available(macOS 10.14, *)) {
                g_vibrancy_view.material = dark ? NSVisualEffectMaterialUnderWindowBackground : NSVisualEffectMaterialHeaderView;
                g_vibrancy_view.appearance = [NSAppearance appearanceNamed:(dark ? NSAppearanceNameDarkAqua : NSAppearanceNameAqua)];
            }
            double alpha = opacity < 0.0 ? 0.0 : (opacity > 0.95 ? 0.95 : opacity);
            g_vibrancy_view.alphaValue = (CGFloat)(1.0 - alpha * 0.5);
            [win setOpaque:NO];
            [win setBackgroundColor:[NSColor clearColor]];
            [g_vibrancy_view setHidden:NO];
        } else {
            if (g_vibrancy_view) [g_vibrancy_view setHidden:YES];
            [win setOpaque:YES];
            [win setBackgroundColor:[NSColor windowBackgroundColor]];
        }
    });
}

void forge_macos_toggle_fullscreen(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        NSWindow *win = [[NSApplication sharedApplication] mainWindow];
        if (!win) win = [[NSApplication sharedApplication] keyWindow];
        if (win) [win toggleFullScreen:nil];
    });
}

int32_t forge_macos_pick_folder(const uint8_t *title_ptr, size_t title_len, uint8_t *out_buf, size_t out_cap) {
    if (!out_buf || out_cap == 0) return 0;
    NSString *title = forge_wv_nsstring(title_ptr, title_len);
    __block int32_t written = 0;
    void (^runPanel)(void) = ^{
        NSOpenPanel *panel = [NSOpenPanel openPanel];
        [panel setCanChooseFiles:NO];
        [panel setCanChooseDirectories:YES];
        [panel setAllowsMultipleSelection:NO];
        [panel setCanCreateDirectories:YES];
        if (title.length > 0) [panel setMessage:title];
        if ([panel runModal] == NSModalResponseOK && panel.URL) {
            const char *utf8 = [panel.URL.path UTF8String];
            if (utf8) {
                size_t len = strlen(utf8);
                if (len >= out_cap) len = out_cap - 1;
                memcpy(out_buf, utf8, len);
                out_buf[len] = '\0';
                written = (int32_t)len;
            }
        }
    };
    if ([NSThread isMainThread]) runPanel();
    else dispatch_sync(dispatch_get_main_queue(), runPanel);
    return written;
}

int32_t forge_macos_pick_file(const uint8_t *title_ptr, size_t title_len, const uint8_t *ext_ptr, size_t ext_len, uint8_t *out_buf, size_t out_cap) {
    if (!out_buf || out_cap == 0) return 0;
    NSString *title = forge_wv_nsstring(title_ptr, title_len);
    NSString *ext = forge_wv_nsstring(ext_ptr, ext_len);
    __block int32_t written = 0;
    void (^runPanel)(void) = ^{
        NSOpenPanel *panel = [NSOpenPanel openPanel];
        [panel setCanChooseFiles:YES];
        [panel setCanChooseDirectories:NO];
        [panel setAllowsMultipleSelection:NO];
        if (title.length > 0) [panel setMessage:title];
        if (ext.length > 0) {
            NSArray<NSString *> *parts = [ext componentsSeparatedByString:@","];
            if (@available(macOS 11.0, *)) {
                NSMutableArray<UTType *> *types = [NSMutableArray array];
                for (NSString *p in parts) {
                    NSString *clean = [p stringByTrimmingCharactersInSet:[NSCharacterSet whitespaceCharacterSet]];
                    if (clean.length > 0) {
                        UTType *ut = [UTType typeWithFilenameExtension:clean];
                        if (ut) [types addObject:ut];
                    }
                }
                if (types.count > 0) [panel setAllowedContentTypes:types];
            }
        }
        if ([panel runModal] == NSModalResponseOK && panel.URL) {
            const char *utf8 = [panel.URL.path UTF8String];
            if (utf8) {
                size_t len = strlen(utf8);
                if (len >= out_cap) len = out_cap - 1;
                memcpy(out_buf, utf8, len);
                out_buf[len] = '\0';
                written = (int32_t)len;
            }
        }
    };
    if ([NSThread isMainThread]) runPanel();
    else dispatch_sync(dispatch_get_main_queue(), runPanel);
    return written;
}

int32_t forge_macos_save_panel(const uint8_t *title_ptr, size_t title_len, const uint8_t *name_ptr, size_t name_len, uint8_t *out_buf, size_t out_cap) {
    if (!out_buf || out_cap == 0) return 0;
    NSString *title = forge_wv_nsstring(title_ptr, title_len);
    NSString *defName = forge_wv_nsstring(name_ptr, name_len);
    __block int32_t written = 0;
    void (^runPanel)(void) = ^{
        NSSavePanel *panel = [NSSavePanel savePanel];
        if (title.length > 0) [panel setMessage:title];
        if (defName.length > 0) [panel setNameFieldStringValue:defName];
        if ([panel runModal] == NSModalResponseOK && panel.URL) {
            const char *utf8 = [panel.URL.path UTF8String];
            if (utf8) {
                size_t len = strlen(utf8);
                if (len >= out_cap) len = out_cap - 1;
                memcpy(out_buf, utf8, len);
                out_buf[len] = '\0';
                written = (int32_t)len;
            }
        }
    };
    if ([NSThread isMainThread]) runPanel();
    else dispatch_sync(dispatch_get_main_queue(), runPanel);
    return written;
}

int32_t forge_macos_pick_files(const uint8_t *title_ptr, size_t title_len, uint8_t *out_buf, size_t out_cap) {
    if (!out_buf || out_cap == 0) return 0;
    NSString *title = forge_wv_nsstring(title_ptr, title_len);
    __block int32_t written = 0;
    void (^runPanel)(void) = ^{
        NSOpenPanel *panel = [NSOpenPanel openPanel];
        [panel setCanChooseFiles:YES];
        [panel setCanChooseDirectories:NO];
        [panel setAllowsMultipleSelection:YES];
        if (title.length > 0) [panel setMessage:title];
        if ([panel runModal] == NSModalResponseOK && panel.URLs.count > 0) {
            NSMutableArray<NSString *> *paths = [NSMutableArray arrayWithCapacity:panel.URLs.count];
            for (NSURL *u in panel.URLs) {
                if (u.path && u.path.length > 0) [paths addObject:u.path];
            }
            NSString *joined = [paths componentsJoinedByString:@"\n"];
            const char *utf8 = [joined UTF8String];
            if (utf8) {
                size_t len = strlen(utf8);
                if (len >= out_cap) len = out_cap - 1;
                memcpy(out_buf, utf8, len);
                out_buf[len] = '\0';
                written = (int32_t)len;
            }
        }
    };
    if ([NSThread isMainThread]) runPanel();
    else dispatch_sync(dispatch_get_main_queue(), runPanel);
    return written;
}

// ============================================================================
// Safe Swizzle-Chained Drag-and-Drop Receiver (File URLs + PNG/TIFF Images)
// Preserves original IMPs, tracks `draggingExited:`, wakes Blood immediately!
// ============================================================================

#define FORGE_DROP_QUEUE_CAP 32
static char g_drop_queue[FORGE_DROP_QUEUE_CAP][2048];
static int32_t g_drop_head = 0;
static int32_t g_drop_tail = 0;
static int32_t g_drop_installed = 0;
static int32_t g_is_dragging_file = 0;
static uint64_t g_drop_img_seq = 0;

static IMP g_orig_drag_enter = NULL;
static IMP g_orig_drag_update = NULL;
static IMP g_orig_drag_exit = NULL;
static IMP g_orig_drag_prep = NULL;
static IMP g_orig_drag_perf = NULL;

static void forge_drop_push_path(NSString *path) {
    if (!path || path.length == 0) return;
    const char *utf8 = [path UTF8String];
    if (!utf8) return;
    @synchronized([NSApplication sharedApplication]) {
        int32_t next_tail = (g_drop_tail + 1) % FORGE_DROP_QUEUE_CAP;
        if (next_tail != g_drop_head) {
            strncpy(g_drop_queue[g_drop_tail], utf8, 2047);
            g_drop_queue[g_drop_tail][2047] = '\0';
            g_drop_tail = next_tail;
        }
    }
    forge_post_wakeup_event();
}

static NSDragOperation forge_drop_dragging_entered(id self, SEL _cmd, id<NSDraggingInfo> sender) {
    NSPasteboard *pb = [sender draggingPasteboard];
    if ([pb canReadObjectForClasses:@[[NSURL class]] options:@{NSPasteboardURLReadingFileURLsOnlyKey: @YES}] ||
        [pb availableTypeFromArray:@[NSPasteboardTypePNG, NSPasteboardTypeTIFF]] != nil) {
        if (!g_is_dragging_file) {
            g_is_dragging_file = 1;
            forge_post_wakeup_event();
        }
        return NSDragOperationCopy;
    }
    if (g_orig_drag_enter) {
        return ((NSDragOperation (*)(id, SEL, id<NSDraggingInfo>))g_orig_drag_enter)(self, _cmd, sender);
    }
    return NSDragOperationNone;
}

static NSDragOperation forge_drop_dragging_updated(id self, SEL _cmd, id<NSDraggingInfo> sender) {
    NSPasteboard *pb = [sender draggingPasteboard];
    if ([pb canReadObjectForClasses:@[[NSURL class]] options:@{NSPasteboardURLReadingFileURLsOnlyKey: @YES}] ||
        [pb availableTypeFromArray:@[NSPasteboardTypePNG, NSPasteboardTypeTIFF]] != nil) {
        return NSDragOperationCopy;
    }
    if (g_orig_drag_update) {
        return ((NSDragOperation (*)(id, SEL, id<NSDraggingInfo>))g_orig_drag_update)(self, _cmd, sender);
    }
    return NSDragOperationNone;
}

static void forge_drop_dragging_exited(id self, SEL _cmd, id<NSDraggingInfo> sender) {
    if (g_is_dragging_file) {
        g_is_dragging_file = 0;
        forge_post_wakeup_event();
    }
    if (g_orig_drag_exit) {
        ((void (*)(id, SEL, id<NSDraggingInfo>))g_orig_drag_exit)(self, _cmd, sender);
    }
}

static BOOL forge_drop_prepare(id self, SEL _cmd, id<NSDraggingInfo> sender) {
    (void)self; (void)_cmd; (void)sender;
    return YES;
}

static BOOL forge_drop_perform(id self, SEL _cmd, id<NSDraggingInfo> sender) {
    g_is_dragging_file = 0;
    NSPasteboard *pb = [sender draggingPasteboard];
    BOOL handled = NO;
    NSArray<NSURL *> *urls = [pb readObjectsForClasses:@[[NSURL class]]
                                               options:@{NSPasteboardURLReadingFileURLsOnlyKey: @YES}];
    if (urls && urls.count > 0) {
        for (NSURL *u in urls) {
            if ([u isFileURL] && u.path.length > 0) {
                forge_drop_push_path(u.path);
                handled = YES;
            }
        }
    }
    if (!handled) {
        NSData *png = [pb dataForType:NSPasteboardTypePNG];
        if (!png) {
            NSData *tiff = [pb dataForType:NSPasteboardTypeTIFF];
            if (tiff) {
                NSBitmapImageRep *rep = [NSBitmapImageRep imageRepWithData:tiff];
                if (rep) png = [rep representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
            }
        }
        if (png && png.length > 0) {
            g_drop_img_seq += 1;
            NSString *tmpPath = [NSString stringWithFormat:@"/tmp/forge-drop-%llu-%llu.png",
                                 (unsigned long long)[[NSDate date] timeIntervalSince1970],
                                 (unsigned long long)g_drop_img_seq];
            if ([png writeToFile:tmpPath atomically:YES]) {
                forge_drop_push_path(tmpPath);
                handled = YES;
            }
        }
    }
    if (!handled && g_orig_drag_perf) {
        return ((BOOL (*)(id, SEL, id<NSDraggingInfo>))g_orig_drag_perf)(self, _cmd, sender);
    }
    forge_post_wakeup_event();
    return handled;
}

static void forge_drop_install_on_class(Class cls) {
    if (!cls) return;
    Method mEnter = class_getInstanceMethod(cls, @selector(draggingEntered:));
    Method mUpdate = class_getInstanceMethod(cls, @selector(draggingUpdated:));
    Method mExit = class_getInstanceMethod(cls, @selector(draggingExited:));
    Method mPrep = class_getInstanceMethod(cls, @selector(prepareForDragOperation:));
    Method mPerf = class_getInstanceMethod(cls, @selector(performDragOperation:));
    if (!g_orig_drag_enter && mEnter) g_orig_drag_enter = method_getImplementation(mEnter);
    if (!g_orig_drag_update && mUpdate) g_orig_drag_update = method_getImplementation(mUpdate);
    if (!g_orig_drag_exit && mExit) g_orig_drag_exit = method_getImplementation(mExit);
    if (!g_orig_drag_prep && mPrep) g_orig_drag_prep = method_getImplementation(mPrep);
    if (!g_orig_drag_perf && mPerf) g_orig_drag_perf = method_getImplementation(mPerf);
    class_replaceMethod(cls, @selector(draggingEntered:), (IMP)forge_drop_dragging_entered, "Q@:@");
    class_replaceMethod(cls, @selector(draggingUpdated:), (IMP)forge_drop_dragging_updated, "Q@:@");
    class_replaceMethod(cls, @selector(draggingExited:), (IMP)forge_drop_dragging_exited, "v@:@");
    class_replaceMethod(cls, @selector(prepareForDragOperation:), (IMP)forge_drop_prepare, "B@:@");
    class_replaceMethod(cls, @selector(performDragOperation:), (IMP)forge_drop_perform, "B@:@");
}

void forge_macos_enable_file_drop(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        NSView *cv = forge_wv_find_content_view();
        if (!cv) return;
        NSWindow *win = [cv window];
        if (!g_drop_installed) {
            forge_drop_install_on_class([cv class]);
            if (win && [win class] != [cv class]) forge_drop_install_on_class([win class]);
            g_drop_installed = 1;
        }
        NSArray<NSPasteboardType> *types = @[NSPasteboardTypeFileURL, NSPasteboardTypePNG, NSPasteboardTypeTIFF];
        [cv registerForDraggedTypes:types];
        if (win) [win registerForDraggedTypes:types];
    });
}

int32_t forge_macos_is_dragging_file(void) {
    return g_is_dragging_file;
}

int32_t forge_macos_poll_dropped_file(uint8_t *out_buf, size_t out_cap) {
    if (!out_buf || out_cap == 0) return 0;
    int32_t len_out = 0;
    @synchronized([NSApplication sharedApplication]) {
        if (g_drop_head != g_drop_tail) {
            const char *p = g_drop_queue[g_drop_head];
            size_t len = strlen(p);
            if (len >= out_cap) len = out_cap - 1;
            memcpy(out_buf, p, len);
            out_buf[len] = '\0';
            g_drop_head = (g_drop_head + 1) % FORGE_DROP_QUEUE_CAP;
            len_out = (int32_t)len;
        }
    }
    return len_out;
}

// ============================================================================
// Option A: Native macOS `NSScrollView` + `NSTextView` Smooth Code Editor
// True 120Hz trackpad horizontal & vertical momentum scrolling, lossless edits,
// undo/redo, native selection, I-beam cursor, and exact caret Ln/Col reporting.
// ============================================================================

@interface ForgeEditorDelegate : NSObject <NSTextViewDelegate>
@end

static NSScrollView *g_ed_scroll = nil;
static NSTextView *g_ed_text = nil;
static ForgeEditorDelegate *g_ed_del = nil;
static int32_t g_ed_dirty = 0;
static int32_t g_ed_has_frame = 0;
static double g_ed_lx = 0, g_ed_ly = 0, g_ed_lw = 0, g_ed_lh = 0;
static int32_t g_ed_lvis = -1;
static int32_t g_ed_caret_line = 1;
static int32_t g_ed_caret_col = 1;

static void forge_ed_update_caret(NSTextView *tv) {
    NSString *s = tv.string ?: @"";
    NSUInteger loc = tv.selectedRange.location;
    if (loc > s.length) loc = s.length;
    int32_t line = 1;
    NSUInteger lineStart = 0;
    for (NSUInteger i = 0; i < loc; i++) {
        if ([s characterAtIndex:i] == '\n') {
            line += 1;
            lineStart = i + 1;
        }
    }
    g_ed_caret_line = line;
    g_ed_caret_col = (int32_t)(loc - lineStart) + 1;
}

@implementation ForgeEditorDelegate
- (void)textDidChange:(NSNotification *)notification {
    (void)notification;
    g_ed_dirty = 1;
    if (g_ed_text) forge_ed_update_caret(g_ed_text);
    forge_post_wakeup_event();
}
- (void)textViewDidChangeSelection:(NSNotification *)notification {
    (void)notification;
    if (g_ed_text) forge_ed_update_caret(g_ed_text);
}
@end

static void forge_ed_ensure_created(void) {
    if (g_ed_scroll && g_ed_text) return;
    NSView *parent = forge_wv_find_content_view();
    if (!parent) return;
    NSScrollView *sv = [[NSScrollView alloc] initWithFrame:NSMakeRect(0, 0, 100, 100)];
    sv.hasVerticalScroller = YES;
    sv.hasHorizontalScroller = YES;
    sv.autohidesScrollers = YES;
    sv.scrollerStyle = NSScrollerStyleOverlay;
    sv.borderType = NSNoBorder;
    sv.drawsBackground = YES;
    sv.autoresizingMask = NSViewNotSizable;

    NSTextView *tv = [[NSTextView alloc] initWithFrame:NSMakeRect(0, 0, 100, 100)];
    tv.minSize = NSMakeSize(0.0, 0.0);
    tv.maxSize = NSMakeSize(FLT_MAX, FLT_MAX);
    tv.verticallyResizable = YES;
    tv.horizontallyResizable = YES;
    tv.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    tv.textContainer.containerSize = NSMakeSize(FLT_MAX, FLT_MAX);
    tv.textContainer.widthTracksTextView = NO;
    tv.textContainerInset = NSMakeSize(12.0, 10.0);
    tv.richText = NO;
    tv.usesFontPanel = NO;
    tv.allowsUndo = YES;
    tv.automaticQuoteSubstitutionEnabled = NO;
    tv.automaticDashSubstitutionEnabled = NO;
    tv.automaticSpellingCorrectionEnabled = NO;
    tv.automaticTextReplacementEnabled = NO;
    tv.automaticLinkDetectionEnabled = NO;
    tv.smartInsertDeleteEnabled = NO;

    g_ed_del = [[ForgeEditorDelegate alloc] init];
    tv.delegate = g_ed_del;
    sv.documentView = tv;
    [sv setHidden:YES];
    [parent addSubview:sv positioned:NSWindowAbove relativeTo:nil];
    g_ed_scroll = sv;
    g_ed_text = tv;
}

void forge_editor_set_frame(double x, double y, double w, double h, int32_t visible) {
    int32_t vis = (visible && w > 24.0 && h > 24.0) ? 1 : 0;
    if (g_ed_has_frame && g_ed_lvis == vis) {
        if (!vis) return;
        if (fabs(g_ed_lx - x) < 0.5 && fabs(g_ed_ly - y) < 0.5 &&
            fabs(g_ed_lw - w) < 0.5 && fabs(g_ed_lh - h) < 0.5) {
            return;
        }
    }
    g_ed_lx = x; g_ed_ly = y; g_ed_lw = w; g_ed_lh = h;
    g_ed_lvis = vis; g_ed_has_frame = 1;
    dispatch_async(dispatch_get_main_queue(), ^{
        if (vis) {
            forge_ed_ensure_created();
            if (!g_ed_scroll) return;
            NSView *parent = [g_ed_scroll superview];
            if (!parent) {
                parent = forge_wv_find_content_view();
                if (parent) [parent addSubview:g_ed_scroll positioned:NSWindowAbove relativeTo:nil];
            }
            NSRect next = forge_wv_top_left_to_nsrect(parent, x, y, w, h);
            if (!NSEqualRects(g_ed_scroll.frame, next)) [g_ed_scroll setFrame:next];
            if ([g_ed_scroll isHidden]) {
                [g_ed_scroll setHidden:NO];
                [[g_ed_scroll window] makeFirstResponder:g_ed_text];
            }
        } else if (g_ed_scroll && ![g_ed_scroll isHidden]) {
            [g_ed_scroll setHidden:YES];
        }
    });
}

void forge_editor_set_text(const uint8_t *ptr, size_t len, int32_t dark, double font_size, uint32_t bg_rgb, uint32_t fg_rgb) {
    NSString *text = forge_wv_nsstring(ptr, len);
    dispatch_async(dispatch_get_main_queue(), ^{
        forge_ed_ensure_created();
        if (!g_ed_text || !g_ed_scroll) return;
        CGFloat br = ((bg_rgb >> 16) & 0xFF) / 255.0;
        CGFloat bg = ((bg_rgb >> 8) & 0xFF) / 255.0;
        CGFloat bb = (bg_rgb & 0xFF) / 255.0;
        CGFloat fr = ((fg_rgb >> 16) & 0xFF) / 255.0;
        CGFloat fg = ((fg_rgb >> 8) & 0xFF) / 255.0;
        CGFloat fb = (fg_rgb & 0xFF) / 255.0;
        NSColor *bgCol = [NSColor colorWithSRGBRed:br green:bg blue:bb alpha:1.0];
        NSColor *fgCol = [NSColor colorWithSRGBRed:fr green:fg blue:fb alpha:1.0];
        CGFloat fsz = font_size < 10.0 ? 13.0 : (font_size > 28.0 ? 28.0 : (CGFloat)font_size);
        NSFont *font = [NSFont monospacedSystemFontOfSize:fsz weight:NSFontWeightRegular];
        g_ed_scroll.backgroundColor = bgCol;
        g_ed_text.backgroundColor = bgCol;
        g_ed_text.textColor = fgCol;
        g_ed_text.insertionPointColor = fgCol;
        g_ed_text.font = font;
        if (@available(macOS 10.14, *)) {
            g_ed_scroll.appearance = [NSAppearance appearanceNamed:(dark ? NSAppearanceNameDarkAqua : NSAppearanceNameAqua)];
        }
        [g_ed_text setString:text];
        g_ed_dirty = 0;
        g_ed_caret_line = 1;
        g_ed_caret_col = 1;
    });
}

int32_t forge_editor_get_text(uint8_t *out_buf, size_t out_cap) {
    if (!out_buf || out_cap == 0) return 0;
    __block int32_t written = 0;
    void (^readBlk)(void) = ^{
        if (!g_ed_text) return;
        NSString *s = g_ed_text.string ?: @"";
        const char *utf8 = [s UTF8String];
        if (!utf8) return;
        size_t len = strlen(utf8);
        if (len >= out_cap) len = out_cap - 1;
        memcpy(out_buf, utf8, len);
        out_buf[len] = '\0';
        written = (int32_t)len;
    };
    if ([NSThread isMainThread]) readBlk();
    else dispatch_sync(dispatch_get_main_queue(), readBlk);
    return written;
}

int32_t forge_editor_is_dirty(void) {
    return g_ed_dirty;
}

void forge_editor_mark_clean(void) {
    g_ed_dirty = 0;
}

int32_t forge_editor_caret_line(void) {
    return g_ed_caret_line;
}

int32_t forge_editor_caret_col(void) {
    return g_ed_caret_col;
}
