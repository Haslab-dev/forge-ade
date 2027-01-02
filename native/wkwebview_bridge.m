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
#import <CoreText/CoreText.h>
#import <WebKit/WebKit.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#import <AVFoundation/AVFoundation.h>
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

static IMP g_orig_cursor_update = NULL;
static IMP g_orig_reset_cursor_rects = NULL;

static void forge_cursor_update_imp(id self, SEL _cmd, NSEvent *event) {
    if (g_current_cursor == 0 && g_orig_cursor_update) {
        ((void (*)(id, SEL, NSEvent *))g_orig_cursor_update)(self, _cmd, event);
        return;
    }
    [forge_cursor_for_kind(g_current_cursor) set];
}

static void forge_reset_cursor_rects_imp(id self, SEL _cmd) {
    if (g_orig_reset_cursor_rects) {
        ((void (*)(id, SEL))g_orig_reset_cursor_rects)(self, _cmd);
    }
    NSView *view = (NSView *)self;
    if (g_current_cursor != 0) {
        [view addCursorRect:view.bounds cursor:forge_cursor_for_kind(g_current_cursor)];
    }
}

static void forge_ensure_cursor_hook(NSView *cv) {
    if (!cv || g_cursor_hooked) return;
    g_cursor_hooked = 1;
    Class cls = [cv class];
    g_orig_cursor_update = class_replaceMethod(cls, @selector(cursorUpdate:), (IMP)forge_cursor_update_imp, "v@:@");
    g_orig_reset_cursor_rects = class_replaceMethod(cls, @selector(resetCursorRects), (IMP)forge_reset_cursor_rects_imp, "v@:");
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

@interface ForgeLineNumberRuler : NSRulerView
@property (nonatomic, weak) NSTextView *editorView;
@property (nonatomic, strong) NSColor *bgColor;
@property (nonatomic, strong) NSColor *fgColor;
@property (nonatomic, strong) NSColor *activeFgColor;
@property (nonatomic, strong) NSColor *sepColor;
@property (nonatomic, strong) NSFont *rulerFont;
@end

static NSScrollView *g_ed_scroll = nil;
static NSTextView *g_ed_text = nil;
static ForgeEditorDelegate *g_ed_del = nil;
static ForgeLineNumberRuler *g_ed_ruler = nil;
static int32_t g_ed_dirty = 0;
static int32_t g_ed_has_frame = 0;
static double g_ed_lx = 0, g_ed_ly = 0, g_ed_lw = 0, g_ed_lh = 0;
static int32_t g_ed_lvis = -1;
static int32_t g_ed_caret_line = 1;
static int32_t g_ed_caret_col = 1;

@implementation ForgeLineNumberRuler
- (instancetype)initWithScrollView:(NSScrollView *)sv editorView:(NSTextView *)tv {
    self = [super initWithScrollView:sv orientation:NSVerticalRuler];
    if (self) {
        self.editorView = tv;
        self.clientView = tv;
        self.ruleThickness = 46.0;
        self.bgColor = [NSColor colorWithSRGBRed:0.05 green:0.06 blue:0.08 alpha:1.0];
        self.fgColor = [NSColor colorWithSRGBRed:0.35 green:0.38 blue:0.44 alpha:1.0];
        self.activeFgColor = [NSColor colorWithSRGBRed:0.92 green:0.94 blue:0.97 alpha:1.0];
        self.sepColor = [NSColor colorWithSRGBRed:1.0 green:1.0 blue:1.0 alpha:0.08];
        self.rulerFont = [NSFont monospacedDigitSystemFontOfSize:11.0 weight:NSFontWeightRegular];
    }
    return self;
}
- (void)drawHashMarksAndLabelsInRect:(NSRect)rect {
    (void)rect;
    NSRect bounds = self.bounds;
    [self.bgColor setFill];
    NSRectFill(bounds);
    [self.sepColor setFill];
    NSRectFill(NSMakeRect(bounds.size.width - 1.0, 0.0, 1.0, bounds.size.height));
    NSTextView *tv = self.editorView;
    if (!tv || !tv.layoutManager || !tv.textContainer) return;
    NSString *s = tv.string ?: @"";
    NSLayoutManager *lm = tv.layoutManager;
    NSTextContainer *tc = tv.textContainer;
    NSRect visRect = self.scrollView.contentView.bounds;
    NSRange glyphRange = [lm glyphRangeForBoundingRect:visRect inTextContainer:tc];
    NSRange charRange = [lm characterRangeForGlyphRange:glyphRange actualGlyphRange:NULL];
    CGFloat yOff = tv.textContainerInset.height - visRect.origin.y;
    NSUInteger lineNo = 1;
    for (NSUInteger i = 0; i < charRange.location && i < s.length; i++) {
        if ([s characterAtIndex:i] == '\n') lineNo += 1;
    }
    NSDictionary *attrsNormal = @{ NSFontAttributeName: self.rulerFont, NSForegroundColorAttributeName: self.fgColor };
    NSDictionary *attrsActive = @{ NSFontAttributeName: self.rulerFont, NSForegroundColorAttributeName: self.activeFgColor };
    NSUInteger pos = charRange.location;
    NSUInteger endPos = NSMaxRange(charRange);
    if (s.length == 0) {
        NSString *lbl = @"1";
        NSSize sz = [lbl sizeWithAttributes:attrsActive];
        [lbl drawAtPoint:NSMakePoint(bounds.size.width - sz.width - 9.0, tv.textContainerInset.height - visRect.origin.y) withAttributes:attrsActive];
        return;
    }
    while (pos <= endPos && pos <= s.length) {
        NSRange lineRange = [s lineRangeForRange:NSMakeRange(pos < s.length ? pos : s.length, 0)];
        NSUInteger glyphIdx = [lm glyphIndexForCharacterAtIndex:(lineRange.location < s.length ? lineRange.location : s.length - 1)];
        NSRect lRect = [lm lineFragmentRectForGlyphAtIndex:glyphIdx effectiveRange:NULL];
        NSString *lbl = [NSString stringWithFormat:@"%lu", (unsigned long)lineNo];
        NSDictionary *attrs = ((int32_t)lineNo == g_ed_caret_line) ? attrsActive : attrsNormal;
        NSSize sz = [lbl sizeWithAttributes:attrs];
        CGFloat py = lRect.origin.y + yOff + (lRect.size.height - sz.height) * 0.5;
        [lbl drawAtPoint:NSMakePoint(bounds.size.width - sz.width - 9.0, py) withAttributes:attrs];
        if (NSMaxRange(lineRange) <= pos) break;
        pos = NSMaxRange(lineRange);
        lineNo += 1;
        if (pos == s.length) {
            if (s.length > 0 && [s characterAtIndex:s.length - 1] == '\n') {
                NSRect exRect = [lm extraLineFragmentRect];
                if (exRect.size.height > 0) {
                    NSString *elbl = [NSString stringWithFormat:@"%lu", (unsigned long)lineNo];
                    NSDictionary *ea = ((int32_t)lineNo == g_ed_caret_line) ? attrsActive : attrsNormal;
                    NSSize esz = [elbl sizeWithAttributes:ea];
                    CGFloat epy = exRect.origin.y + yOff + (exRect.size.height - esz.height) * 0.5;
                    [elbl drawAtPoint:NSMakePoint(bounds.size.width - esz.width - 9.0, epy) withAttributes:ea];
                }
            }
            break;
        }
    }
}
@end

static NSUInteger forge_utf8_to_utf16_offset(const char *utf8, size_t utf8_len, size_t target_byte) {
    if (target_byte > utf8_len) target_byte = utf8_len;
    NSUInteger u16 = 0;
    size_t i = 0;
    while (i < target_byte) {
        unsigned char c = (unsigned char)utf8[i];
        if (c < 0x80) { i += 1; u16 += 1; }
        else if ((c & 0xE0) == 0xC0) { i += 2; u16 += 1; }
        else if ((c & 0xF0) == 0xE0) { i += 3; u16 += 1; }
        else if ((c & 0xF8) == 0xF0) { i += 4; u16 += 2; }
        else { i += 1; u16 += 1; }
    }
    return u16;
}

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
    if (g_ed_ruler) [g_ed_ruler setNeedsDisplay:YES];
}

