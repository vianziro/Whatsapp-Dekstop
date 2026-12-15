//go:build darwin

package main

/*
#cgo darwin CFLAGS: -x objective-c
#cgo darwin LDFLAGS: -framework IOKit -framework Cocoa -framework WebKit -framework PDFKit -framework UserNotifications -framework AVFoundation -framework Network

#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <PDFKit/PDFKit.h>
#import <objc/runtime.h>
#import <UserNotifications/UserNotifications.h>
#import <AVFoundation/AVFoundation.h>
#import <Network/Network.h>
#include <dlfcn.h>
#include <IOKit/ps/IOPowerSources.h>
#include <IOKit/ps/IOPSKeys.h>
extern char *deskPanelAction(char *);
typedef void (*DeskShowPanel)(char *(*)(char *), int);
static void showMacPanel(int downloads) {
    static DeskShowPanel show = NULL;
    if (downloads < 0 && !show) return;
    if (!show) {
        NSString *path = [NSBundle.mainBundle.privateFrameworksPath stringByAppendingPathComponent:@"DeskPanel.dylib"];
        void *handle = path ? dlopen(path.fileSystemRepresentation, RTLD_NOW | RTLD_LOCAL) : NULL;
        if (handle) show = (DeskShowPanel)dlsym(handle, "deskShowPanel");
    }
    if (show) show(deskPanelAction, downloads);
    else {
        NSAlert *alert = [[[NSAlert alloc] init] autorelease];
        alert.messageText = @"Mac settings unavailable";
        alert.informativeText = @"Use Control Center or reinstall the complete app bundle.";
        [alert runModal];
    }
}

// ---- Proxy (#84) ----------------------------------------------------------
// Go stores the saved proxy here before a WebView is created or swapped;
// applyProxyToWebView pushes it into that view's website data store. WebKit
// only exposes per-store proxies from macOS 14 (WKWebsiteDataStore
// .proxyConfigurations), so older systems report the feature as unsupported
// and the settings panel hides it. kind: 0 none, 1 SOCKS5, 2 HTTP CONNECT.
static char g_proxyHost[256];
static char g_proxyPort[8];
static int g_proxyKind = 0;

static void whatsappDeskSetProxy(const char* host, const char* port, int kind) {
    g_proxyKind = 0;
    g_proxyHost[0] = 0;
    g_proxyPort[0] = 0;
    if (kind == 0 || host == NULL || port == NULL) return;
    strlcpy(g_proxyHost, host, sizeof(g_proxyHost));
    strlcpy(g_proxyPort, port, sizeof(g_proxyPort));
    g_proxyKind = kind;
}

// The macOS 14 proxy API is reached at RUNTIME (dlsym + KVC) rather than by
// name, so this file compiles against any SDK the build machine has and the
// feature simply reports "unsupported" where the symbols are absent.
typedef id (*wa_nw_proxy_socks_fn)(id endpoint);
typedef id (*wa_nw_proxy_http_fn)(id endpoint, id tlsOptions);

static int whatsappDeskProxySupported(void) {
    if (@available(macOS 14.0, *)) {
        return dlsym(RTLD_DEFAULT, "nw_proxy_config_create_socksv5") != NULL
            && [WKWebsiteDataStore instancesRespondToSelector:NSSelectorFromString(@"setProxyConfigurations:")];
    }
    return 0;
}

// Outcome of the last applyProxyToWebView: 0 no proxy wanted, 1 applied,
// -1 a proxy is saved but could not be installed on the view. The last case
// means WhatsApp connects DIRECTLY, so it must never pass silently: Go logs
// it and the settings panel shows it.
static int g_proxyApplyState = 0;

static int whatsappDeskProxyApplyState(void) { return g_proxyApplyState; }

static void applyProxyToWebView(WKWebView* wv) {
    g_proxyApplyState = 0;
    if (!whatsappDeskProxySupported()) return;
    // Pessimistic until the configuration is actually installed below, so
    // every early return and any exception reads as a failure.
    if (g_proxyKind != 0) g_proxyApplyState = -1;
    @try {
        WKWebsiteDataStore* store = wv.configuration.websiteDataStore;
        if (store == nil) return;
        if (g_proxyKind == 0) {
            [store setValue:@[] forKey:@"proxyConfigurations"];
            return;
        }
        nw_endpoint_t endpoint = nw_endpoint_create_host(g_proxyHost, g_proxyPort);
        if (endpoint == nil) return;
        id config = nil;
        if (g_proxyKind == 1) {
            wa_nw_proxy_socks_fn fn = (wa_nw_proxy_socks_fn)dlsym(RTLD_DEFAULT, "nw_proxy_config_create_socksv5");
            if (fn) config = fn((id)endpoint);
        } else if (g_proxyKind == 2) {
            wa_nw_proxy_http_fn fn = (wa_nw_proxy_http_fn)dlsym(RTLD_DEFAULT, "nw_proxy_config_create_http_connect");
            if (fn) config = fn((id)endpoint, nil);
        }
        // Manual retain/release file: both create functions return +1.
        nw_release((void*)endpoint);
        if (config != nil) {
            [store setValue:@[config] forKey:@"proxyConfigurations"];
            nw_release((void*)config);
            g_proxyApplyState = 1;
        }
    } @catch (NSException* e) {
        NSLog(@"WhatsApp Desk: proxy could not be applied: %@", e);
    }
}
#include <stdlib.h>

// Defined in the vendored WebKit header. Rebuilds the live WebView's browser
// view in place for whichever profile WA_DESK_PROFILE_UUID now names, keeping
// the window, menu bar, tray icon and the NSApplication main loop intact. This
// is what makes an account switch read as an in-page reload rather than an app
// restart. Returns 0 when no live instance is available.
extern int webview_recreate_browser_active(void);

// Defined in idle_recycle_darwin.go (exported from Go). Swaps the browser view
// for a fresh one so an idle reload also gets a fresh page process.
extern int waDeskIdleRecycleBrowser(void);

// Declared early so the memory purge routine below can reach the live WKWebView
// instance (and its real, already-attached website data store) instead of only
// posting a notification that WebKit does not actually observe.
static WKWebView* g_mainWebView = nil;

static const char* mediaPermissionStatus(AVMediaType type) {
    switch ([AVCaptureDevice authorizationStatusForMediaType:type]) {
        case AVAuthorizationStatusAuthorized: return "authorized";
        case AVAuthorizationStatusDenied: return "denied";
        case AVAuthorizationStatusRestricted: return "restricted";
        default: return "not-determined";
    }
}

static const char* cameraPermissionStatus(void) {
    return mediaPermissionStatus(AVMediaTypeVideo);
}

static const char* microphonePermissionStatus(void) {
    return mediaPermissionStatus(AVMediaTypeAudio);
}

static int openMediaPrivacySettings(const char* kind) {
    NSString* section = (kind && strcmp(kind, "microphone") == 0) ?
        @"Privacy_Microphone" : @"Privacy_Camera";
    NSString* raw = [NSString stringWithFormat:
        @"x-apple.systempreferences:com.apple.preference.security?%@", section];
    return [[NSWorkspace sharedWorkspace] openURL:[NSURL URLWithString:raw]] ? 1 : 0;
}

static void configureWebKitMemoryLimits(void) {
    static dispatch_once_t onceToken;
    dispatch_once(&onceToken, ^{
        // Allocate healthy persistent disk & RAM cache so WhatsApp Status/Story videos and chat media buffer smoothly
        NSArray *paths = NSSearchPathForDirectoriesInDomains(NSCachesDirectory, NSUserDomainMask, YES);
        NSString *cachePath = [paths.firstObject stringByAppendingPathComponent:@"com.whatsapp.desk/WebCache"];
        NSURLCache *sharedCache = [[NSURLCache alloc] initWithMemoryCapacity:24 * 1024 * 1024
                                                                diskCapacity:256 * 1024 * 1024
                                                                    diskPath:cachePath];
        [NSURLCache setSharedURLCache:sharedCache];
    });
}

// Disk cache budget. WebKit's NetworkCache (the one WKWebView actually uses)
// grows unbounded on disk; measure it and wipe it when it exceeds the cap.
// 1024 MB of HTTP cache keeps media previews snappy while guaranteeing the cache
// can never balloon unnoticed for months. It bounds the cache only: the session
// store is never counted here and never deleted, because losing it costs the
// user a re-pair rather than a re-download.
static const long long kWhatsAppDeskCacheCapBytes = 1024LL * 1024 * 1024;

// enumeratorAtURL (not enumeratorAtPath): the path-based enumerator's
// nextObject returns NSString paths, and a previous version treated those as
// NSDictionary and called -fileSize on them — an unrecognized selector that
// raised an Objective-C exception on the utility queue and aborted the whole
// app (SIGABRT ~8s after launch whenever a background purge ran). The URL
// enumerator hands out real attribute values instead.
static long long directorySizeBytes(NSString* path) {
    @try {
        NSURL* dirURL = [NSURL fileURLWithPath:path];
        NSDirectoryEnumerator* enumerator = [[NSFileManager defaultManager]
            enumeratorAtURL:dirURL
            includingPropertiesForKeys:@[NSURLFileSizeKey, NSURLIsRegularFileKey]
            options:0
            errorHandler:nil];
        if (!enumerator) return 0;
        long long total = 0;
        for (NSURL* url in enumerator) {
            NSNumber* size = nil;
            if (![url getResourceValue:&size forKey:NSURLFileSizeKey error:nil]) continue;
            if (size) total += [size longLongValue];
        }
        return total;
    } @catch (NSException* e) {
        return 0;
    }
}

// The exact directories the budget measures and the purge deletes. Only HTTP
// caches are listed, and both sides derive from this one function so they can
// never drift apart. Everything else under ~/Library/WebKit/com.whatsapp.desk
// is session material: cookies, localStorage, IndexedDB, and WebKit's own
// service-worker registration. Counting that tree towards a "disk cache" budget
// made the 512 MB cap trip on ordinary session growth, and the purge it
// triggered then deleted a live SQLite database from under a running engine.
static NSArray* whatsappDeskDiskCacheDirs(void) {
    NSMutableArray* dirs = [NSMutableArray array];
    NSString* webkitCaches = [NSHomeDirectory() stringByAppendingPathComponent:
        @"Library/Caches/com.whatsapp.desk/WebKit"];
    [dirs addObject:[webkitCaches stringByAppendingPathComponent:@"NetworkCache"]];
    [dirs addObject:[webkitCaches stringByAppendingPathComponent:@"OfflineWebApplicationCache"]];
    // A named (per-account) data store keeps its own HTTP cache one level down.
    // The previous target looked for it directly under the bundle root, where it
    // has never existed, so that half of every purge was dead code.
    NSString* storeRoot = [NSHomeDirectory() stringByAppendingPathComponent:
        @"Library/WebKit/com.whatsapp.desk/WebsiteDataStore"];
    for (NSString* entry in [[NSFileManager defaultManager] contentsOfDirectoryAtPath:storeRoot error:nil]) {
        [dirs addObject:[[storeRoot stringByAppendingPathComponent:entry]
            stringByAppendingPathComponent:@"NetworkCache"]];
    }
    return dirs;
}

static long long whatsappDeskDiskCacheBytes(void) {
    @autoreleasepool {
        long long total = 0;
        for (NSString* dir in whatsappDeskDiskCacheDirs()) total += directorySizeBytes(dir);
        return total;
    }
}

static long long whatsappDeskDiskCacheBytesSync(void) {
    return whatsappDeskDiskCacheBytes();
}

// Deletes the HTTP caches. Callers MUST run this with no engine alive: these
// directories hold WebKit's open NetworkCache index, and the same tree carries
// the service-worker registration that WebKit rewrites in place. Removing them
// mid-session is exactly the "deleting the live cache dir risks profile
// corruption" case the Windows path already refuses to hit, so this is only
// reached from whatsappDeskPurgeDiskCacheBeforeLaunch.
static void whatsappDeskPurgeDiskCache(void) {
    NSFileManager* fm = [NSFileManager defaultManager];
    for (NSString* dir in whatsappDeskDiskCacheDirs()) {
        [fm removeItemAtPath:dir error:nil];
        [fm createDirectoryAtPath:dir withIntermediateDirectories:YES attributes:nil error:nil];
    }
}

// Startup-only trim, called from Go before the first WebView exists. Returns the
// number of bytes reclaimed so the caller can log it; 0 means "under budget".
static long long whatsappDeskPurgeDiskCacheBeforeLaunch(void) {
    @autoreleasepool {
        long long bytes = whatsappDeskDiskCacheBytes();
        if (bytes <= kWhatsAppDeskCacheCapBytes) return 0;
        whatsappDeskPurgeDiskCache();
        return bytes;
    }
}

// Runs on a background queue: called from purge paths (minimize/close), so a
// slow directory scan must never block the main thread. IMPORTANT: this block
// must not touch g_mainWebView or any live Objective-C object — if the app is
// quitting, the WebView is deallocated on the main thread while this block may
// still run, and messaging the dangling pointer raises an Objective-C
// exception (abort).
//
// It measures and reports only. This used to delete, on every minimize and
// every window close, while the engine still owned the files; the delete now
// happens once, pre-launch, via whatsappDeskPurgeDiskCacheBeforeLaunch.
static void enforceDiskCacheCap(void) {
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_UTILITY, 0), ^{
        @autoreleasepool {
            long long bytes = whatsappDeskDiskCacheBytes();
            if (bytes <= kWhatsAppDeskCacheCapBytes) return;
            NSLog(@"[WhatsApp Desk] disk cache %.0f MB over cap; purge deferred to next launch",
                  (double)bytes / 1024.0 / 1024.0);
        }
    });
}

// Ends the run loop on the main thread. [NSApp terminate:] is the same path the
// Quit menu item takes, so WebKit tears its store down in order instead of the
// process being killed with writes in flight. Note that AppKit exits the
// process before the code following the run loop runs, so the "run loop
// returned" line in runApp is not written on this path.
static void whatsappDeskRequestTerminate(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        [NSApp terminate:nil];
    });
}

static void purgeWebKitMemory(void) {
    @autoreleasepool {
        // Reclaim RAM by purging WebKit's in-memory resource cache only.
        // The on-disk HTTP cache is deliberately kept: it lives on disk, so wiping
        // it frees no meaningful RAM, but it forces WhatsApp Web to re-download its
        // bundles on the next use -- extra CPU and network traffic, plus a slow
        // first paint and chat-list scroll. Disk growth is bounded separately by
        // enforceDiskCacheCap() below. This intentionally excludes
        // cookies/localStorage/IndexedDB, so the logged-in session is never affected.
        if (g_mainWebView) {
            NSSet* memoryCacheTypes = [NSSet setWithObject:WKWebsiteDataTypeMemoryCache];
            WKWebsiteDataStore* store = g_mainWebView.configuration.websiteDataStore;
            [store removeDataOfTypes:memoryCacheTypes modifiedSince:[NSDate distantPast] completionHandler:^{}];
        }
        // Keep the on-disk cache under budget without discarding what is still useful.
        enforceDiskCacheCap();
    }
}

static void triggerNativeMemoryPurge(void) {
    purgeWebKitMemory();
}

// Declared before the delegates that report visibility changes; defined further
// down, once appWebView() exists.
static void idleMemoryReloadWindowVisibilityChanged(void);
static void startIdleMemoryReloadWatcher(void);

@interface WhatsAppWindowDelegate : NSObject <NSWindowDelegate>
@end

@implementation WhatsAppWindowDelegate
- (BOOL)windowShouldClose:(NSWindow *)sender {
    [sender orderOut:nil];
    idleMemoryReloadWindowVisibilityChanged();
    return NO;
}
- (void)windowDidMiniaturize:(NSNotification *)notification {
    idleMemoryReloadWindowVisibilityChanged();
}
- (void)windowDidDeminiaturize:(NSNotification *)notification {
    idleMemoryReloadWindowVisibilityChanged();
}
- (void)windowDidResignKey:(NSNotification *)notification {
    // Keep media playback and streaming buffers intact when switching windows
    idleMemoryReloadWindowVisibilityChanged();
}
- (void)windowDidBecomeKey:(NSNotification *)notification {
    idleMemoryReloadWindowVisibilityChanged();
}
// AppKit posts this whenever the window starts or stops being on screen, which
// is exactly the signal the idle-reload countdown needs.
- (void)windowDidChangeOcclusionState:(NSNotification *)notification {
    idleMemoryReloadWindowVisibilityChanged();
}
@end

@interface WhatsAppAppDelegate : NSObject <NSApplicationDelegate, UNUserNotificationCenterDelegate>
@property (assign) NSWindow *window;
@end

@implementation WhatsAppAppDelegate
// The idle-reload countdown is driven by whether the window is actually on
// screen, but these two make it react the instant the app is backgrounded or
// brought forward instead of waiting for the next timer tick.
- (void)applicationDidResignActive:(NSNotification *)notification {
    idleMemoryReloadWindowVisibilityChanged();
}
- (void)applicationDidBecomeActive:(NSNotification *)notification {
    idleMemoryReloadWindowVisibilityChanged();
}

- (BOOL)applicationShouldHandleReopen:(NSApplication *)sender hasVisibleWindows:(BOOL)flag {
    if (self.window) {
        if (self.window.isMiniaturized) [self.window deminiaturize:nil];
        [self.window makeKeyAndOrderFront:nil];
        [NSApp activateIgnoringOtherApps:YES];
    }
    return YES;
}

- (void)userNotificationCenter:(UNUserNotificationCenter *)center
       willPresentNotification:(UNNotification *)notification
         withCompletionHandler:(void (^)(UNNotificationPresentationOptions options))completionHandler {
    completionHandler(UNNotificationPresentationOptionBanner | UNNotificationPresentationOptionSound);
}

- (void)userNotificationCenter:(UNUserNotificationCenter *)center
 didReceiveNotificationResponse:(UNNotificationResponse *)response
          withCompletionHandler:(void (^)(void))completionHandler {
    if (self.window) {
        if (self.window.isMiniaturized) [self.window deminiaturize:nil];
        [self.window makeKeyAndOrderFront:nil];
        [NSApp activateIgnoringOtherApps:YES];
    }
    NSString *token = response.notification.request.content.userInfo[@"deskToken"];
    if (token.length && token.length <= 64 &&
        [token rangeOfCharacterFromSet:[[NSCharacterSet decimalDigitCharacterSet] invertedSet]].location == NSNotFound) {
        NSString *script = [NSString stringWithFormat:@"window.waActivateNotice && window.waActivateNotice('%@')", token];
        [g_mainWebView evaluateJavaScript:script completionHandler:nil];
    }
    completionHandler();
}
@end

static BOOL nativeMacNotificationsAvailable(void) {
    NSBundle *bundle = [NSBundle mainBundle];
    // `go run .` executes from a temporary path instead of an app bundle.
    // UserNotifications requires a real bundle identifier and otherwise
    // raises an uncaught exception when currentNotificationCenter is queried.
    return bundle.bundleURL != nil && bundle.bundleIdentifier.length > 0;
}

static void postNativeMacNotification(const char* titleStr, const char* bodyStr, int muted, const char* token) {
    @autoreleasepool {
        if (!nativeMacNotificationsAvailable()) return;
        UNMutableNotificationContent *content = [[UNMutableNotificationContent alloc] init];
        if (titleStr && strlen(titleStr) > 0) {
            content.title = [NSString stringWithUTF8String:titleStr];
        } else {
            content.title = @"WhatsApp Desk";
        }
        if (bodyStr && strlen(bodyStr) > 0) {
            content.body = [NSString stringWithUTF8String:bodyStr];
        }
        if (token && *token) content.userInfo = @{@"deskToken": [NSString stringWithUTF8String:token]};
        if (!muted) content.sound = [UNNotificationSound defaultSound];
        UNNotificationRequest *request = [UNNotificationRequest requestWithIdentifier:[[NSUUID UUID] UUIDString]
                                                                                content:content
                                                                                trigger:nil];
        [[UNUserNotificationCenter currentNotificationCenter] addNotificationRequest:request withCompletionHandler:^(NSError *error) {
            if (error) NSLog(@"WhatsApp Desk notification error: %ld", (long)error.code);
        }];
        [content release];
    }
}

static void refreshNotificationPermission(void) {
    if (!nativeMacNotificationsAvailable()) return;
    WKWebView *requestingView = g_mainWebView;
    [[UNUserNotificationCenter currentNotificationCenter] getNotificationSettingsWithCompletionHandler:^(UNNotificationSettings *settings) {
        NSString *status = @"Not requested";
        if (settings.authorizationStatus == UNAuthorizationStatusDenied) status = @"Blocked in System Settings";
        else if (settings.authorizationStatus == UNAuthorizationStatusAuthorized)
            status = settings.alertStyle == UNAlertStyleNone ? @"Banners off in System Settings" : @"Allowed";
        else if (settings.authorizationStatus == UNAuthorizationStatusProvisional) status = @"Delivered quietly";
        dispatch_async(dispatch_get_main_queue(), ^{
            NSString *script = [NSString stringWithFormat:@"window.waNotificationStatus && window.waNotificationStatus('%@')", status];
            if (requestingView == g_mainWebView) [requestingView evaluateJavaScript:script completionHandler:nil];
        });
    }];
}

static void requestNativeMacNotificationAuthorization(void) {
    if (!nativeMacNotificationsAvailable()) return;
    [[UNUserNotificationCenter currentNotificationCenter]
        requestAuthorizationWithOptions:(UNAuthorizationOptionAlert | UNAuthorizationOptionSound | UNAuthorizationOptionBadge)
                      completionHandler:^(BOOL granted, NSError *error) {
                          (void)granted;
                          (void)error;
                      }];
}

@interface WhatsAppUIDelegate : NSObject <WKUIDelegate>
@end

@implementation WhatsAppUIDelegate
// Without this, WKWebView silently cancels every <input type="file"> — the
// WhatsApp Web attach menu (Document, Photos & videos) closes with no dialog.
- (void)webView:(WKWebView *)webView runOpenPanelWithParameters:(WKOpenPanelParameters *)parameters initiatedByFrame:(WKFrameInfo *)frame completionHandler:(void (^)(NSArray<NSURL *> *URLs))completionHandler {
    NSOpenPanel* panel = [NSOpenPanel openPanel];
    panel.canChooseFiles = YES;
    panel.canChooseDirectories = NO;
    panel.allowsMultipleSelection = parameters.allowsMultipleSelection;
    if ([panel runModal] == NSModalResponseOK) {
        completionHandler(panel.URLs);
    } else {
        completionHandler(nil);
    }
}
- (void)webView:(WKWebView *)webView requestMediaCapturePermissionForOrigin:(WKSecurityOrigin *)origin initiatedByFrame:(WKFrameInfo *)frame type:(WKMediaCaptureType)type decisionHandler:(void (^)(WKPermissionDecision decision))decisionHandler {
    NSString *host = origin.host.lowercaseString;
    BOOL isWhatsAppOrigin = [origin.protocol.lowercaseString isEqualToString:@"https"] &&
        ([host isEqualToString:@"whatsapp.com"] || [host hasSuffix:@".whatsapp.com"]);
    decisionHandler(isWhatsAppOrigin ? WKPermissionDecisionGrant : WKPermissionDecisionDeny);
}
- (WKWebView *)webView:(WKWebView *)webView createWebViewWithConfiguration:(WKWebViewConfiguration *)configuration forNavigationAction:(WKNavigationAction *)navigationAction windowFeatures:(WKWindowFeatures *)windowFeatures {
    if (!navigationAction.targetFrame.isMainFrame) {
        NSURL *url = navigationAction.request.URL;
        if (url) {
            NSString *scheme = [[url scheme] lowercaseString];
            if (![scheme isEqualToString:@"blob"] && ![scheme isEqualToString:@"data"] && ![[url host] containsString:@"whatsapp."]) {
                [[NSWorkspace sharedWorkspace] openURL:url];
            }
        }
    }
    return nil;
}
@end

static WhatsAppAppDelegate* g_appDelegate = nil;
static WhatsAppWindowDelegate* g_windowDelegate = nil;
static WhatsAppUIDelegate* g_uiDelegate = nil;
static NSWindow* g_pdfPreviewWindow = nil;
static id g_pdfPreviewDelegate = nil;
static NSWindow* g_mainWindow = nil;

static WKWebView* findWKWebView(NSView* view);

// One delegate per view. Pending retries expire on navigation or account change.
@interface DeskRecovery : NSObject <WKNavigationDelegate>
@property(nonatomic) NSUInteger generation;
@property(nonatomic) NSUInteger failures;
@property(nonatomic) NSTimeInterval lastCrash;
@end
@implementation DeskRecovery
- (void)webView:(WKWebView*)view didStartProvisionalNavigation:(WKNavigation*)navigation {
    self.generation++;
}
- (void)webView:(WKWebView*)view didFinishNavigation:(WKNavigation*)navigation {
    self.generation++;
    self.failures = 0;
}
- (void)webView:(WKWebView*)view didFailProvisionalNavigation:(WKNavigation*)navigation withError:(NSError*)error {
    if (view != g_mainWebView || view.URL || ![error.domain isEqualToString:NSURLErrorDomain]) return;
    if (error.code != NSURLErrorNotConnectedToInternet && error.code != NSURLErrorTimedOut &&
        error.code != NSURLErrorCannotFindHost && error.code != NSURLErrorNetworkConnectionLost) return;
    if (self.failures >= 5) return;
    NSUInteger generation = ++self.generation;
    NSUInteger delay = 2 << self.failures++;
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, delay * NSEC_PER_SEC), dispatch_get_main_queue(), ^{
        if (view == g_mainWebView && generation == self.generation && !view.loading && !view.URL)
            [view loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:@"https://web.whatsapp.com/"]]];
    });
}
- (void)webViewWebContentProcessDidTerminate:(WKWebView*)view {
    NSTimeInterval now = NSProcessInfo.processInfo.systemUptime;
    if (view != g_mainWebView || (self.lastCrash && now - self.lastCrash < 60)) return;
    self.lastCrash = now;
    self.generation++;
    NSLog(@"WhatsApp Desk: recovering terminated renderer");
    [view reload];
}
@end

static void setWKWebViewUserAgentAndMedia(void* nsWindowPtr, const char* uaStr) {
    @autoreleasepool {
        configureWebKitMemoryLimits();
        NSWindow* win = (__bridge NSWindow*)nsWindowPtr;
        g_mainWindow = win;
        // Begins the off-screen memory-reload countdown; see the comment above
        // startIdleMemoryReloadWatcher.
        startIdleMemoryReloadWatcher();
        NSView* contentView = [win contentView];
        WKWebView* wv = [contentView isKindOfClass:[WKWebView class]] ? (WKWebView*)contentView : findWKWebView(contentView);
        if (wv) {
            g_mainWebView = wv;
            // Before the first navigation of this (possibly brand-new, after an
            // account swap) view, so WhatsApp's connections use the proxy.
            if (!wv.navigationDelegate) {
                DeskRecovery *recovery = [[DeskRecovery alloc] init];
                objc_setAssociatedObject(wv, @selector(webViewWebContentProcessDidTerminate:), recovery, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
                wv.navigationDelegate = recovery;
                [recovery release];
            }
            applyProxyToWebView(wv);
            [wv setAutoresizingMask:(NSViewWidthSizable | NSViewHeightSizable)];
            NSString* ua = [NSString stringWithUTF8String:uaStr];
            [wv setCustomUserAgent:ua];

            // Enable GPU-accelerated drawing & asynchronous layer rendering for smooth scrolling
            [wv setWantsLayer:YES];
            if (wv.layer) {
                [wv.layer setDrawsAsynchronously:YES];
                [wv.layer setOpaque:YES];
            }

            // Enable seamless inline video & audio playback for Status/Stories and media
            @try {
                [wv.configuration setMediaTypesRequiringUserActionForPlayback:WKAudiovisualMediaTypeNone];
                [wv.configuration setValue:@(WKAudiovisualMediaTypeNone) forKey:@"mediaTypesRequiringUserActionForPlayback"];
                [wv.configuration setValue:@YES forKey:@"allowsInlineMediaPlayback"];
                [wv.configuration setAllowsAirPlayForMediaPlayback:YES];
            } @catch (NSException *e) {}

            // Memory and Performance Optimizations
            @try {
                WKPreferences* prefs = [wv.configuration preferences];
                [prefs setValue:@YES forKey:@"webGLEnabled"];
                // developerExtrasEnabled is intentionally left off in production: it keeps
                // Web Inspector instrumentation resident in the WebContent process for the
                // lifetime of the app, adding avoidable CPU/RAM overhead with no user benefit.

                // Disable pageCache & backForwardCache to prevent WebKit from retaining old page trees
                [prefs setValue:@NO forKey:@"backForwardCacheEnabled"];
                [prefs setValue:@NO forKey:@"pageCacheEnabled"];
            } @catch (NSException *exception) {}

            g_uiDelegate = [[WhatsAppUIDelegate alloc] init];
            [wv setUIDelegate:g_uiDelegate];
        }
    }
}

static void configureWindowBehavior(void* nsWindowPtr) {
    @autoreleasepool {
        NSWindow* win = (__bridge NSWindow*)nsWindowPtr;
        g_mainWindow = win;
        NSView* cv = [win contentView];
        WKWebView* wv = [cv isKindOfClass:[WKWebView class]] ? (WKWebView*)cv : findWKWebView(cv);
        if (wv) {
            g_mainWebView = wv;
        }

        // Ensure window is fully resizable, minimizable, and supports fullscreen
        NSWindowStyleMask mask = [win styleMask];
        mask |= (NSWindowStyleMaskResizable | NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable);
        [win setStyleMask:mask];

        [win setCollectionBehavior:(NSWindowCollectionBehaviorFullScreenPrimary | NSWindowCollectionBehaviorDefault)];
        // Minimum bounds: allow shrinking down dynamically to compact window
        [win setMinSize:NSMakeSize(450, 320)];
        [win setContentMinSize:NSMakeSize(450, 320)];
        [win setMaxSize:NSMakeSize(FLT_MAX, FLT_MAX)];
        [win setContentMaxSize:NSMakeSize(FLT_MAX, FLT_MAX)];

        win.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
        win.titlebarAppearsTransparent = YES;

        NSView* contentView = [win contentView];
        if (contentView) {
            [contentView setAutoresizingMask:(NSViewWidthSizable | NSViewHeightSizable)];
        }

        g_windowDelegate = [[WhatsAppWindowDelegate alloc] init];
        [win setDelegate:g_windowDelegate];

        g_appDelegate = [[WhatsAppAppDelegate alloc] init];
        g_appDelegate.window = win;
        [NSApp setDelegate:g_appDelegate];
        if (nativeMacNotificationsAvailable()) {
            UNUserNotificationCenter *notificationCenter = [UNUserNotificationCenter currentNotificationCenter];
            notificationCenter.delegate = g_appDelegate;
            requestNativeMacNotificationAuthorization();
        }
    }
}

static BOOL g_isAlwaysOnTop = NO;

static BOOL toggleAlwaysOnTop(void* nsWindowPtr) {
    @autoreleasepool {
        NSWindow* win = (__bridge NSWindow*)nsWindowPtr;
        g_isAlwaysOnTop = !g_isAlwaysOnTop;
        if (g_isAlwaysOnTop) {
            [win setLevel:NSFloatingWindowLevel];
        } else {
            [win setLevel:NSNormalWindowLevel];
        }
        return g_isAlwaysOnTop;
    }
}

static void setDockBadge(const char* labelStr) {
    @autoreleasepool {
        NSString* label = (labelStr && strlen(labelStr) > 0) ? [NSString stringWithUTF8String:labelStr] : nil;
        [[NSApp dockTile] setBadgeLabel:label];
    }
}

static void getWindowFrame(void* nsWindowPtr, double* x, double* y, double* w, double* h) {
    @autoreleasepool {
        NSWindow* win = (__bridge NSWindow*)nsWindowPtr;
        NSRect frame = [win frame];
        *x = (double)frame.origin.x;
        *y = (double)frame.origin.y;
        *w = (double)frame.size.width;
        *h = (double)frame.size.height;
    }
}

// Per-monitor window placement. macOS display IDs are stable across sessions,
// so each monitor remembers its own frame. The returned static buffer is
// valid only until the next call and must be used on the main thread.
static char g_screenIDBuf[32];

static const char* currentScreenIdentifier(void) {
    @autoreleasepool {
        NSScreen* screen = [NSScreen mainScreen];
        NSNumber* id = screen ? [screen deviceDescription][@"NSScreenNumber"] : nil;
        snprintf(g_screenIDBuf, sizeof(g_screenIDBuf), "%llu", id.unsignedLongLongValue);
        return g_screenIDBuf;
    }
}

static const char* windowScreenIdentifier(void* nsWindowPtr) {
    @autoreleasepool {
        NSWindow* win = (__bridge NSWindow*)nsWindowPtr;
        NSScreen* screen = nil;
        if (win) {
            NSRect frame = [win frame];
            NSPoint probe = NSMakePoint(frame.origin.x + 10, frame.origin.y + 10);
            for (NSScreen* s in [NSScreen screens]) {
                if (NSPointInRect(probe, [s frame])) { screen = s; break; }
            }
        }
        if (!screen) screen = [NSScreen mainScreen];
        NSNumber* id = screen ? [screen deviceDescription][@"NSScreenNumber"] : nil;
        snprintf(g_screenIDBuf, sizeof(g_screenIDBuf), "%llu", id.unsignedLongLongValue);
        return g_screenIDBuf;
    }
}

// A saved frame is restored only when a meaningful part of it still lies on a
// connected screen; otherwise the window would open invisible after a monitor
// was unplugged. Returns 1/0 as int: BOOL is bool on arm64 but signed char on
// x86_64, and cgo needs one Go type for the universal binary.
static int frameIntersectsAnyScreenInt(double x, double y, double w, double h) {
    @autoreleasepool {
        NSRect test = NSMakeRect(x, y, w, h);
        for (NSScreen* s in [NSScreen screens]) {
            NSRect inter = NSIntersectionRect(test, [s visibleFrame]);
            if (inter.size.width > 60 && inter.size.height > 40) return 1;
        }
        return 0;
    }
}

static void setWindowFrame(void* nsWindowPtr, double x, double y, double w, double h) {
    @autoreleasepool {
        NSWindow* win = (__bridge NSWindow*)nsWindowPtr;
        NSRect rect = NSMakeRect((CGFloat)x, (CGFloat)y, (CGFloat)w, (CGFloat)h);
        [win setFrame:rect display:YES animate:NO];
    }
}

static WKWebView* findWKWebView(NSView* view) {
    if (!view) return nil;
    if ([view isKindOfClass:[WKWebView class]]) {
        return (WKWebView*)view;
    }
    for (NSView* subview in [view subviews]) {
        WKWebView* found = findWKWebView(subview);
        if (found) return found;
    }
    return nil;
}

// Menu commands may run while the menu bar owns focus, so keyWindow/mainWindow
// can temporarily be nil. Keep the configured application window as the source
// of truth and only use AppKit's active-window lookup as a fallback.
static NSWindow* appWindow(void) {
    if (g_mainWindow) {
        return g_mainWindow;
    }
    if (g_appDelegate && g_appDelegate.window) {
        return g_appDelegate.window;
    }
    for (NSWindow* w in [NSApp windows]) {
        if (![w isKindOfClass:[NSPanel class]] && [w canBecomeKeyWindow]) {
            return w;
        }
    }
    return [NSApp keyWindow] ?: [NSApp mainWindow];
}

static WKWebView* appWebView(void) {
    if (g_mainWebView) {
        return g_mainWebView;
    }
    NSWindow* win = appWindow();
    if (!win) return nil;
    NSView* cv = [win contentView];
    WKWebView* wv = [cv isKindOfClass:[WKWebView class]] ? (WKWebView*)cv : findWKWebView(cv);
    if (wv) g_mainWebView = wv;
    return wv;
}

static void showAppWindow(void) {
    NSWindow* win = appWindow();
    if (win) {
        if ([win isMiniaturized]) {
            [win deminiaturize:nil];
        }
        [win makeKeyAndOrderFront:nil];
        [win setIsVisible:YES];
    }
    [NSApp activateIgnoringOtherApps:YES];
}

static int onBattery(void) {
    CFTypeRef info = IOPSCopyPowerSourcesInfo();
    if (!info) return 0;
    CFStringRef source = IOPSGetProvidingPowerSourceType(info);
    int battery = source && CFEqual(source, CFSTR(kIOPSBatteryPowerValue));
    CFRelease(info);
    return battery;
}
static void notifyVisualMode(void *context) {
    dispatch_async(dispatch_get_main_queue(), ^{
        [appWebView() evaluateJavaScript:@"window.dispatchEvent(new Event('wa-power-change')); void 0" completionHandler:nil];
    });
}
static void watchPower(void) {
    static dispatch_once_t once;
    dispatch_once(&once, ^{
        CFRunLoopSourceRef source = IOPSNotificationCreateRunLoopSource(notifyVisualMode, NULL);
        if (source) {
            CFRunLoopAddSource(CFRunLoopGetMain(), source, kCFRunLoopCommonModes);
            CFRelease(source);
        }
    });
}

static void evaluateAppJavaScript(NSString* script) {
    dispatch_async(dispatch_get_main_queue(), ^{
        showAppWindow();
        WKWebView* wv = appWebView();
        if (wv) {
            NSString* wrapped = [NSString stringWithFormat:@"(function(){ try { %@ } catch(e){ console.error(e); } })(); void 0;", script];
            [wv evaluateJavaScript:wrapped completionHandler:^(id result, NSError *error) {
                if (error) {
                    NSLog(@"[WhatsApp Desk] JS evaluation error: %@ for script: %@", error, script);
                }
            }];
        } else {
            NSLog(@"[WhatsApp Desk] Error: WKWebView not found for script: %@", script);
        }
    });
}

// ---------------------------------------------------------------------------
// Idle memory reload
//
// Measured 2026-09-30: the WebContent renderer holds ~2 GB on a long-lived
// session (WebKit malloc 1.35 GB + JS VM Gigacage 358 MB + IOSurface 86 MB),
// because it keeps every media item the page has decoded alive. Purging the
// memory cache reclaims only ~6% of that -- the rest is live page data WebKit
// is not allowed to drop. A page load is the only thing that returns it, since
// the old JS context, its typed arrays and the decoded images all go away
// together.
//
// The reload is therefore gated so it can only happen while nobody is looking:
//   * the window must be off screen for kIdleReloadAfterSeconds, so an alt-tab
//     never triggers it;
//   * at most one reload per kIdleReloadCooldownSeconds;
//   * the page gets the final say through window.waIdleReloadAllowed(), which
//     knows about in-flight uploads and open previews;
//   * and the whole feature is switchable in Settings.
// ---------------------------------------------------------------------------

static const NSTimeInterval kIdleReloadAfterSeconds = 15 * 60;
static const NSTimeInterval kIdleReloadCooldownSeconds = 30 * 60;
static const NSTimeInterval kIdleReloadTickSeconds = 60;

// Effective off-screen delay. Zero means "use kIdleReloadAfterSeconds"; it is
// only ever set by the WA_IDLE_RELOAD_SECONDS support override, so the whole
// path (occlusion -> page gate -> reload) can be exercised without waiting a
// quarter of an hour. The default is a const rather than a #define, so this has
// to be a runtime value rather than an initialiser.
static NSTimeInterval g_idleReloadAfterSeconds = 0;

static dispatch_source_t g_idleReloadTimer = nil;
static NSTimeInterval g_idleReloadHiddenSince = 0;
static NSTimeInterval g_idleReloadLastAt = 0;
// Mirrors the IdleMemoryReload setting. C cannot call back into Go, so Go
// pushes the value here whenever it loads or changes it.
static BOOL g_idleReloadEnabled = NO;
static BOOL g_performanceMode = NO;
static dispatch_source_t g_pressureWatcher;

static BOOL idleReloadWindowIsHidden(void);
static void watchMemoryPressure(void) {
    if (g_pressureWatcher) return;
    g_pressureWatcher = dispatch_source_create(DISPATCH_SOURCE_TYPE_MEMORYPRESSURE, 0,
        DISPATCH_MEMORYPRESSURE_WARN | DISPATCH_MEMORYPRESSURE_CRITICAL, dispatch_get_main_queue());
    if (!g_pressureWatcher) return;
    dispatch_source_set_event_handler(g_pressureWatcher, ^{
        unsigned long pressure = dispatch_source_get_data(g_pressureWatcher);
        if (pressure & DISPATCH_MEMORYPRESSURE_CRITICAL ||
            (!g_performanceMode && idleReloadWindowIsHidden())) purgeWebKitMemory();
    });
    dispatch_resume(g_pressureWatcher);
}

static void setIdleReloadEnabled(int on) {
    if (![NSThread isMainThread]) {
        dispatch_async(dispatch_get_main_queue(), ^{ setIdleReloadEnabled(on); });
        return;
    }
    g_performanceMode = on < 0;
    g_idleReloadEnabled = on > 0;
    watchMemoryPressure();
    if (!g_idleReloadEnabled) {
        g_idleReloadHiddenSince = 0;
        g_idleReloadLastAt = 0;
    }
}

// The page's own gate reads document.hidden, which WebKit derives from whether
// the window is actually out of sight, so this check has to mean the same
// thing. "Off screen" is: minimised, hidden, or fully covered by another
// window. Merely being *inactive* -- another app has focus but this window is
// still on screen -- does not count: the user can see it, and reloading there
// would blank a page in front of them.
//
// An earlier revision treated !NSApp.isActive as hidden. That was wrong, and
// the disagreement it created is what made the reload never fire: the native
// side called the window hidden, the page reported document.hidden == false,
// and the gate refused every time. Measured 2026-10-04 with the page's refusal
// reason logged: 81 s after another app took focus, the reason was still "the
// window is not hidden" while the native check had already declared it hidden.
static BOOL idleReloadWindowIsHidden(void) {
    NSWindow* win = g_mainWindow;
    if (!win) return YES;
    if ([win isMiniaturized]) return YES;
    if (![win isVisible]) return YES;
    return ([win occlusionState] & NSWindowOcclusionStateVisible) == 0;
}

// The reload is silent by design, so "did it fire, and if not why" has to stay
// answerable afterwards. NSLog only reaches the unified log, which is awkward to
// collect from a user's machine, so these events are also appended next to the
// profile. They are rare -- at most a few lines per hidden period.
static void logIdleReloadEvent(NSString* message) {
    @autoreleasepool {
        NSString* dir = [NSHomeDirectory() stringByAppendingPathComponent:@"Library/Application Support/WhatsAppDesk"];
        [[NSFileManager defaultManager] createDirectoryAtPath:dir withIntermediateDirectories:YES attributes:nil error:nil];
        NSString* path = [dir stringByAppendingPathComponent:@"wa_idle_reload.log"];
        NSDateFormatter* formatter = [[[NSDateFormatter alloc] init] autorelease];
        [formatter setDateFormat:@"yyyy-MM-dd HH:mm:ss"];
        NSString* line = [NSString stringWithFormat:@"[%@] %@\n", [formatter stringFromDate:[NSDate date]], message];
        NSData* data = [line dataUsingEncoding:NSUTF8StringEncoding];
        NSFileHandle* handle = [NSFileHandle fileHandleForWritingAtPath:path];
        if (!handle) {
            [data writeToFile:path atomically:YES];
            return;
        }
        @try {
            [handle seekToEndOfFile];
            [handle writeData:data];
        } @catch (NSException* e) {}
        [handle closeFile];
    }
}

// A page refusal is worth recording once per hidden period, not once per tick.
static BOOL g_idleReloadRefusalLogged = NO;

// Covering a window may justify cache trimming under pressure, never recycling.
static BOOL idleReloadEligible(void) {
    return g_idleReloadEnabled && g_mainWindow && idleReloadWindowIsHidden() &&
        (g_mainWindow.isMiniaturized || !g_mainWindow.visible || NSApp.hidden);
}

static void idleMemoryReloadWindowVisibilityChanged(void) {
    if (idleReloadEligible()) {
        if (g_idleReloadHiddenSince == 0) {
            g_idleReloadHiddenSince = [NSDate timeIntervalSinceReferenceDate];
        }
        return;
    }
    g_idleReloadHiddenSince = 0;
    g_idleReloadRefusalLogged = NO;
}

static void idleMemoryReloadTick(void) {
    if (!g_idleReloadEnabled) return;
    if (!idleReloadEligible()) {
        g_idleReloadHiddenSince = 0;
        g_idleReloadRefusalLogged = NO;
        return;
    }
    NSTimeInterval now = [NSDate timeIntervalSinceReferenceDate];
    if (g_idleReloadHiddenSince == 0) {
        g_idleReloadHiddenSince = now;
        return;
    }
    NSTimeInterval delay = g_idleReloadAfterSeconds > 0 ? g_idleReloadAfterSeconds : kIdleReloadAfterSeconds;
    if (now - g_idleReloadHiddenSince < delay) return;
    if (g_idleReloadLastAt != 0 && now - g_idleReloadLastAt < kIdleReloadCooldownSeconds) return;

    WKWebView* wv = appWebView();
    if (!wv) return;
    // Ask before acting. Reloading through an upload or an open document
    // preview would throw the user's work away, and only the page can tell.
    //
    // The page answers with "" when a reload is safe and a short reason when it
    // is not, rather than a bare boolean: "the page refused" is true of a dozen
    // different situations, and a report that the memory never came back cannot
    // be acted on without knowing which one tripped.
    [wv evaluateJavaScript:@"(function(){ try { if (typeof window.waIdleReloadRefusalReason === 'function') return String(window.waIdleReloadRefusalReason() || ''); return (typeof window.waIdleReloadAllowed === 'function' && window.waIdleReloadAllowed()) ? '' : 'the page has no idle-reload gate'; } catch (e) { return 'the page gate threw: ' + e; } })()"
         completionHandler:^(id result, NSError *error) {
        if (!error && ![result isKindOfClass:[NSString class]]) return;
        NSString* refusal = error ? error.localizedDescription : [result description];
        if (refusal && [refusal length] > 0) {
            if (!g_idleReloadRefusalLogged) {
                g_idleReloadRefusalLogged = YES;
                logIdleReloadEvent([NSString stringWithFormat:@"due, but not reloading: %@", refusal]);
            }
            return;
        }
        // The user may have come back while the question was in flight.
        if (!idleReloadEligible()) return;
        g_idleReloadLastAt = [NSDate timeIntervalSinceReferenceDate];
        NSTimeInterval hiddenFor = (g_idleReloadLastAt - g_idleReloadHiddenSince) / 60.0;
        // Next main-queue turn, not inline: this handler belongs to the very
        // view the swap is about to retire.
        dispatch_async(dispatch_get_main_queue(), ^{
            if (!g_idleReloadEnabled || !idleReloadEligible() || wv != appWebView() ||
                !g_idleReloadHiddenSince || [NSDate timeIntervalSinceReferenceDate] - g_idleReloadHiddenSince < delay) return;
            if (waDeskIdleRecycleBrowser()) {
                NSLog(@"[WhatsApp Desk] idle memory reload: page process recycled after %.0f min off screen", hiddenFor);
                logIdleReloadEvent([NSString stringWithFormat:@"recycling the page process after %.0f min hidden", hiddenFor]);
                return;
            }
            // A rejected swap can mean the account changed while the page gate ran.
            logIdleReloadEvent(@"recycle skipped: browser or profile unavailable");
        });
    }];
}

static void startIdleMemoryReloadWatcher(void) {
    if (g_idleReloadTimer) return;
    // Support/test override, in seconds. Rejected unless it is a sane positive
    // value, so a stray environment variable cannot turn the feature into a
    // reload loop.
    //
    // Two spellings, because the environment one does not reach a Finder
    // launch: macOS does not hand a double-clicked bundle the shell's
    // environment, which is the same reason debugEnabled() reads a file. The
    // file form is what a user can actually be asked for when a report needs
    // the countdown shortened; the variable form stays for a direct run.
    long overrideSeconds = 0;
    const char* override = getenv("WA_IDLE_RELOAD_SECONDS");
    if (override) {
        overrideSeconds = strtol(override, NULL, 10);
    } else {
        NSString* file = [NSHomeDirectory() stringByAppendingPathComponent:
            @"Library/Application Support/WhatsAppDesk/idle_reload_seconds"];
        NSString* contents = [NSString stringWithContentsOfFile:file
                                                       encoding:NSUTF8StringEncoding
                                                          error:nil];
        if (contents) {
            overrideSeconds = strtol([contents UTF8String], NULL, 10);
        }
    }
    if (overrideSeconds > 0 && overrideSeconds <= 24 * 60 * 60) {
        g_idleReloadAfterSeconds = (NSTimeInterval)overrideSeconds;
        NSLog(@"[WhatsApp Desk] idle memory reload: off-screen delay overridden to %lds", overrideSeconds);
        logIdleReloadEvent([NSString stringWithFormat:@"off-screen delay overridden to %lds", overrideSeconds]);
    }
    dispatch_source_t timer = dispatch_source_create(DISPATCH_SOURCE_TYPE_TIMER, 0, 0, dispatch_get_main_queue());
    if (!timer) return;
    dispatch_source_set_timer(timer,
                              dispatch_time(DISPATCH_TIME_NOW, (int64_t)(kIdleReloadTickSeconds * NSEC_PER_SEC)),
                              (uint64_t)(kIdleReloadTickSeconds * NSEC_PER_SEC),
                              30ull * NSEC_PER_SEC);
    dispatch_source_set_event_handler(timer, ^{ idleMemoryReloadTick(); });
    g_idleReloadTimer = timer;
    dispatch_resume(g_idleReloadTimer);
}

@interface PDFPreviewWindowDelegate : NSObject <NSWindowDelegate>
@end

@implementation PDFPreviewWindowDelegate
- (void)windowWillClose:(NSNotification*)notification {
    NSWindow* window = (NSWindow*)[notification object];
    NSView* contentView = [window contentView];
    if ([contentView isKindOfClass:[PDFView class]]) {
        PDFView* pdfView = (PDFView*)contentView;
        [pdfView setDocument:nil];
    }
    [window setContentView:nil];
    evaluateAppJavaScript(@"if (window.closeDocumentViewerAfterNativePreview) { window.closeDocumentViewerAfterNativePreview(); }");
}
@end

static void openDownloadsFolderNative(void) {
    @autoreleasepool {
        NSString *downloads = [NSSearchPathForDirectoriesInDomains(NSDownloadsDirectory, NSUserDomainMask, YES) firstObject];
        NSString *targetFolder = [downloads stringByAppendingPathComponent:@"WhatsApp Downloads"];

        NSString *support = [NSSearchPathForDirectoriesInDomains(NSApplicationSupportDirectory, NSUserDomainMask, YES) firstObject];
        NSString *settingsFile = [support stringByAppendingPathComponent:@"WhatsAppDesk/settings.json"];
        if ([[NSFileManager defaultManager] fileExistsAtPath:settingsFile]) {
            NSData *data = [NSData dataWithContentsOfFile:settingsFile];
            if (data) {
                NSDictionary *json = [NSJSONSerialization JSONObjectWithData:data options:0 error:nil];
                if (json && [json objectForKey:@"download_dir"]) {
                    NSString *custom = [json objectForKey:@"download_dir"];
                    if ([custom length] > 0) targetFolder = custom;
                }
            }
        }

        BOOL isDir = NO;
        if (![[NSFileManager defaultManager] fileExistsAtPath:targetFolder isDirectory:&isDir]) {
            [[NSFileManager defaultManager] createDirectoryAtPath:targetFolder withIntermediateDirectories:YES attributes:nil error:nil];
        }

        [[NSWorkspace sharedWorkspace] openURL:[NSURL fileURLWithPath:targetFolder]];
        [[NSWorkspace sharedWorkspace] activateFileViewerSelectingURLs:@[[NSURL fileURLWithPath:targetFolder]]];
    }
}

static BOOL showNativePDFPreview(const char* pathStr) {
    if (!pathStr || strlen(pathStr) == 0) return NO;
    NSString* path = [NSString stringWithUTF8String:pathStr];
    if (![[NSFileManager defaultManager] fileExistsAtPath:path]) return NO;

    void (^showPreview)(void) = ^{
        @autoreleasepool {
            NSURL* url = [NSURL fileURLWithPath:path];
            PDFDocument* document = [[PDFDocument alloc] initWithURL:url];
            if (!document) return;

            if (!g_pdfPreviewWindow) {
                NSRect frame = NSMakeRect(0, 0, 920, 760);
                g_pdfPreviewWindow = [[NSWindow alloc]
                    initWithContentRect:frame
                    styleMask:(NSWindowStyleMaskTitled | NSWindowStyleMaskClosable |
                               NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable)
                    backing:NSBackingStoreBuffered
                    defer:NO];
                [g_pdfPreviewWindow setReleasedWhenClosed:NO];
                g_pdfPreviewDelegate = [[PDFPreviewWindowDelegate alloc] init];
                [g_pdfPreviewWindow setDelegate:g_pdfPreviewDelegate];
                [g_pdfPreviewWindow center];
            }

            // Already showing this exact file: raise it instead of rebuilding the
            // PDFView. Repeated rebuilds on the same path were what made a
            // re-triggered preview look like it was looping.
            if ([g_pdfPreviewWindow isVisible] &&
                [[g_pdfPreviewWindow representedURL] isEqual:url]) {
                [g_pdfPreviewWindow makeKeyAndOrderFront:nil];
                [NSApp activateIgnoringOtherApps:YES];
#if !__has_feature(objc_arc)
                [document release];
#endif
                return;
            }

            NSRect pdfFrame = [[g_pdfPreviewWindow contentView] bounds];
            if (NSIsEmptyRect(pdfFrame)) {
                NSRect contentRect = [g_pdfPreviewWindow contentRectForFrameRect:[g_pdfPreviewWindow frame]];
                pdfFrame = NSMakeRect(0, 0, NSWidth(contentRect), NSHeight(contentRect));
            }
            PDFView* pdfView = [[PDFView alloc] initWithFrame:pdfFrame];
            [pdfView setAutoresizingMask:(NSViewWidthSizable | NSViewHeightSizable)];
            [pdfView setAutoScales:YES];
            [pdfView setDisplayMode:kPDFDisplaySinglePageContinuous];
            [pdfView setDocument:document];
            [g_pdfPreviewWindow setContentView:pdfView];
#if !__has_feature(objc_arc)
            [pdfView release];
            [document release];
#endif
            [g_pdfPreviewWindow setRepresentedURL:url];
            [g_pdfPreviewWindow setTitle:[path lastPathComponent]];
            [g_pdfPreviewWindow makeKeyAndOrderFront:nil];
            [NSApp activateIgnoringOtherApps:YES];
        }
    };

    if ([NSThread isMainThread]) {
        showPreview();
    } else {
        dispatch_async(dispatch_get_main_queue(), showPreview);
    }
    return YES;
}

// Normalize Objective-C BOOL to C int so cgo has the same Go type on both
// arm64 and x86_64 macOS targets.
static int toggleAlwaysOnTopInt(void* nsWindowPtr) {
    return toggleAlwaysOnTop(nsWindowPtr) ? 1 : 0;
}

static int showNativePDFPreviewInt(const char* pathStr) {
    return showNativePDFPreview(pathStr) ? 1 : 0;
}

static void setNativeWindowTheme(void* nsWindowPtr, const char* themeStr) {
    @autoreleasepool {
        NSWindow* win = (__bridge NSWindow*)nsWindowPtr;
        if (!win) return;
        NSString* theme = [NSString stringWithUTF8String:themeStr];
        if ([theme isEqualToString:@"light"]) {
            win.appearance = [NSAppearance appearanceNamed:NSAppearanceNameAqua];
        } else if ([theme isEqualToString:@"dark"]) {
            win.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
        } else {
            win.appearance = nil;
        }
    }
}

@interface MenuBridge : NSObject
- (void)menuSettings:(id)sender;
- (void)menuMessageNumber:(id)sender;
- (void)menuCheckUpdates:(id)sender;
- (void)menuOpenDownloads:(id)sender;
- (void)menuTogglePrivacy:(id)sender;
- (void)menuToggleAlwaysOnTop:(id)sender;
- (void)menuToggleMuteAudio:(id)sender;
- (void)menuReloadChat:(id)sender;
- (void)menuHardRefresh:(id)sender;
- (void)menuShowApp:(id)sender;
- (void)menuSetThemeDark:(id)sender;
- (void)menuSetThemeLight:(id)sender;
- (void)menuSetThemeSystem:(id)sender;
@end

@implementation MenuBridge
- (void)menuMessageNumber:(id)sender {
    dispatch_async(dispatch_get_main_queue(), ^{
        showAppWindow();
        evaluateAppJavaScript(@"if (window.openChatByNumber) { window.openChatByNumber(); }");
    });
}
- (void)menuMacSettings:(id)sender { showMacPanel(0); }
- (void)menuDownloadHistory:(id)sender { showMacPanel(1); }
- (void)menuSettings:(id)sender {
    evaluateAppJavaScript(@"if (window.showSettingsModal) { window.showSettingsModal(); }");
}
- (void)menuCheckUpdates:(id)sender {
    evaluateAppJavaScript(@"if (window.triggerCheckForUpdate) { window.triggerCheckForUpdate(); }");
}
- (void)menuOpenDownloads:(id)sender {
    openDownloadsFolderNative();
}
- (void)menuTogglePrivacy:(id)sender {
    evaluateAppJavaScript(@"if (window.togglePrivacyMode) { window.togglePrivacyMode(); }");
}
- (void)menuToggleAlwaysOnTop:(id)sender {
    NSWindow* win = appWindow();
    if (win) {
        toggleAlwaysOnTop((__bridge void*)win);
    }
    evaluateAppJavaScript(@"if (window.updateBadges) { window.updateBadges(); }");
}
- (void)menuToggleMuteAudio:(id)sender {
    evaluateAppJavaScript(@"if (window.toggleMuteAudio) { window.toggleMuteAudio(); }");
}
- (void)menuReloadChat:(id)sender {
    dispatch_async(dispatch_get_main_queue(), ^{
        showAppWindow();
        WKWebView* wv = appWebView();
        if (wv) {
            [wv reload];
        } else {
            evaluateAppJavaScript(@"window.location.reload();");
        }
    });
}
- (void)menuHardRefresh:(id)sender {
    dispatch_async(dispatch_get_main_queue(), ^{
        purgeWebKitMemory();
        showAppWindow();
        WKWebView* wv = appWebView();
        if (wv) {
            [wv reloadFromOrigin];
        } else {
            evaluateAppJavaScript(@"window.location.href = window.location.origin + window.location.pathname + '?_t=' + Date.now();");
        }
    });
}
- (void)menuShowApp:(id)sender {
    dispatch_async(dispatch_get_main_queue(), ^{
        showAppWindow();
    });
}
- (void)menuSetThemeDark:(id)sender {
    NSWindow* win = appWindow();
    if (win) setNativeWindowTheme((__bridge void*)win, "dark");
    evaluateAppJavaScript(@"if (window.setAppTheme) { window.setAppTheme('dark'); }");
}
- (void)menuSetThemeLight:(id)sender {
    NSWindow* win = appWindow();
    if (win) setNativeWindowTheme((__bridge void*)win, "light");
    evaluateAppJavaScript(@"if (window.setAppTheme) { window.setAppTheme('light'); }");
}
- (void)menuSetThemeSystem:(id)sender {
    NSWindow* win = appWindow();
    if (win) setNativeWindowTheme((__bridge void*)win, "system");
    evaluateAppJavaScript(@"if (window.setAppTheme) { window.setAppTheme('system'); }");
}
@end

static MenuBridge* g_menuBridge = nil;
static NSStatusItem* g_statusItem = nil;

static void setupStatusItem(void) {
    @autoreleasepool {
        if (g_statusItem) return;
        if (!g_menuBridge) {
            g_menuBridge = [[MenuBridge alloc] init];
        }

        NSStatusBar* statusBar = [NSStatusBar systemStatusBar];
        g_statusItem = [statusBar statusItemWithLength:NSSquareStatusItemLength];

        NSStatusBarButton* button = [g_statusItem button];
        if (button) {
            NSImage* icon = nil;
            if (@available(macOS 11.0, *)) {
                icon = [NSImage imageWithSystemSymbolName:@"message.fill" accessibilityDescription:@"WhatsApp"];
            }
            if (!icon) {
                // Fallback to app icon, but make it a template image for Dark mode
                icon = [NSApp applicationIconImage];
                if (icon) {
                    // Create a template version by copying and setting template flag
                    NSImage* templateIcon = [[NSImage alloc] initWithSize:icon.size];
                    [templateIcon lockFocus];
                    [icon drawAtPoint:NSZeroPoint fromRect:NSZeroRect operation:NSCompositingOperationSourceOver fraction:1.0];
                    [templateIcon unlockFocus];
                    [templateIcon setTemplate:YES];
                    icon = templateIcon;
                }
            }
            if (icon) {
                [icon setTemplate:YES];
                [icon setSize:NSMakeSize(18, 18)];
                [button setImage:icon];
            }
            [button setToolTip:@"WhatsApp Desktop"];
        }

        NSMenu* trayMenu = [[NSMenu alloc] initWithTitle:@"WhatsApp Tray"];

        NSMenuItem* appTitle = [trayMenu addItemWithTitle:@"WhatsApp Desk" action:nil keyEquivalent:@""];
        [appTitle setEnabled:NO];

        [trayMenu addItem:[NSMenuItem separatorItem]];

        NSMenuItem* openItem = [trayMenu addItemWithTitle:@"Show Window" action:@selector(menuShowApp:) keyEquivalent:@""];
        [openItem setTarget:g_menuBridge];

        NSMenuItem* settingsItem = [trayMenu addItemWithTitle:@"Control Center & Settings..." action:@selector(menuSettings:) keyEquivalent:@""];
        [settingsItem setTarget:g_menuBridge];

        [trayMenu addItem:[NSMenuItem separatorItem]];

        // Submenu: Theme
        NSMenuItem* themeSubmenuItem = [[NSMenuItem alloc] initWithTitle:@"Appearance Theme" action:nil keyEquivalent:@""];
        NSMenu* themeMenu = [[NSMenu alloc] initWithTitle:@"Appearance Theme"];

        NSMenuItem* mDark = [themeMenu addItemWithTitle:@"🌙 Dark Mode" action:@selector(menuSetThemeDark:) keyEquivalent:@""];
        [mDark setTarget:g_menuBridge];

        NSMenuItem* mLight = [themeMenu addItemWithTitle:@"☀️ Light Mode" action:@selector(menuSetThemeLight:) keyEquivalent:@""];
        [mLight setTarget:g_menuBridge];

        NSMenuItem* mSystem = [themeMenu addItemWithTitle:@"💻 Follow System (Auto)" action:@selector(menuSetThemeSystem:) keyEquivalent:@""];
        [mSystem setTarget:g_menuBridge];

        [themeSubmenuItem setSubmenu:themeMenu];
        [trayMenu addItem:themeSubmenuItem];

        [trayMenu addItem:[NSMenuItem separatorItem]];

        NSMenuItem* privItem = [trayMenu addItemWithTitle:@"Toggle Privacy Mode" action:@selector(menuTogglePrivacy:) keyEquivalent:@""];
        [privItem setTarget:g_menuBridge];

        NSMenuItem* topItem = [trayMenu addItemWithTitle:@"Toggle Always on Top" action:@selector(menuToggleAlwaysOnTop:) keyEquivalent:@""];
        [topItem setTarget:g_menuBridge];

        NSMenuItem* muteItem = [trayMenu addItemWithTitle:@"Toggle Mute Audio" action:@selector(menuToggleMuteAudio:) keyEquivalent:@""];
        [muteItem setTarget:g_menuBridge];

        NSMenuItem* dlItem = [trayMenu addItemWithTitle:@"Open Downloads Folder" action:@selector(menuOpenDownloads:) keyEquivalent:@""];
        [dlItem setTarget:g_menuBridge];

        NSMenuItem* updItem = [trayMenu addItemWithTitle:@"Check for Updates..." action:@selector(menuCheckUpdates:) keyEquivalent:@""];
        [updItem setTarget:g_menuBridge];

        [trayMenu addItem:[NSMenuItem separatorItem]];

        NSMenuItem* relItem = [trayMenu addItemWithTitle:@"Reload Chat" action:@selector(menuReloadChat:) keyEquivalent:@""];
        [relItem setTarget:g_menuBridge];

        [trayMenu addItemWithTitle:@"Quit WhatsApp Desk" action:@selector(terminate:) keyEquivalent:@"q"];

        [g_statusItem setMenu:trayMenu];
    }
}

static void setupMacOSMenuBar(void) {
    @autoreleasepool {
        if (!g_menuBridge) {
            g_menuBridge = [[MenuBridge alloc] init];
        }

        NSMenu* mainMenu = [[NSMenu alloc] init];

        // App Menu
        NSMenuItem* appMenuItem = [[NSMenuItem alloc] init];
        NSMenu* appMenu = [[NSMenu alloc] initWithTitle:@"WhatsApp"];
        NSMenuItem* aboutItem = [appMenu addItemWithTitle:@"About WhatsApp Desk" action:@selector(orderFrontStandardAboutPanel:) keyEquivalent:@""];
        [aboutItem setTarget:NSApp];

        // NOTE: no key equivalents here on purpose. Every shortcut is owned
        // by the page script (with toast feedback); a native equivalent for
        // the same keys would fire the action TWICE (menu + page).
        [[appMenu addItemWithTitle:@"Mac Settings…" action:@selector(menuMacSettings:) keyEquivalent:@","] setTarget:g_menuBridge];
        [[appMenu addItemWithTitle:@"Recent Downloads…" action:@selector(menuDownloadHistory:) keyEquivalent:@"j"] setTarget:g_menuBridge];
        NSMenuItem* settingsItem = [appMenu addItemWithTitle:@"Control Center..." action:@selector(menuSettings:) keyEquivalent:@""];
        [settingsItem setTarget:g_menuBridge];

        NSMenuItem* updateItem = [appMenu addItemWithTitle:@"Check for Updates..." action:@selector(menuCheckUpdates:) keyEquivalent:@""];
        [updateItem setTarget:g_menuBridge];

        NSMenuItem* dlItem = [appMenu addItemWithTitle:@"Open Downloads Folder" action:@selector(menuOpenDownloads:) keyEquivalent:@""];
        [dlItem setTarget:g_menuBridge];

        [appMenu addItem:[NSMenuItem separatorItem]];
        [appMenu addItemWithTitle:@"Hide WhatsApp Desk" action:@selector(hide:) keyEquivalent:@"h"];
        NSMenuItem* hideOthers = [appMenu addItemWithTitle:@"Hide Others" action:@selector(hideOtherApplications:) keyEquivalent:@"h"];
        [hideOthers setKeyEquivalentModifierMask:(NSEventModifierFlagOption | NSEventModifierFlagCommand)];
        [appMenu addItemWithTitle:@"Show All" action:@selector(unhideAllApplications:) keyEquivalent:@""];
        [appMenu addItem:[NSMenuItem separatorItem]];
        [appMenu addItemWithTitle:@"Quit WhatsApp Desk" action:@selector(terminate:) keyEquivalent:@"q"];
        [appMenuItem setSubmenu:appMenu];
        [mainMenu addItem:appMenuItem];

        // Edit Menu (Essential for Cmd+C, Cmd+V, Cmd+X, Cmd+A, Cmd+Z)
        NSMenuItem* editMenuItem = [[NSMenuItem alloc] init];
        NSMenu* editMenu = [[NSMenu alloc] initWithTitle:@"Edit"];
        [editMenu addItemWithTitle:@"Undo" action:@selector(undo:) keyEquivalent:@"z"];
        NSMenuItem* redo = [editMenu addItemWithTitle:@"Redo" action:@selector(redo:) keyEquivalent:@"Z"];
        [redo setKeyEquivalentModifierMask:(NSEventModifierFlagShift | NSEventModifierFlagCommand)];
        [editMenu addItem:[NSMenuItem separatorItem]];
        [editMenu addItemWithTitle:@"Cut" action:@selector(cut:) keyEquivalent:@"x"];
        [editMenu addItemWithTitle:@"Copy" action:@selector(copy:) keyEquivalent:@"c"];
        [editMenu addItemWithTitle:@"Paste" action:@selector(paste:) keyEquivalent:@"v"];
        [editMenu addItemWithTitle:@"Select All" action:@selector(selectAll:) keyEquivalent:@"a"];
        [editMenuItem setSubmenu:editMenu];
        [mainMenu addItem:editMenuItem];

        // Controls Menu
        NSMenuItem* controlsMenuItem = [[NSMenuItem alloc] init];
        NSMenu* controlsMenu = [[NSMenu alloc] initWithTitle:@"Controls"];

        // Submenu: Theme in Controls menu
        NSMenuItem* themeSubItem = [[NSMenuItem alloc] initWithTitle:@"Theme" action:nil keyEquivalent:@""];
        NSMenu* subTheme = [[NSMenu alloc] initWithTitle:@"Theme"];
        NSMenuItem* thDark = [subTheme addItemWithTitle:@"Dark" action:@selector(menuSetThemeDark:) keyEquivalent:@""];
        [thDark setTarget:g_menuBridge];
        NSMenuItem* thLight = [subTheme addItemWithTitle:@"Light" action:@selector(menuSetThemeLight:) keyEquivalent:@""];
        [thLight setTarget:g_menuBridge];
        NSMenuItem* thSystem = [subTheme addItemWithTitle:@"System Default" action:@selector(menuSetThemeSystem:) keyEquivalent:@""];
        [thSystem setTarget:g_menuBridge];
        [themeSubItem setSubmenu:subTheme];
        [controlsMenu addItem:themeSubItem];

        [controlsMenu addItem:[NSMenuItem separatorItem]];

        // NOTE: shortcuts live in the page script only (see note above).
        NSMenuItem* privItem = [controlsMenu addItemWithTitle:@"Toggle Privacy Mode" action:@selector(menuTogglePrivacy:) keyEquivalent:@""];
        [privItem setTarget:g_menuBridge];

        NSMenuItem* topItem = [controlsMenu addItemWithTitle:@"Toggle Always on Top" action:@selector(menuToggleAlwaysOnTop:) keyEquivalent:@""];
        [topItem setTarget:g_menuBridge];

        NSMenuItem* muteItem = [controlsMenu addItemWithTitle:@"Toggle Audio Mute" action:@selector(menuToggleMuteAudio:) keyEquivalent:@""];
        [muteItem setTarget:g_menuBridge];

        [controlsMenu addItem:[NSMenuItem separatorItem]];

        NSMenuItem* relItem = [controlsMenu addItemWithTitle:@"Reload Chat" action:@selector(menuReloadChat:) keyEquivalent:@""];
        [relItem setTarget:g_menuBridge];

        NSMenuItem* hardRelItem = [controlsMenu addItemWithTitle:@"Hard Refresh (Clear Cache)" action:@selector(menuHardRefresh:) keyEquivalent:@""];
        [hardRelItem setTarget:g_menuBridge];

        [controlsMenu addItem:[NSMenuItem separatorItem]];

        NSMenuItem* msgNumItem = [controlsMenu addItemWithTitle:@"Message a Phone Number\u2026" action:@selector(menuMessageNumber:) keyEquivalent:@""];
        [msgNumItem setTarget:g_menuBridge];

        NSMenuItem* menuOpenFolder = [controlsMenu addItemWithTitle:@"Open Downloads Folder" action:@selector(menuOpenDownloads:) keyEquivalent:@""];
        [menuOpenFolder setTarget:g_menuBridge];

        NSMenuItem* menuCheckUpdates = [controlsMenu addItemWithTitle:@"Check for Updates..." action:@selector(menuCheckUpdates:) keyEquivalent:@""];
        [menuCheckUpdates setTarget:g_menuBridge];

        NSMenuItem* menuSettingsDialog = [controlsMenu addItemWithTitle:@"Settings / Control Center..." action:@selector(menuSettings:) keyEquivalent:@""];
        [menuSettingsDialog setTarget:g_menuBridge];

        [controlsMenuItem setSubmenu:controlsMenu];
        [mainMenu addItem:controlsMenuItem];

        // Window Menu
        NSMenuItem* windowMenuItem = [[NSMenuItem alloc] init];
        NSMenu* windowMenu = [[NSMenu alloc] initWithTitle:@"Window"];
        [windowMenu addItemWithTitle:@"Minimize" action:@selector(performMiniaturize:) keyEquivalent:@"m"];
        [windowMenu addItemWithTitle:@"Zoom" action:@selector(performZoom:) keyEquivalent:@""];
        [windowMenu addItem:[NSMenuItem separatorItem]];
        [windowMenu addItemWithTitle:@"Close Window" action:@selector(performClose:) keyEquivalent:@"w"];
        [windowMenuItem setSubmenu:windowMenu];
        [mainMenu addItem:windowMenuItem];

        [NSApp setMainMenu:mainMenu];
        [NSApp setWindowsMenu:windowMenu];
    }
}
*/
import "C"
import (
	"encoding/json"
	"fmt"
	"html"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	webview "github.com/webview/webview_go"
)

