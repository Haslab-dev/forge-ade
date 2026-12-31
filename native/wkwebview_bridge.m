// Production Objective-C FFI bridge for embedding native macOS WKWebView inside ForgeADE Blood.
// Takes Blood `[u8]` slices directly as `(const uint8_t *ptr, size_t len)` — zero NUL-termination risk.
// Supports Studio HTML Player (Slides, Motion, 3D WebGL, HTML Art), Deck Viewer, Browser Viewer,
// and PDF Viewer with bidirectional `window.webkit.messageHandlers.forgeStudio` bridge & JS eval.

#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>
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
    ForgeWvSlot *s = &g_slots[slot];
    int32_t next_tail = (s->q_tail + 1) % FORGE_WV_MSG_QUEUE;
    if (next_tail != s->q_head) {
        strncpy(s->msg_queue[s->q_tail], utf8, 4095);
        s->msg_queue[s->q_tail][4095] = '\0';
        s->q_tail = next_tail;
    }
}
@end

static NSView *forge_wv_find_content_view(void) {
    NSWindow *win = [[NSApplication sharedApplication] mainWindow];
    if (!win) {
        win = [[NSApplication sharedApplication] keyWindow];
    }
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
    if ([parent isFlipped]) {
        return NSMakeRect(x, y, w, h);
    }
    CGFloat parentH = parent.bounds.size.height;
    CGFloat flippedY = parentH - y - h;
    if (flippedY < 0.0) flippedY = 0.0;
    return NSMakeRect(x, flippedY, w, h);
}

int32_t forge_wkwebview_create(int32_t slot, double x, double y, double w, double h) {
    forge_wv_init_once();
    if (slot < 0 || slot >= FORGE_WV_MAX_SLOTS) return 0;
    if (g_slots[slot].active && g_slots[slot].webview != NULL) {
        return 1;
    }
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
        ok = 1;
    };
    if ([NSThread isMainThread]) {
        createBlock();
    } else {
        dispatch_sync(dispatch_get_main_queue(), createBlock);
    }
    return ok;
}