@implementation ForgeEditorDelegate
- (void)textDidChange:(NSNotification *)notification {
    (void)notification;
    g_ed_dirty = 1;
    if (g_ed_text) forge_ed_update_caret(g_ed_text);
    if (g_ed_ruler) [g_ed_ruler setNeedsDisplay:YES];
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
    g_ed_ruler = [[ForgeLineNumberRuler alloc] initWithScrollView:sv editorView:tv];
    sv.verticalRulerView = g_ed_ruler;
    sv.hasVerticalRuler = YES;
    sv.rulersVisible = YES;
    [[sv contentView] setPostsBoundsChangedNotifications:YES];
    [[NSNotificationCenter defaultCenter] addObserverForName:NSViewBoundsDidChangeNotification
                                                      object:[sv contentView]
                                                       queue:[NSOperationQueue mainQueue]
                                                  usingBlock:^(NSNotification *n) {
        (void)n;
        if (g_ed_ruler) [g_ed_ruler setNeedsDisplay:YES];
    }];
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

static NSFont *forge_ed_load_geist_mono(CGFloat size) {
    static dispatch_once_t onceToken;
    dispatch_once(&onceToken, ^{
        NSFileManager *fm = [NSFileManager defaultManager];
        NSMutableArray<NSString *> *candidates = [NSMutableArray array];
        NSString *resPath = [[NSBundle mainBundle] resourcePath];
        if (resPath.length > 0) {
            [candidates addObject:[resPath stringByAppendingPathComponent:@"assets/fonts/GeistMono-Regular.ttf"]];
        }
        const char *envDir = getenv("FORGE_ASSET_DIR");
        if (envDir && envDir[0]) {
            NSString *ed = [NSString stringWithUTF8String:envDir];
            if (ed.length > 0) {
                [candidates addObject:[ed stringByAppendingPathComponent:@"assets/fonts/GeistMono-Regular.ttf"]];
            }
        }
        NSString *cwd = [fm currentDirectoryPath];
        if (cwd.length > 0) {
            [candidates addObject:[cwd stringByAppendingPathComponent:@"assets/fonts/GeistMono-Regular.ttf"]];
        }
        for (NSString *path in candidates) {
            if ([fm fileExistsAtPath:path]) {
                NSURL *url = [NSURL fileURLWithPath:path];
                CFErrorRef err = NULL;
                CTFontManagerRegisterFontsForURL((__bridge CFURLRef)url, kCTFontManagerScopeProcess, &err);
                if (err) CFRelease(err);
                break;
            }
        }
    });
    NSFont *f = [NSFont fontWithName:@"GeistMono-Regular" size:size];
    if (!f) {
        f = [NSFont monospacedSystemFontOfSize:size weight:NSFontWeightRegular];
    }
    return f;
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
        NSFont *font = forge_ed_load_geist_mono(fsz);
        g_ed_scroll.backgroundColor = bgCol;
        g_ed_text.backgroundColor = bgCol;
        g_ed_text.textColor = fgCol;
        g_ed_text.insertionPointColor = fgCol;
        g_ed_text.font = font;
        if (g_ed_ruler) {
            g_ed_ruler.bgColor = dark
                ? [NSColor colorWithSRGBRed:0.047 green:0.059 blue:0.078 alpha:1.0]
                : [NSColor colorWithSRGBRed:0.98 green:0.98 blue:0.976 alpha:1.0];
            g_ed_ruler.fgColor = dark
                ? [NSColor colorWithSRGBRed:0.36 green:0.39 blue:0.46 alpha:1.0]
                : [NSColor colorWithSRGBRed:0.55 green:0.55 blue:0.62 alpha:1.0];
            g_ed_ruler.activeFgColor = fgCol;
            g_ed_ruler.sepColor = dark
                ? [NSColor colorWithSRGBRed:1.0 green:1.0 blue:1.0 alpha:0.08]
                : [NSColor colorWithSRGBRed:0.0 green:0.0 blue:0.0 alpha:0.08];
            g_ed_ruler.rulerFont = forge_ed_load_geist_mono(fsz - 1.5 > 9.5 ? fsz - 1.5 : 9.5);
        }
        if (@available(macOS 10.14, *)) {
            g_ed_scroll.appearance = [NSAppearance appearanceNamed:(dark ? NSAppearanceNameDarkAqua : NSAppearanceNameAqua)];
        }
        [g_ed_text setString:text];
        g_ed_dirty = 0;
        g_ed_caret_line = 1;
        g_ed_caret_col = 1;
        if (g_ed_ruler) [g_ed_ruler setNeedsDisplay:YES];
    });
}