const (
	chromeUserAgent     = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/133.0.0.0 Safari/537.36"
	safariTestUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15"
)

// macUserAgent provides a reversible Safari-UA experiment for issue #57. The
// default remains the Chrome compatibility identity used by WhatsApp Web; only
// a diagnostic launch with WA_DESK_SAFARI_UA_TEST=1 selects Safari's identity.
func macUserAgent() string {
	if os.Getenv("WA_DESK_SAFARI_UA_TEST") == "1" {
		return safariTestUserAgent
	}
	return chromeUserAgent
}

var activeMacUserAgent = chromeUserAgent

func getUserDataDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	dir := filepath.Join(home, "Library", "Application Support", "WhatsAppDesk", "UserData")
	_ = os.MkdirAll(dir, 0755)
	return dir
}

// loadWindowStateForScreen returns the frame saved for the given display ID,
// falling back to the legacy single-frame state. A frame is rejected when it
// no longer intersects any connected screen, so unplugging a monitor never
// leaves the window stranded off-screen.
func loadWindowStateForScreen(dir, screenID string) *WindowState {
	path := filepath.Join(dir, "window_state.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var state WindowState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil
	}
	candidates := []*WindowState{}
	if screenID != "" {
		if per, ok := state.Screens[screenID]; ok && per.Width >= 450 && per.Height >= 320 {
			candidates = append(candidates, &per)
		}
	}
	if state.Width >= 450 && state.Height >= 320 {
		fallback := state
		fallback.Screens = nil
		candidates = append(candidates, &fallback)
	}
	for _, cand := range candidates {
		if C.frameIntersectsAnyScreenInt(C.double(cand.X), C.double(cand.Y), C.double(cand.Width), C.double(cand.Height)) != 0 {
			return cand
		}
	}
	return nil
}

