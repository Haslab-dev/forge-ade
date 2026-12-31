// Production Objective-C FFI bridge for embedding native macOS WKWebView inside ForgeADE Blood.
// Takes Blood `[u8]` slices directly as `(const uint8_t *ptr, size_t len)` — zero NUL-termination risk.
// Supports Studio HTML Player (Slides, Motion, 3D WebGL, HTML Art), Deck Viewer, Browser Viewer,
// and PDF Viewer with bidirectional `window.webkit.messageHandlers.forgeStudio` bridge & JS eval.

#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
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