void forge_editor_set_spans(const uint8_t *ptr, size_t len) {
    NSString *spansStr = forge_wv_nsstring(ptr, len);
    dispatch_async(dispatch_get_main_queue(), ^{
        if (!g_ed_text || !g_ed_text.textStorage) return;
        NSString *doc = g_ed_text.string ?: @"";
        if (doc.length == 0) return;
        const char *utf8 = [doc UTF8String];
        if (!utf8) return;
        size_t utf8_len = strlen(utf8);
        NSTextStorage *ts = g_ed_text.textStorage;
        NSColor *baseFg = g_ed_text.textColor ?: [NSColor whiteColor];
        [ts beginEditing];
        [ts addAttribute:NSForegroundColorAttributeName value:baseFg range:NSMakeRange(0, doc.length)];
        const char *sp = [spansStr UTF8String];
        if (sp) {
            size_t last_b = 0;
            NSUInteger last_u16 = 0;
            const char *p = sp;
            while (*p) {
                char *end1 = NULL;
                unsigned long b_start = strtoul(p, &end1, 10);
                if (!end1 || *end1 != ',') break;
                char *end2 = NULL;
                unsigned long b_len = strtoul(end1 + 1, &end2, 10);
                if (!end2 || *end2 != ',') break;
                char *end3 = NULL;
                unsigned long rgb = strtoul(end2 + 1, &end3, 10);
                p = end3;
                while (*p && *p != '\n') p++;
                if (*p == '\n') p++;
                if (b_len == 0 || b_start >= utf8_len) continue;
                size_t b_end = b_start + b_len;
                if (b_end > utf8_len) b_end = utf8_len;
                NSUInteger u_start = 0;
                if (b_start >= last_b) {
                    u_start = last_u16 + forge_utf8_to_utf16_offset(utf8 + last_b, utf8_len - last_b, b_start - last_b);
                } else {
                    u_start = forge_utf8_to_utf16_offset(utf8, utf8_len, b_start);
                }
                NSUInteger u_len = forge_utf8_to_utf16_offset(utf8 + b_start, utf8_len - b_start, b_end - b_start);
                last_b = b_end;
                last_u16 = u_start + u_len;
                if (u_start < doc.length && u_len > 0) {
                    if (u_start + u_len > doc.length) u_len = doc.length - u_start;
                    NSColor *col = [NSColor colorWithSRGBRed:((rgb >> 16) & 0xFF) / 255.0
                                                       green:((rgb >> 8) & 0xFF) / 255.0
                                                        blue:(rgb & 0xFF) / 255.0
                                                       alpha:1.0];
                    [ts addAttribute:NSForegroundColorAttributeName value:col range:NSMakeRange(u_start, u_len)];
                }
            }
        }
        [ts endEditing];
    });
}