func saveWindowState(dir string, win unsafe.Pointer) {
	if win == nil {
		return
	}
	var x, y, w, h C.double
	C.getWindowFrame(win, &x, &y, &w, &h)
	if w < 450 || h < 320 {
		return
	}
	screenID := C.GoString(C.windowScreenIdentifier(win))

	// Read-modify-write the whole file so frames of other monitors survive.
	state := WindowState{
		X: float64(x), Y: float64(y), Width: float64(w), Height: float64(h),
	}
	if data, err := os.ReadFile(filepath.Join(dir, "window_state.json")); err == nil {
		var existing WindowState
		if json.Unmarshal(data, &existing) == nil {
			state.Screens = existing.Screens
		}
	}
	if state.Screens == nil {
		state.Screens = map[string]WindowState{}
	}
	if prev, ok := state.Screens[screenID]; ok &&
		prev.X == state.X && prev.Y == state.Y &&
		prev.Width == state.Width && prev.Height == state.Height {
		return // nothing changed on this monitor — skip the disk write
	}
	state.Screens[screenID] = WindowState{X: state.X, Y: state.Y, Width: state.Width, Height: state.Height}
	data, err := json.MarshalIndent(state, "", "  ")
	if err == nil {
		_ = os.WriteFile(filepath.Join(dir, "window_state.json"), data, 0644)
	}
}