void forge_wkwebview_set_frame(int32_t slot, double x, double y, double w, double h, int32_t visible) {
    forge_wv_init_once();
    if (slot < 0 || slot >= FORGE_WV_MAX_SLOTS || !g_slots[slot].active || !g_slots[slot].webview) return;
    WKWebView *web = (__bridge WKWebView *)g_slots[slot].webview;
    dispatch_async(dispatch_get_main_queue(), ^{
        NSView *parent = [web superview];
        if (!parent) {
            parent = forge_wv_find_content_view();
            if (parent) [parent addSubview:web positioned:NSWindowAbove relativeTo:nil];
        }
        if (visible && w > 8.0 && h > 8.0) {
            [web setFrame:forge_wv_top_left_to_nsrect(parent, x, y, w, h)];
            [web setHidden:NO];
        } else {
            [web setHidden:YES];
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
    ForgeWvSlot *s = &g_slots[slot];
    if (s->q_head == s->q_tail) return 0;
    const char *msg = s->msg_queue[s->q_head];
    size_t len = strlen(msg);
    if (len >= out_cap) len = out_cap - 1;
    memcpy(out_buf, msg, len);
    out_buf[len] = '\0';
    s->q_head = (s->q_head + 1) % FORGE_WV_MSG_QUEUE;
    return (int32_t)len;
}

void forge_wkwebview_destroy(int32_t slot) {
    forge_wv_init_once();
    if (slot < 0 || slot >= FORGE_WV_MAX_SLOTS || !g_slots[slot].active) return;
    void *wv = g_slots[slot].webview;
    void *hd = g_slots[slot].handler;
    g_slots[slot].webview = NULL;
    g_slots[slot].handler = NULL;
    g_slots[slot].active = 0;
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
// Native macOS Desktop Chrome Bridge (`NSCursor`, `NSOpenPanel`, `NSSavePanel`,
// `NSVisualEffectView` Vibrancy, dynamic Traffic-Light inset, Fullscreen).
// ============================================================================

static int32_t g_last_cursor = -1;
static NSVisualEffectView *g_vibrancy_view = nil;

void forge_macos_set_cursor(int32_t kind) {
    if (kind == g_last_cursor) return;
    g_last_cursor = kind;
    dispatch_async(dispatch_get_main_queue(), ^{
        NSCursor *cur = [NSCursor arrowCursor];
        switch (kind) {
            case 1: cur = [NSCursor pointingHandCursor]; break;
            case 2: cur = [NSCursor IBeamCursor]; break;
            case 3: cur = [NSCursor resizeLeftRightCursor]; break;
            case 4: cur = [NSCursor resizeUpDownCursor]; break;
            case 5: cur = [NSCursor crosshairCursor]; break;
            case 6: cur = [NSCursor openHandCursor]; break;
            case 7: cur = [NSCursor closedHandCursor]; break;
            case 8: cur = [NSCursor operationNotAllowedCursor]; break;
            default: cur = [NSCursor arrowCursor]; break;
        }
        [cur set];
    });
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
            if (maxX > 48.0 && maxX < 140.0) {
                inset = maxX;
            }
        }
    };
    if ([NSThread isMainThread]) {
        measure();
    } else {
        dispatch_sync(dispatch_get_main_queue(), measure);
    }
    return inset;
}

void forge_macos_set_vibrancy(int32_t enabled, double opacity, int32_t dark) {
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
                g_vibrancy_view.state = NSVisualEffectStateActive;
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
            if (g_vibrancy_view) {
                [g_vibrancy_view setHidden:YES];
            }
            [win setOpaque:YES];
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
    if ([NSThread isMainThread]) {
        runPanel();
    } else {
        dispatch_sync(dispatch_get_main_queue(), runPanel);
    }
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
            if (parts.count > 0) {
                [panel setAllowedFileTypes:parts];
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
    if ([NSThread isMainThread]) {
        runPanel();
    } else {
        dispatch_sync(dispatch_get_main_queue(), runPanel);
    }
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
    if ([NSThread isMainThread]) {
        runPanel();
    } else {
        dispatch_sync(dispatch_get_main_queue(), runPanel);
    }
    return written;
}

// Multi-file picker (returns newline-separated paths for composer '+' attach).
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
    if ([NSThread isMainThread]) {
        runPanel();
    } else {
        dispatch_sync(dispatch_get_main_queue(), runPanel);
    }
    return written;
}

// ============================================================================
// Native macOS Drag-and-Drop Receiver (File URLs + PNG/TIFF Images)
// Installs NSDraggingDestination methods safely on the app window's contentView
// without blocking Metal rendering or mouse/wheel input.
// ============================================================================

#define FORGE_DROP_QUEUE_CAP 32
static char g_drop_queue[FORGE_DROP_QUEUE_CAP][2048];
static int32_t g_drop_head = 0;
static int32_t g_drop_tail = 0;
static int32_t g_drop_installed = 0;
static uint64_t g_drop_img_seq = 0;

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
}

static NSDragOperation forge_drop_dragging_entered(id self, SEL _cmd, id<NSDraggingInfo> sender) {
    (void)self; (void)_cmd;
    NSPasteboard *pb = [sender draggingPasteboard];
    if ([pb canReadObjectForClasses:@[[NSURL class]] options:@{NSPasteboardURLReadingFileURLsOnlyKey: @YES}]) {
        return NSDragOperationCopy;
    }
    if ([pb availableTypeFromArray:@[NSPasteboardTypePNG, NSPasteboardTypeTIFF]] != nil) {
        return NSDragOperationCopy;
    }
    return NSDragOperationNone;
}

static BOOL forge_drop_prepare(id self, SEL _cmd, id<NSDraggingInfo> sender) {
    (void)self; (void)_cmd; (void)sender;
    return YES;
}

static BOOL forge_drop_perform(id self, SEL _cmd, id<NSDraggingInfo> sender) {
    (void)self; (void)_cmd;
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
    return handled;
}

static void forge_drop_install_on_class(Class cls) {
    if (!cls) return;
    SEL sEnter = @selector(draggingEntered:);
    SEL sUpdate = @selector(draggingUpdated:);
    SEL sPrep = @selector(prepareForDragOperation:);
    SEL sPerf = @selector(performDragOperation:);
    class_replaceMethod(cls, sEnter, (IMP)forge_drop_dragging_entered, "Q@:@");
    class_replaceMethod(cls, sUpdate, (IMP)forge_drop_dragging_entered, "Q@:@");
    class_replaceMethod(cls, sPrep, (IMP)forge_drop_prepare, "B@:@");
    class_replaceMethod(cls, sPerf, (IMP)forge_drop_perform, "B@:@");
}

void forge_macos_enable_file_drop(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        NSView *cv = forge_wv_find_content_view();
        if (!cv) return;
        NSWindow *win = [cv window];
        if (!g_drop_installed) {
            forge_drop_install_on_class([cv class]);
            if (win) forge_drop_install_on_class([win class]);
            g_drop_installed = 1;
        }
        NSArray<NSPasteboardType> *types = @[NSPasteboardTypeFileURL, NSPasteboardTypePNG, NSPasteboardTypeTIFF];
        [cv registerForDraggedTypes:types];
        if (win) [win registerForDraggedTypes:types];
    });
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