void forge_editor_select_range(int32_t utf8_start, int32_t utf8_len) {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (!g_ed_text) return;
        NSString *doc = g_ed_text.string ?: @"";
        const char *utf8 = [doc UTF8String];
        if (!utf8) return;
        size_t total = strlen(utf8);
        size_t bs = utf8_start < 0 ? 0 : (size_t)utf8_start;
        size_t bl = utf8_len < 0 ? 0 : (size_t)utf8_len;
        if (bs > total) bs = total;
        if (bs + bl > total) bl = total - bs;
        NSUInteger us = forge_utf8_to_utf16_offset(utf8, total, bs);
        NSUInteger ul = forge_utf8_to_utf16_offset(utf8 + bs, total - bs, bl);
        if (us + ul > doc.length) ul = doc.length > us ? doc.length - us : 0;
        NSRange rng = NSMakeRange(us, ul);
        [g_ed_text setSelectedRange:rng];
        [g_ed_text scrollRangeToVisible:rng];
        forge_ed_update_caret(g_ed_text);
    });
}

int32_t forge_editor_replace_all(const uint8_t *find_ptr, size_t find_len, const uint8_t *repl_ptr, size_t repl_len) {
    NSString *findStr = forge_wv_nsstring(find_ptr, find_len);
    NSString *replStr = forge_wv_nsstring(repl_ptr, repl_len);
    if (findStr.length == 0) return 0;
    __block int32_t count = 0;
    void (^replBlk)(void) = ^{
        if (!g_ed_text) return;
        NSString *doc = g_ed_text.string ?: @"";
        NSMutableString *next = [doc mutableCopy];
        NSUInteger n = [next replaceOccurrencesOfString:findStr withString:replStr options:0 range:NSMakeRange(0, next.length)];
        if (n > 0) {
            NSRange full = NSMakeRange(0, doc.length);
            if ([g_ed_text shouldChangeTextInRange:full replacementString:next]) {
                [g_ed_text replaceCharactersInRange:full withString:next];
                [g_ed_text didChangeText];
                g_ed_dirty = 1;
                count = (int32_t)n;
            }
        }
    };
    if ([NSThread isMainThread]) replBlk();
    else dispatch_sync(dispatch_get_main_queue(), replBlk);
    return count;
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

// ============================================================================
// Native macOS AVAudioPlayer Music Backend (`player_darwin.m` parity)
// True pause/resume preserving playback position, live volume, and delegate auto-advance.
// ============================================================================

@interface ForgeAudioDelegate : NSObject <AVAudioPlayerDelegate>
@end

static AVAudioPlayer *g_audio_player = nil;
static ForgeAudioDelegate *g_audio_del = nil;
static NSString *g_audio_path = nil;
static volatile int32_t g_audio_finished = 0;

@implementation ForgeAudioDelegate
- (void)audioPlayerDidFinishPlaying:(AVAudioPlayer *)player successfully:(BOOL)flag {
    (void)player;
    if (flag) {
        g_audio_finished = 1;
        forge_post_wakeup_event();
    }
}
@end

int32_t forge_macos_audio_play(const uint8_t *ptr, size_t len, double volume) {
    NSString *path = forge_wv_nsstring(ptr, len);
    if (path.length == 0) return 0;
    float vol = (float)(volume < 0.0 ? 0.0 : (volume > 1.0 ? 1.0 : volume));
    __block int32_t ok = 0;
    void (^blk)(void) = ^{
        NSURL *url = [NSURL fileURLWithPath:path];
        NSError *err = nil;
        AVAudioPlayer *p = [[AVAudioPlayer alloc] initWithContentsOfURL:url error:&err];
        if (!p || err) { ok = 0; return; }
        if (!g_audio_del) g_audio_del = [[ForgeAudioDelegate alloc] init];
        if (g_audio_player) { [g_audio_player stop]; }
        p.delegate = g_audio_del;
        p.volume = vol;
        [p prepareToPlay];
        g_audio_finished = 0;
        g_audio_player = p;
        g_audio_path = [path copy];
        ok = [p play] ? 1 : 0;
    };
    if ([NSThread isMainThread]) blk();
    else dispatch_sync(dispatch_get_main_queue(), blk);
    return ok;
}

int32_t forge_macos_audio_toggle_pause(const uint8_t *ptr, size_t len, double volume) {
    NSString *path = forge_wv_nsstring(ptr, len);
    float vol = (float)(volume < 0.0 ? 0.0 : (volume > 1.0 ? 1.0 : volume));
    __block int32_t playing = 0;
    void (^blk)(void) = ^{
        if (g_audio_player && g_audio_path && [g_audio_path isEqualToString:path]) {
            if ([g_audio_player isPlaying]) {
                [g_audio_player pause];
                playing = 0;
            } else {
                g_audio_player.volume = vol;
                g_audio_finished = 0;
                playing = [g_audio_player play] ? 1 : 0;
            }
            return;
        }
        if (path.length == 0) { playing = 0; return; }
        NSURL *url = [NSURL fileURLWithPath:path];
        NSError *err = nil;
        AVAudioPlayer *p = [[AVAudioPlayer alloc] initWithContentsOfURL:url error:&err];
        if (!p || err) { playing = 0; return; }
        if (!g_audio_del) g_audio_del = [[ForgeAudioDelegate alloc] init];
        if (g_audio_player) [g_audio_player stop];
        p.delegate = g_audio_del;
        p.volume = vol;
        [p prepareToPlay];
        g_audio_finished = 0;
        g_audio_player = p;
        g_audio_path = [path copy];
        playing = [p play] ? 1 : 0;
    };
    if ([NSThread isMainThread]) blk();
    else dispatch_sync(dispatch_get_main_queue(), blk);
    return playing;
}

void forge_macos_audio_stop(void) {
    void (^blk)(void) = ^{
        if (g_audio_player) {
            [g_audio_player stop];
            g_audio_player = nil;
            g_audio_path = nil;
        }
        g_audio_finished = 0;
    };
    if ([NSThread isMainThread]) blk();
    else dispatch_sync(dispatch_get_main_queue(), blk);
}

void forge_macos_audio_set_volume(double volume) {
    float vol = (float)(volume < 0.0 ? 0.0 : (volume > 1.0 ? 1.0 : volume));
    dispatch_async(dispatch_get_main_queue(), ^{
        if (g_audio_player) g_audio_player.volume = vol;
    });
}

int32_t forge_macos_audio_is_playing(void) {
    return (g_audio_player && [g_audio_player isPlaying]) ? 1 : 0;
}

int32_t forge_macos_audio_poll_finished(void) {
    if (g_audio_finished) {
        g_audio_finished = 0;
        return 1;
    }
    return 0;
}