func checkSingleInstance() (*os.File, bool) {
	dir := getUserDataDir()
	lockPath := filepath.Join(dir, "whatsapp.lock")
	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, true
	}
	err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil {
		_ = exec.Command("osascript", "-e", `tell application "WhatsApp Desk" to activate`).Run()
		return nil, false
	}
	return file, true
}

func getAppBundlePath() string {
	execPath, err := os.Executable()
	if err != nil {
		return "/Applications/WhatsApp Desk.app"
	}
	if idx := strings.Index(execPath, ".app"); idx != -1 {
		return execPath[:idx+4]
	}
	if _, err := os.Stat("/Applications/WhatsApp Desk.app"); err == nil {
		return "/Applications/WhatsApp Desk.app"
	}
	return execPath
}

// requestAppTerminate asks AppKit to end the run loop, the same way the Quit
// menu item does. It is the only correct way out for code that is not on the
// main thread: the C helper hops to the main queue itself.
//
// Callers that used to reach for os.Exit must use this instead. os.Exit skips
// every teardown step, so WebKit is never asked to close its website data store
// and IndexedDB — where the WhatsApp session lives — can be left with writes in
// flight. That is one route to the session coming back as "a database error
// occurred on your browser ... please relink your device" (issue #74).
func requestAppTerminate() {
	C.whatsappDeskRequestTerminate()
}

func getLaunchAgentPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Library", "LaunchAgents", "com.whatsapp.desk.plist")
}

func isAutoStartMac() bool {
	plistPath := getLaunchAgentPath()
	if plistPath == "" {
		return false
	}
	if _, err := os.Stat(plistPath); err != nil {
		return false
	}
	return exec.Command("/bin/launchctl", "print", launchAgentDomain()+"/com.whatsapp.desk").Run() == nil
}

func toggleAutoStartMac() bool {
	plistPath := getLaunchAgentPath()
	if plistPath == "" {
		return false
	}
	if isAutoStartMac() {
		_ = unloadLaunchAgent(plistPath)
		_ = os.Remove(plistPath)
		return false
	}
	// Remove a stale plist before writing and bootstrapping the replacement.
	_ = os.Remove(plistPath)

	appPath := getAppBundlePath()
	programArguments := fmt.Sprintf("        <string>%s</string>\n", xmlEscape(appPath))
	if strings.HasSuffix(strings.ToLower(appPath), ".app") {
		programArguments = fmt.Sprintf("        <string>/usr/bin/open</string>\n        <string>-a</string>\n        <string>%s</string>\n", xmlEscape(appPath))
	}
	plistContent := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>com.whatsapp.desk</string>
    <key>ProgramArguments</key>
    <array>
%s
    </array>
    <key>RunAtLoad</key>
    <true/>
</dict>
</plist>`, programArguments)

	_ = os.MkdirAll(filepath.Dir(plistPath), 0755)
	if err := os.WriteFile(plistPath, []byte(plistContent), 0644); err != nil {
		return false
	}
	if err := loadLaunchAgent(plistPath); err != nil {
		_ = os.Remove(plistPath)
		return false
	}
	return true
}

func xmlEscape(value string) string {
	return html.EscapeString(value)
}

func launchAgentDomain() string {
	return fmt.Sprintf("gui/%d", os.Getuid())
}

func loadLaunchAgent(plistPath string) error {
	return exec.Command("/bin/launchctl", "bootstrap", launchAgentDomain(), plistPath).Run()
}

func unloadLaunchAgent(plistPath string) error {
	return exec.Command("/bin/launchctl", "bootout", launchAgentDomain(), plistPath).Run()
}

func showNativeNotification(title, message, token string) {
	settings := loadSettings()
	if !settings.NotificationsEnabled {
		return
	}
	var muted C.int
	if settings.MuteNotificationSound {
		muted = 1
	}
	if settings.HideNotificationText {
		title, message = "WhatsApp Desk", "New notification"
	}
	cTitle := C.CString(title)
	defer C.free(unsafe.Pointer(cTitle))
	cMsg := C.CString(message)
	defer C.free(unsafe.Pointer(cMsg))
	cToken := C.CString(token)
	defer C.free(unsafe.Pointer(cToken))
	C.postNativeMacNotification(cTitle, cMsg, muted, cToken)
}

func refreshVisualMode() { C.notifyVisualMode(nil) }

func applyMemoryMode(mode string) {
	switch mode {
	case "saver":
		C.setIdleReloadEnabled(1)
	case "performance":
		C.setIdleReloadEnabled(-1)
	default:
		C.setIdleReloadEnabled(0)
	}
}

func runApp() {
	lockFile, isSingle := checkSingleInstance()
	if !isSingle {
		os.Exit(0)
	}
	if lockFile != nil {
		defer lockFile.Close()
	}
	activeMacUserAgent = macUserAgent()
	if activeMacUserAgent == safariTestUserAgent {
		cacheDebugLog("mic: diagnostic Safari user-agent mode enabled; Chrome compatibility identity is bypassed")
	}

	userDataDir := getUserDataDir()

	// Trim the HTTP cache before the engine exists. This is the only moment the
	// delete is safe: once a WebView is up, WebKit holds the NetworkCache index
	// and the service-worker registration open, so the mid-session check only
	// reports (see enforceDiskCacheCap in the C block above).
	if purged := C.whatsappDeskPurgeDiskCacheBeforeLaunch(); purged > 0 {
		cacheDebugLog("cache startup: purged %.0f MB (>1024 MB cap) before the engine started",
			float64(purged)/1024/1024)
	}

	// macOS signals a GUI app with SIGTERM on logout, restart and shutdown, and
	// a force-quit sends SIGKILL. Unhandled, the process simply vanishes: no
	// "received terminated" line, no crash report, nothing to tell "the app
	// closed itself" apart from "the system closed it". Log the signal and end
	// the run loop through AppKit, so WebKit can tear its store down in order
	// instead of being killed with writes still in flight.
	//
	// Measured 2026-10-11: after [NSApp terminate:] the process is gone before
	// the code following the run loop executes, so the "run loop returned" line
	// further down is NOT written on this path. The "received terminated;
	// terminating through AppKit" line above is the marker to look for.
	signalCh := make(chan os.Signal, 1)
	signal.Notify(signalCh, syscall.SIGTERM, syscall.SIGINT)
	go guardGoroutine("signal-watch", func() {
		sig := <-signalCh
		cacheDebugLog("received %s; terminating through AppKit", sig)
		C.whatsappDeskRequestTerminate()
	})

	// Switching accounts never restarts the process: it tears down this sole
	// WebView, waits for teardown, then loops back to build a fresh one bound
	// to the newly active account's isolated profile. This keeps the window,
	// tray icon, and PID stable across a switch instead of bouncing the Dock.
	for {
		profileID, err := activeAccountProfileIdentifier()
		if err != nil {
			// Both the registry and its last known snapshot were unreadable.
			// Never exit because of it: a prior regression closed the app with
			// no window, no crash report and no explanation. The default
			// profile is now only the LAST resort - a transient registry read
			// failure is answered by the snapshot, not by loading the other
			// account's session. The dock can still switch.
			cacheDebugLog("account profile unavailable (%v); falling back to the default profile", err)
			noteSessionEvent("account registry unreadable (%v); started on the default profile", err)
			profileID = ""
		}
		if profileID == "" {
			_ = os.Unsetenv("WA_DESK_PROFILE_UUID")
		} else if err := os.Setenv("WA_DESK_PROFILE_UUID", profileID); err != nil {
			cacheDebugLog("unable to select account profile (%v); using the default profile", err)
			_ = os.Unsetenv("WA_DESK_PROFILE_UUID")
		}
		applyProxySettingDarwin()
		cacheDebugLog("startup: pid=%d profile=%s account=%s", os.Getpid(), userDataDir, profileID)
		auditAccountWebKitStore(profileID)

		w := webview.New(false)
		if w == nil {
			// A nil WebView used to be fatal (log.Fatalln), which killed the
			// app the moment a rebuild after a failed in-place swap could not
			// get a fresh WebKit view. Retry briefly first, then report the
			// failure instead of vanishing silently.
			cacheDebugLog("webview.New returned nil; retrying")
			var retry webview.WebView
			for attempt := 1; attempt <= 3 && retry == nil; attempt++ {
				time.Sleep(time.Duration(attempt) * 400 * time.Millisecond)
				retry = webview.New(false)
				cacheDebugLog("webview.New retry %d -> %v", attempt, retry != nil)
			}
			if retry == nil {
				writeCrashReport("runApp:webview-nil", fmt.Errorf("WebKit WebView could not be created after retries"))
				log.Fatalln("Gagal inisialisasi WebKit WebView")
			}
			w = retry
		}

		// 1. Configure window behavior: dark title bar, close-to-hide, and dock click reopen
		C.configureWindowBehavior(w.Window())

		// Apply configured appearance theme (dark / light / system)
		initSettings := loadSettings()
		cTheme := C.CString(initSettings.Theme)
		C.setNativeWindowTheme(w.Window(), cTheme)
		C.free(unsafe.Pointer(cTheme))

		// 2. Set native WebKit customUserAgent to Google Chrome & auto-grant media capture
		cua := C.CString(activeMacUserAgent)
		C.setWKWebViewUserAgentAndMedia(w.Window(), cua)
		reportProxyApplyDarwin()
		C.free(unsafe.Pointer(cua))

		// 3. Setup standard macOS menu bar and system status item (taskbar tray icon)
		C.setupMacOSMenuBar()
		C.setupStatusItem()

		w.SetTitle(windowTitle)

		// 4. Ensure window is initialized with HintNone (resizable), then restore
		// the frame saved for the monitor the window currently sits on.
		w.SetSize(windowWidth, windowHeight, webview.HintNone)
		screenID := C.GoString(C.windowScreenIdentifier(w.Window()))
		if state := loadWindowStateForScreen(userDataDir, screenID); state != nil {
			C.setWindowFrame(w.Window(), C.double(state.X), C.double(state.Y), C.double(state.Width), C.double(state.Height))
		}

		// 5. Save window state only after a debounced resize event from the page.
		// The callback runs on the WebView UI thread, as required by AppKit.
		_ = w.Bind("saveWindowStateNative", func(width, height int) {
			saveWindowState(userDataDir, w.Window())
		})

		// 6. Bind native notification bridge
		_ = w.Bind("sendNativeNotification", func(title, body string) {
			go func() { showNativeNotification(labelNotificationTitle(title), body, "") }()
		})
		_ = w.Bind("sendChatNotificationNative", func(title, body, token string) {
			if len(token) > 64 {
				return
			}
			go showNativeNotification(labelNotificationTitle(title), body, token)
		})
		_ = w.Bind("getNotificationOptionsNative", func() map[string]bool {
			C.refreshNotificationPermission()
			s := loadSettings()
			return map[string]bool{"sound": !s.MuteNotificationSound, "preview": !s.HideNotificationText}
		})
		_ = w.Bind("setNotificationOptionsNative", func(sound, preview bool) bool {
			s := loadSettings()
			s.MuteNotificationSound = !sound
			s.HideNotificationText = !preview
			return saveSettings(s) == nil
		})
		_ = w.Bind("getNotificationsEnabledNative", getNotificationsEnabled)
		_ = w.Bind("setNotificationsEnabledNative", setNotificationsEnabled)

		_ = w.Bind("releaseMemoryNative", func() {
			C.triggerNativeMemoryPurge()
			debugLogProcessStats("release-memory")
		})

		C.watchPower()
		_ = w.Bind("lightVisualsNative", func() bool {
			return lightVisuals(loadSettings().VisualMode, C.onBattery() != 0)
		})
		applyMemoryMode(memoryMode(loadSettings()))
		_ = w.Bind("getMemoryModeNative", func() string { return memoryMode(loadSettings()) })
		_ = w.Bind("setMemoryModeNative", func(mode string) string {
			saved := setMemoryMode(mode)
			applyMemoryMode(saved)
			return saved
		})

		// Page-side diagnostics (drag & drop, document preview, switch steps).
		// No-op unless diagnostics are enabled, so it costs one stat call.
		_ = w.Bind("waDiagNative", diagLogFromPage)
		_ = w.Bind("reportSessionStateNative", recordSessionState)

		// 7. Bind external link handler to open links in macOS default browser
		_ = w.Bind("openExternalLink", func(rawURL string) {
			if isSafeExternalURL(rawURL) {
				_ = exec.Command("open", rawURL).Start()
			}
		})

		// 8. Bind dock badge unread counter
		_ = w.Bind("updateDockBadge", func(badge string) {
			cstr := C.CString(badge)
			defer C.free(unsafe.Pointer(cstr))
			C.setDockBadge(cstr)
		})

		// 9. Bind Always on Top toggle
		_ = w.Bind("toggleAlwaysOnTopNative", func() bool {
			return C.toggleAlwaysOnTopInt(w.Window()) != 0
		})

		// 10. Bind Auto-Start query and toggle
		_ = w.Bind("getAutoStartNative", func() bool {
			return isAutoStartMac()
		})
		_ = w.Bind("toggleAutoStartNative", func() bool {
			return toggleAutoStartMac()
		})

		// 11. Bind in-app auto updater
		_ = w.Bind("checkForUpdateNative", func(manual bool) UpdateInfo {
			info, err := checkForUpdate(appVersion)
			if err != nil {
				return UpdateInfo{CurrentVersion: appVersion, CheckError: err.Error()}
			}
			return *info
		})

		_ = w.Bind("startUpdateNative", func(downloadURL string) {
			go func() {
				_ = executeUpdate(w, downloadURL)
			}()
		})

		_ = w.Bind("getCameraPermissionNative", func() string {
			return C.GoString(C.cameraPermissionStatus())
		})
		_ = w.Bind("getMicrophonePermissionNative", func() string {
			return C.GoString(C.microphonePermissionStatus())
		})
		_ = w.Bind("openMediaPrivacySettingsNative", func(kind string) bool {
			cKind := C.CString(kind)
			defer C.free(unsafe.Pointer(cKind))
			return C.openMediaPrivacySettings(cKind) != 0
		})

		// 13. Bind download, preview, and settings handlers
		_ = w.Bind("saveDownloadedFileNative", func(filename, dataURI string) string {
			path, err := saveDownloadedFile(filename, dataURI)
			if err != nil {
				return ""
			}
			return path
		})
		_ = w.Bind("quickLookNative", quickLookDownload)
		_ = w.Bind("beginChunkedDownloadNative", beginChunkedDownload)
		_ = w.Bind("appendDownloadChunkNative", appendDownloadChunk)
		_ = w.Bind("finishChunkedDownloadNative", finishMacDownload)
		_ = w.Bind("listRecentDownloadsNative", listDownloads)
		_ = w.Bind("openRecentDownloadNative", openRecentDownload)
		_ = w.Bind("clearDownloadHistoryNative", clearDownloads)
		_ = w.Bind("abortChunkedDownloadNative", abortChunkedDownload)

		// Why the last save did not go exactly as asked: the error, or a note
		// that the file went to the default folder instead (#68).
		_ = w.Bind("getLastDownloadIssueNative", getLastDownloadIssue)

		_ = w.Bind("previewDocumentNative", func(filename, dataURI string) string {
			if !quickLookSupported(filename) || len(dataURI) > 16<<20 {
				return ""
			}
			path, err := previewDocument(filename, dataURI)
			if err != nil {
				return ""
			}
			return path
		})

		_ = w.Bind("openFileNative", func(filePath string) bool {
			return openFileInDefaultApp(filePath)
		})

		_ = w.Bind("showPDFPreviewNative", func(filePath string) bool {
			path := C.CString(filePath)
			defer C.free(unsafe.Pointer(path))
			return C.showNativePDFPreviewInt(path) != 0
		})

		// Lazy-load SheetJS library for spreadsheet preview
		_ = w.Bind("loadXLSXLibraryNative", func() string {
			return xlsxLibJS
		})

		_ = w.Bind("getDownloadDirNative", func() string {
			s := loadSettings()
			return s.DownloadDir
		})

		_ = w.Bind("getOrganizeByMonthNative", func() bool {
			return loadSettings().OrganizeByMonth
		})

		_ = w.Bind("setOrganizeByMonthNative", func(on bool) bool {
			return setOrganizeByMonth(on)
		})

		_ = w.Bind("checkFileExistsNative", func(filename string) bool {
			return fileExistsInDownloadDir(filename)
		})

		_ = w.Bind("chooseDownloadDirNative", func() string {
			selected, err := chooseFolderDialog()
			if err != nil || selected == "" {
				return ""
			}
			s := loadSettings()
			s.DownloadDir = selected
			_ = saveSettings(s)
			return selected
		})

		_ = w.Bind("openDownloadDirNative", func() bool {
			s := loadSettings()
			_ = openFolderInFileManager(s.DownloadDir)
			return true
		})

		_ = w.Bind("resetDownloadDirNative", func() string {
			s := loadSettings()
			s.DownloadDir = getDefaultDownloadDir()
			_ = saveSettings(s)
			return s.DownloadDir
		})

		_ = w.Bind("getAppThemeNative", func() string {
			s := loadSettings()
			return s.Theme
		})

		_ = w.Bind("setAppThemeNative", func(theme string) string {
			saved := saveTheme(theme)
			cstr := C.CString(saved)
			defer C.free(unsafe.Pointer(cstr))
			C.setNativeWindowTheme(w.Window(), cstr)
			return saved
		})

		// Spell check bindings
		_ = w.Bind("getSpellCheckEnabledNative", func() bool {
			return getSpellCheckEnabled()
		})
		_ = w.Bind("setSpellCheckEnabledNative", func(enabled bool) bool {
			return setSpellCheckEnabled(enabled)
		})
		_ = w.Bind("getSpellCheckLangNative", func() string {
			return getSpellCheckLang()
		})
		_ = w.Bind("setSpellCheckLangNative", func(lang string) string {
			return setSpellCheckLang(lang)
		})
		_ = w.Bind("getBlurAvatarsNative", func() bool {
			return getBlurAvatars()
		})
		_ = w.Bind("setBlurAvatarsNative", func(on bool) bool {
			return setBlurAvatars(on)
		})
		_ = w.Bind("getPendingCrashNative", func() string {
			return pendingCrashReport()
		})
		_ = w.Bind("markCrashNotifiedNative", func() bool {
			return markCrashNotified()
		})

		// Account bridge: the page sees display-only metadata, never a profile path.
		// A switch rebuilds only the browser view in place, so the window, menu bar,
		// tray icon, PID and the NSApplication main loop all survive; only if the
		// native swap is unavailable does this fall back to the original teardown
		// path that stops the loop and lets the next iteration rebuild the WebView.
		switchRequested := false
		switchMu := make(chan struct{}, 1)
		// The outgoing view is parked on top for 1.5s before it is torn down
		// (see recreate_browser_impl). A second switch inside that window would
		// leave two parked engines alive and interleave their teardowns, so
		// requests are ignored until the previous swap has fully settled.
		var lastSwapAt time.Time
		const swapSettleDelay = 1500 * time.Millisecond
		_ = w.Bind("getAccountsNative", func() []map[string]any {
			accounts, err := accountsForUI()
			if err != nil {
				return []map[string]any{}
			}
			return accounts
		})
		_ = w.Bind("createAccountNative", func(label string) map[string]any {
			account, err := createAccount(label)
			if err != nil {
				return map[string]any{"error": err.Error()}
			}
			return map[string]any{"id": account.ID, "label": account.Label}
		})
		_ = w.Bind("renameAccountNative", func(id, label string) map[string]any {
			account, err := renameAccount(id, label)
			if err != nil {
				return map[string]any{"error": err.Error()}
			}
			return map[string]any{"id": account.ID, "label": account.Label}
		})
		_ = w.Bind("getProxyNative", func() map[string]any {
			return map[string]any{
				"proxy":     getProxySetting(),
				"supported": C.whatsappDeskProxySupported() != 0,
				// The running view has no proxy although one is saved.
				"failed": C.whatsappDeskProxyApplyState() < 0,
			}
		})
		_ = w.Bind("setProxyNative", setProxySetting)
		_ = w.Bind("removeAccountNative", func(id string) map[string]any {
			account, err := removeAccount(id)
			if err != nil {
				return map[string]any{"error": err.Error()}
			}
			return map[string]any{"id": account.ID, "label": account.Label}
		})
		_ = w.Bind("requestAccountSwitchNative", func(id, lastUnread string) bool {
			if switchRequested {
				return false
			}
			if !lastSwapAt.IsZero() && time.Since(lastSwapAt) < swapSettleDelay {
				cacheDebugLog("account switch ignored: previous swap still settling")
				return false
			}
			// Serialized: a second request arriving while a swap is in flight is
			// dropped rather than racing the one already queued. The slot is
			// taken BEFORE the registry is touched: flipping the registry first
			// and then dropping the request left accounts.json naming the new
			// account while the old account's page stayed on screen, so the
			// next launch opened the "wrong" account.
			select {
			case switchMu <- struct{}{}:
			default:
				cacheDebugLog("account switch dropped: another swap is in flight")
				return false
			}
			// One locked registry update: snapshot the outgoing account's
			// unread badge and flip the active account together.
			changed, err := switchActiveAccount(id, lastUnread)
			if err != nil || !changed {
				<-switchMu
				if err != nil {
					cacheDebugLog("account switch failed: %v", err)
				}
				return false
			}
			cacheDebugLog("account switch requested: %s", id)
			lastSwapAt = time.Now()
			// Deferred to the next main-thread turn instead of running inline: this
			// callback is still executing inside the very WebView that is about to
			// be released, and webview_return() for this call still targets it.
			w.Dispatch(func() {
				defer func() { <-switchMu }()
				C.showMacPanel(-1)
				if swapBrowserToActiveAccount(w) {
					return
				}
				// Fallback: stop the loop so the next iteration rebuilds from scratch.
				cacheDebugLog("in-place swap unavailable; rebuilding the WebView")
				switchRequested = true
				w.Terminate()
			})
			return true
		})

		w.Init(getInitScript(activeMacUserAgent))
		w.Navigate(appURL)
		debugLogProcessStats("after-navigate")

		// 12. Check for updates in the background after startup & periodically.
		// stopUpdateTicker is per-iteration: it is closed before the next loop
		// iteration destroys w, so this goroutine never touches a dead WebView
		// after an account switch.
		stopUpdateTicker := make(chan struct{})
		go guardGoroutine("update-ticker", func() {
			checkAndNotifyUpdate := func() {
				info, err := checkForUpdate(appVersion)
				if err == nil && info != nil && info.Available {
					w.Dispatch(func() {
						script := fmt.Sprintf("if (window.showUpdateBanner) { window.showUpdateBanner(%q, %q, %q); }",
							info.LatestVersion, info.ReleaseTitle, info.DownloadURL)
						w.Eval(script)
					})
				}
			}

			select {
			case <-stopUpdateTicker:
				return
			case <-time.After(5 * time.Second):
			}
			checkAndNotifyUpdate()

			ticker := time.NewTicker(4 * time.Hour)
			defer ticker.Stop()
			for {
				select {
				case <-stopUpdateTicker:
					return
				case <-ticker.C:
					checkAndNotifyUpdate()
				}
			}
		})

		// The idle reload swaps the browser view through the same path as an
		// account switch, and shares its lock and settle delay, so the two can
		// never interleave or leave two parked engines alive.
		setIdleRecycle(func() bool {
			if switchRequested || len(previewSlots) > 0 {
				return false
			}
			if !lastSwapAt.IsZero() && time.Since(lastSwapAt) < swapSettleDelay {
				return false
			}
			select {
			case switchMu <- struct{}{}:
			default:
				return false
			}
			defer func() { <-switchMu }()
			active, err := activeAccountProfileIdentifier()
			if err != nil || active != os.Getenv("WA_DESK_PROFILE_UUID") {
				noteSessionEvent("idle recycle cancelled: profile mismatch")
				return false
			}
			if !swapBrowserToActiveAccount(w) {
				return false
			}
			lastSwapAt = time.Now()
			noteSessionEvent("idle recycle completed")
			debugLogProcessStats("after-idle-recycle")
			return true
		})

		w.Run()
		// Before w is destroyed, so the native idle timer cannot reach it.
		setIdleRecycle(nil)
		close(stopUpdateTicker)
		// A run loop that ends without a switch request means the app is about
		// to exit. Log it with the reason, so "it just closed by itself" can be
		// told apart from a hard crash (which would leave a crash report).
		cacheDebugLog("run loop returned (switchRequested=%v) - app will %s",
			switchRequested, map[bool]string{true: "rebuild the WebView", false: "exit"}[switchRequested])
		saveWindowState(userDataDir, w.Window())
		w.Destroy()

		if !switchRequested {
			return
		}
		// Loop back within this same process and window lifecycle, and build
		// the next WebView bound to the account that is now active. This is only
		// reached when the in-place browser swap reported itself unavailable.
	}
}

// applyActiveAccountProfile points WA_DESK_PROFILE_UUID at the active account's
// profile identifier. It has to run before a browser view is created, because
// the website data store is chosen at that exact moment. An empty identifier is
// meaningful rather than a bug: it deliberately keeps the original account on
// WebKit's default data store so existing users never have to pair again.
func applyActiveAccountProfile() error {
	profileID, err := activeAccountProfileIdentifier()
	if err != nil {
		return err
	}
	if profileID == "" {
		return os.Unsetenv("WA_DESK_PROFILE_UUID")
	}
	return os.Setenv("WA_DESK_PROFILE_UUID", profileID)
}

// accountStoreGracePeriod is how long an account may legitimately exist
// without an on-disk WebKit store yet: a freshly created account has not run
// an engine, so a missing store means nothing until well past its first launch.
const accountStoreGracePeriod = 10 * time.Minute

// auditAccountWebKitStore reports when a non-default account's persistent
// WebKit store is missing at startup. The vendored engine (webview.h) silently
// falls back to an EPHEMERAL data store when both the macOS 14+ named-store
// API and the older _WKWebsiteDataStoreConfiguration SPI fail - a session that
// vanishes on every quit and reads to the user as "always back to the QR
// page". That fallback is invisible unless WA_DESK_DEBUG was set at launch, so
// surface it here instead, into wa_debug.log where users can actually find it.
// Read-only by design: this never creates, moves or deletes store material.
func auditAccountWebKitStore(profileID string) {
	if profileID == "" {
		return
	}
	root := accountWebKitStoreRoot()
	if root == "" {
		return
	}
	storeDir := filepath.Join(root, webKitStoreDirName(profileID))
	if _, err := os.Stat(storeDir); err == nil || !os.IsNotExist(err) {
		return
	}
	registry, err := loadAccountRegistry()
	if err != nil {
		return
	}
	for _, account := range registry.Accounts {
		if account.ID != profileID {
			continue
		}
		if time.Since(account.CreatedAt) < accountStoreGracePeriod {
			return
		}
		cacheDebugLog("account %q: WebKit persistent store %s is missing after the account existed for %s; if this account keeps returning to the QR page, the engine fell back to an ephemeral store and no session can survive a restart",
			account.Label, storeDir, time.Since(account.CreatedAt).Round(time.Second))
		noteSessionEvent("WebKit data store for this account is missing after %s; the engine is using a temporary store, so the session will not survive a restart",
			time.Since(account.CreatedAt).Round(time.Second))
		return
	}
}

// swapBrowserToActiveAccount rebuilds the WebView's browser view in place for
// whichever account is now active. The native window, its delegate, the app
// delegate, the menu bar, the status item and the running NSApplication main
// loop are all reused and never torn down, so an account switch reads as an
// in-page reload rather than the visible close-and-reopen of an app restart.
//
// Only the browser view is replaced. The native WKUserContentController is
// carried across, so every registered JS binding and the injected init script
// keep working without being re-registered here.
//
// Returns false when the native swap is unavailable, which lets the caller fall
// back to rebuilding the entire WebView.
func swapBrowserToActiveAccount(w webview.WebView) bool {
	if err := applyActiveAccountProfile(); err != nil {
		log.Printf("unable to select account profile: %v", err)
		return false
	}
	if C.webview_recreate_browser_active() == 0 {
		log.Printf("native browser swap unavailable; rebuilding the WebView")
		return false
	}
	// The replacement WKWebView is brand new, so the native tweaks that live on
	// the view itself - custom user agent, media playback policy, layer settings
	// - and the cached pointer used by the memory purge must be re-applied.
	// Without the Chrome user agent WhatsApp Web refuses to serve the app shell.
	cua := C.CString(activeMacUserAgent)
	C.setWKWebViewUserAgentAndMedia(w.Window(), cua)
	reportProxyApplyDarwin()
	C.free(unsafe.Pointer(cua))
	cacheDebugLog("account switch: profile=%s", os.Getenv("WA_DESK_PROFILE_UUID"))
	// The fresh view starts blank; load WhatsApp Web into it. The carried-over
	// init script and bindings are already installed, so no re-bind is needed.
	w.Navigate(appURL)
	return true
}

// applyProxySettingDarwin hands the saved proxy to the native layer; it takes
// effect on the next WebView created (startup, or an account swap). A change
// in Settings therefore applies after a restart, as on Windows.
func applyProxySettingDarwin() {
	scheme, host, port, ok := proxyParts(getProxySetting())
	kind := C.int(0)
	if ok {
		switch scheme {
		case "socks5":
			kind = 1
		case "http":
			kind = 2
		}
	}
	if kind == 0 {
		C.whatsappDeskSetProxy(nil, nil, 0)
		return
	}
	if C.whatsappDeskProxySupported() == 0 {
		cacheDebugLog("proxy: %s is saved but needs macOS 14 or newer; connecting directly", scheme)
		C.whatsappDeskSetProxy(nil, nil, 0)
		return
	}
	chost := C.CString(host)
	cport := C.CString(port)
	defer C.free(unsafe.Pointer(chost))
	defer C.free(unsafe.Pointer(cport))
	C.whatsappDeskSetProxy(chost, cport, kind)
	cacheDebugLog("proxy: configured %s://%s:%s", scheme, host, port)
}

// reportProxyApplyDarwin logs what actually happened when the proxy was
// installed on the view just created. A saved proxy that could not be
// installed leaves WhatsApp on a direct connection; that used to be invisible
// because the only log line was written before the attempt.
func reportProxyApplyDarwin() {
	switch state := C.whatsappDeskProxyApplyState(); {
	case state > 0:
		cacheDebugLog("proxy: applied to this view")
	case state < 0:
		cacheDebugLog("proxy: could NOT be applied to this view; WhatsApp is connecting DIRECTLY")
		noteSessionEvent("the saved proxy could not be applied; WhatsApp is connecting directly")
	}
}
