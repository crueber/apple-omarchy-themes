#import <Cocoa/Cocoa.h>
#import <AVFoundation/AVFoundation.h>
#import <CoreGraphics/CoreGraphics.h>
#import <CoreMedia/CoreMedia.h>
#import <IOKit/ps/IOPowerSources.h>
#import <IOKit/ps/IOPSKeys.h>
#import <QuartzCore/QuartzCore.h>
#import <stdatomic.h>
#import <stdlib.h>
#import <string.h>

#import "bridge.h"

static void om_wm_emit_playback(BOOL playing, BOOL paused, const char *phase) {
    omGoOnPlaybackStateChanged(playing ? true : false,
                               paused ? true : false,
                               (char *)(phase ? phase : "idle"));
}

static NSString *om_nsstring_from_cstr(const char *s) {
    if (!s || s[0] == '\0') {
        return nil;
    }
    return [NSString stringWithUTF8String:s];
}

static NSString *om_screen_key(NSScreen *screen, NSUInteger index) {
    NSDictionary *desc = screen.deviceDescription;
    id num = desc[@"NSScreenNumber"];
    if ([num isKindOfClass:[NSNumber class]]) {
        return [NSString stringWithFormat:@"%u", [(NSNumber *)num unsignedIntValue]];
    }
    return [NSString stringWithFormat:@"%lu", (unsigned long)index];
}

static CGDirectDisplayID om_screen_display_id(NSScreen *screen) {
    id num = screen.deviceDescription[@"NSScreenNumber"];
    if ([num isKindOfClass:[NSNumber class]]) {
        return (CGDirectDisplayID)[(NSNumber *)num unsignedIntValue];
    }
    return kCGNullDirectDisplay;
}

static BOOL om_is_on_battery(void) {
    CFTypeRef info = IOPSCopyPowerSourcesInfo();
    if (!info) {
        return NO;
    }
    CFStringRef type = IOPSGetProvidingPowerSourceType(info);
    BOOL onBattery = (type != NULL && CFEqual(type, CFSTR(kIOPSBatteryPowerValue)));
    CFRelease(info);
    return onBattery;
}

static BOOL om_is_low_power_mode(void) {
    return [[NSProcessInfo processInfo] isLowPowerModeEnabled];
}

static void om_wm_power_source_callback(void *context);

static void om_wm_run_main_sync_if_running(dispatch_block_t block) {
    if ([NSThread isMainThread]) {
        block();
        return;
    }
    if (NSApp != nil && [NSApp isRunning]) {
        dispatch_sync(dispatch_get_main_queue(), block);
        return;
    }
    // Headless / go test process without an active NSApplication runloop:
    // avoid deadlocking on the main queue.
    block();
}

@interface OMDesktopWindow : NSWindow
@end

@implementation OMDesktopWindow

- (BOOL)canBecomeKeyWindow {
    return NO;
}

- (BOOL)canBecomeMainWindow {
    return NO;
}

@end

@interface OMWallpaperWindowState : NSObject
@property (nonatomic, strong) OMDesktopWindow *window;
@property (nonatomic, strong) NSView *rootView;
@property (nonatomic, strong) CALayer *posterLayer;
@property (nonatomic, strong) AVPlayerLayer *loopLayer;
@property (nonatomic, strong) AVPlayerLayer *introLayer;
@property (nonatomic, assign) CGDirectDisplayID displayID;
@end

@implementation OMWallpaperWindowState
@end

@interface OMWallpaperManager : NSObject

@property (nonatomic, strong) NSMutableArray<OMWallpaperWindowState *> *windowStates;
@property (nonatomic, assign) BOOL initialized;
@property (nonatomic, assign) BOOL hasConfig;

@property (nonatomic, assign) OMWallMode wallMode;
@property (nonatomic, copy) NSString *stillPath;
@property (nonatomic, copy) NSString *introPath;
@property (nonatomic, copy) NSString *loopPath;
@property (nonatomic, assign) BOOL behindWidgets;
@property (nonatomic, strong) NSURL *desiredStaticURL;
@property (nonatomic, strong) id posterCGImage;

@property (nonatomic, strong) AVQueuePlayer *loopPlayer;
@property (nonatomic, strong) AVPlayerLooper *loopLooper;
@property (nonatomic, strong) AVPlayerItem *loopTemplateItem;

@property (nonatomic, strong) AVPlayer *introPlayer;
@property (nonatomic, strong) AVPlayerItem *introItem;
@property (nonatomic, strong) id introBoundaryObserver;
@property (nonatomic, strong) id introEndObserver;
@property (nonatomic, assign) NSUInteger introRunID;

@property (nonatomic, strong) id screenParamsObserver;
@property (nonatomic, strong) id powerStateObserver;
@property (nonatomic, assign) CFRunLoopSourceRef powerSourceRunLoopSource;

@property (nonatomic, assign) BOOL userPaused;
@property (nonatomic, assign) BOOL occluded;
@property (nonatomic, assign) BOOL systemActive;
@property (nonatomic, assign) BOOL powerPaused;
@property (nonatomic, assign) BOOL pauseOnLowPowerMode;
@property (nonatomic, assign) BOOL pauseOnBattery;
@property (nonatomic, assign) BOOL isPlayingIntro;
@property (nonatomic, assign) BOOL introCompleted;

@end

static _Atomic bool gEffectivePaused = false;

@implementation OMWallpaperManager

+ (instancetype)shared {
    static OMWallpaperManager *instance = nil;
    static dispatch_once_t onceToken;
    dispatch_once(&onceToken, ^{
        instance = [[OMWallpaperManager alloc] init];
    });
    return instance;
}

- (instancetype)init {
    self = [super init];
    if (self) {
        _windowStates = [NSMutableArray array];
        _systemActive = YES;
        _behindWidgets = NO;
    }
    return self;
}

- (void)ensureInitializedOnMain {
    if (self.initialized) {
        return;
    }
    self.initialized = YES;

    __weak typeof(self) weakSelf = self;
    NSNotificationCenter *nc = [NSNotificationCenter defaultCenter];

    self.screenParamsObserver = [nc addObserverForName:NSApplicationDidChangeScreenParametersNotification
                                                object:nil
                                                 queue:[NSOperationQueue mainQueue]
                                            usingBlock:^(NSNotification * _Nonnull note) {
        (void)note;
        __strong typeof(self) strongSelf = weakSelf;
        if (!strongSelf || !strongSelf.hasConfig) {
            return;
        }
        [strongSelf rebuildWindowsOnMain];
    }];

    self.powerStateObserver = [nc addObserverForName:NSProcessInfoPowerStateDidChangeNotification
                                              object:nil
                                               queue:[NSOperationQueue mainQueue]
                                          usingBlock:^(NSNotification * _Nonnull note) {
        (void)note;
        __strong typeof(self) strongSelf = weakSelf;
        if (!strongSelf) {
            return;
        }
        [strongSelf refreshPowerStateAndPlaybackOnMain];
    }];

    if (!self.powerSourceRunLoopSource) {
        self.powerSourceRunLoopSource = IOPSNotificationCreateRunLoopSource(
            om_wm_power_source_callback,
            (__bridge void *)self
        );
        if (self.powerSourceRunLoopSource) {
            CFRunLoopAddSource(CFRunLoopGetMain(), self.powerSourceRunLoopSource, kCFRunLoopCommonModes);
        }
    }

    [self evaluatePowerPausedOnMain];
}

- (void)shutdownOnMain {
    [self clearOverlayOnMain];

    NSNotificationCenter *nc = [NSNotificationCenter defaultCenter];
    if (self.screenParamsObserver) {
        [nc removeObserver:self.screenParamsObserver];
        self.screenParamsObserver = nil;
    }
    if (self.powerStateObserver) {
        [nc removeObserver:self.powerStateObserver];
        self.powerStateObserver = nil;
    }
    if (self.powerSourceRunLoopSource) {
        CFRunLoopRemoveSource(CFRunLoopGetMain(), self.powerSourceRunLoopSource, kCFRunLoopCommonModes);
        CFRelease(self.powerSourceRunLoopSource);
        self.powerSourceRunLoopSource = NULL;
    }
    self.initialized = NO;
}

- (BOOL)isEffectivelyPausedOnMain {
    return self.userPaused || self.occluded || !self.systemActive || self.powerPaused;
}

- (BOOL)evaluatePowerPausedOnMain {
    BOOL shouldPause = NO;
    if (self.pauseOnLowPowerMode && om_is_low_power_mode()) {
        shouldPause = YES;
    }
    if (self.pauseOnBattery && om_is_on_battery()) {
        shouldPause = YES;
    }
    BOOL changed = (shouldPause != self.powerPaused);
    self.powerPaused = shouldPause;
    return changed;
}

- (void)syncEffectivePausedAtomicOnMain {
    atomic_store(&gEffectivePaused, [self isEffectivelyPausedOnMain] ? true : false);
}

- (void)setPowerFlagsLowPower:(BOOL)lowPower battery:(BOOL)battery {
    self.pauseOnLowPowerMode = lowPower;
    self.pauseOnBattery = battery;
    [self refreshPowerStateAndPlaybackOnMain];
}

- (void)refreshPowerStateAndPlaybackOnMain {
    [self evaluatePowerPausedOnMain];
    [self applyEffectivePlaybackStateOnMain];
}

- (void)removeIntroObserversOnMain {
    if (self.introBoundaryObserver && self.introPlayer) {
        [self.introPlayer removeTimeObserver:self.introBoundaryObserver];
    }
    self.introBoundaryObserver = nil;

    if (self.introEndObserver) {
        [[NSNotificationCenter defaultCenter] removeObserver:self.introEndObserver];
        self.introEndObserver = nil;
    }
}

- (void)teardownIntroPlayerOnMain {
    self.introRunID++;
    [self removeIntroObserversOnMain];
    if (self.introPlayer) {
        [self.introPlayer pause];
        [self.introPlayer replaceCurrentItemWithPlayerItem:nil];
    }
    self.introItem = nil;
    self.introPlayer = nil;
    self.isPlayingIntro = NO;
    self.introCompleted = NO;
}

- (void)teardownLoopPlayerOnMain {
    if (self.loopLooper) {
        [self.loopLooper disableLooping];
        self.loopLooper = nil;
    }
    if (self.loopPlayer) {
        [self.loopPlayer pause];
        [self.loopPlayer replaceCurrentItemWithPlayerItem:nil];
    }
    self.loopTemplateItem = nil;
    self.loopPlayer = nil;
}

- (void)destroyWindowsOnMain {
    for (OMWallpaperWindowState *state in self.windowStates) {
        state.loopLayer.player = nil;
        state.introLayer.player = nil;
        [state.window orderOut:nil];
        [state.window close];
    }
    [self.windowStates removeAllObjects];
}

- (void)loadPosterImageOnMain {
    self.posterCGImage = nil;
    if (!self.stillPath || self.stillPath.length == 0) {
        return;
    }
    NSImage *image = [[NSImage alloc] initWithContentsOfFile:self.stillPath];
    if (!image) {
        return;
    }
    CGImageRef cgImg = [image CGImageForProposedRect:NULL context:nil hints:nil];
    if (cgImg) {
        self.posterCGImage = (__bridge id)cgImg;
    } else {
        self.posterCGImage = image;
    }
}

- (void)setupPlayersOnMain {
    [self teardownIntroPlayerOnMain];
    [self teardownLoopPlayerOnMain];

    BOOL wantsLoop = (self.wallMode == OM_WALL_LOOP || self.wallMode == OM_WALL_INTRO_LOOP);
    BOOL wantsIntro = (self.wallMode == OM_WALL_INTRO || self.wallMode == OM_WALL_INTRO_LOOP);

    if (wantsLoop && self.loopPath && self.loopPath.length > 0 &&
        [[NSFileManager defaultManager] fileExistsAtPath:self.loopPath]) {
        NSURL *loopURL = [NSURL fileURLWithPath:self.loopPath];
        AVAsset *asset = [AVAsset assetWithURL:loopURL];
        AVPlayerItem *templateItem = [AVPlayerItem playerItemWithAsset:asset];
        AVQueuePlayer *queuePlayer = [[AVQueuePlayer alloc] init];
        queuePlayer.muted = YES;
        queuePlayer.preventsDisplaySleepDuringVideoPlayback = NO;
        queuePlayer.actionAtItemEnd = AVPlayerActionAtItemEndNone;

        self.loopTemplateItem = templateItem;
        self.loopPlayer = queuePlayer;
        self.loopLooper = [AVPlayerLooper playerLooperWithPlayer:queuePlayer templateItem:templateItem];
    }

    if (wantsIntro && self.introPath && self.introPath.length > 0 &&
        [[NSFileManager defaultManager] fileExistsAtPath:self.introPath]) {
        NSURL *introURL = [NSURL fileURLWithPath:self.introPath];
        AVPlayerItem *item = [AVPlayerItem playerItemWithURL:introURL];
        AVPlayer *player = [AVPlayer playerWithPlayerItem:item];
        player.muted = YES;
        player.preventsDisplaySleepDuringVideoPlayback = NO;
        player.actionAtItemEnd = AVPlayerActionAtItemEndPause;

        self.introItem = item;
        self.introPlayer = player;
    }
}

- (NSInteger)overlayWindowLevel {
    if (self.behindWidgets) {
        return CGWindowLevelForKey(kCGDesktopWindowLevelKey);
    }
    return CGWindowLevelForKey(kCGDesktopIconWindowLevelKey) - 1;
}

- (void)rebuildWindowsOnMain {
    [self destroyWindowsOnMain];

    if (!self.hasConfig || self.wallMode == OM_WALL_STATIC) {
        return;
    }

    NSArray<NSScreen *> *screens = [NSScreen screens];
    NSInteger level = [self overlayWindowLevel];

    [CATransaction begin];
    [CATransaction setDisableActions:YES];

    for (NSScreen *screen in screens) {
        NSRect frame = screen.frame;
        OMDesktopWindow *window = [[OMDesktopWindow alloc]
            initWithContentRect:frame
                      styleMask:NSWindowStyleMaskBorderless
                        backing:NSBackingStoreBuffered
                          defer:NO
                         screen:screen];
        [window setFrame:frame display:NO];
        window.level = level;
        window.collectionBehavior =
            NSWindowCollectionBehaviorCanJoinAllSpaces |
            NSWindowCollectionBehaviorStationary |
            NSWindowCollectionBehaviorIgnoresCycle |
            NSWindowCollectionBehaviorFullScreenNone;
        window.ignoresMouseEvents = YES;
        window.opaque = YES;
        window.hasShadow = NO;
        window.backgroundColor = [NSColor blackColor];
        window.canHide = NO;
        window.releasedWhenClosed = NO;

        NSView *rootView = [[NSView alloc] initWithFrame:NSMakeRect(0, 0, frame.size.width, frame.size.height)];
        rootView.wantsLayer = YES;
        rootView.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
        rootView.layer.backgroundColor = [[NSColor blackColor] CGColor];
        rootView.layer.masksToBounds = YES;
        window.contentView = rootView;

        CGRect layerBounds = rootView.bounds;

        // Bottom: poster still image layer
        CALayer *posterLayer = [CALayer layer];
        posterLayer.frame = layerBounds;
        posterLayer.contentsGravity = kCAGravityResizeAspectFill;
        posterLayer.masksToBounds = YES;
        posterLayer.contents = self.posterCGImage;
        [rootView.layer addSublayer:posterLayer];

        // Middle: seamless ambient loop layer
        AVPlayerLayer *loopLayer = [AVPlayerLayer playerLayerWithPlayer:self.loopPlayer];
        loopLayer.frame = layerBounds;
        loopLayer.videoGravity = AVLayerVideoGravityResizeAspectFill;
        loopLayer.masksToBounds = YES;
        loopLayer.opacity = (self.loopPlayer != nil) ? 1.0f : 0.0f;
        loopLayer.hidden = (self.loopPlayer == nil);
        [rootView.layer addSublayer:loopLayer];

        // Top: intro layer
        AVPlayerLayer *introLayer = [AVPlayerLayer playerLayerWithPlayer:self.introPlayer];
        introLayer.frame = layerBounds;
        introLayer.videoGravity = AVLayerVideoGravityResizeAspectFill;
        introLayer.masksToBounds = YES;
        introLayer.opacity = self.isPlayingIntro ? 1.0f : 0.0f;
        introLayer.hidden = (self.introPlayer == nil || !self.isPlayingIntro);
        [rootView.layer addSublayer:introLayer];

        [window orderFrontRegardless];

        OMWallpaperWindowState *state = [[OMWallpaperWindowState alloc] init];
        state.window = window;
        state.rootView = rootView;
        state.posterLayer = posterLayer;
        state.loopLayer = loopLayer;
        state.introLayer = introLayer;
        state.displayID = om_screen_display_id(screen);
        [self.windowStates addObject:state];
    }

    [CATransaction commit];
}

- (void)applyConfigWithMode:(OMWallMode)mode
                  stillPath:(NSString *)stillPath
                  introPath:(NSString *)introPath
                   loopPath:(NSString *)loopPath
              behindWidgets:(BOOL)behindWidgets {
    [self ensureInitializedOnMain];

    self.wallMode = mode;
    self.stillPath = stillPath;
    self.introPath = introPath;
    self.loopPath = loopPath;
    self.behindWidgets = behindWidgets;
    self.hasConfig = YES;
    self.introCompleted = NO;
    self.isPlayingIntro = NO;

    if (stillPath && stillPath.length > 0 && [[NSFileManager defaultManager] fileExistsAtPath:stillPath]) {
        [self setStaticAllScreensOnMain:stillPath];
    }

    if (mode == OM_WALL_STATIC) {
        [self teardownIntroPlayerOnMain];
        [self teardownLoopPlayerOnMain];
        [self destroyWindowsOnMain];
        [self syncEffectivePausedAtomicOnMain];
        om_wm_emit_playback(NO, [self isEffectivelyPausedOnMain], "static");
        return;
    }

    [self loadPosterImageOnMain];
    [self setupPlayersOnMain];
    [self rebuildWindowsOnMain];
    [self evaluatePowerPausedOnMain];
    [self syncEffectivePausedAtomicOnMain];

    BOOL effectivelyPaused = [self isEffectivelyPausedOnMain];
    if (effectivelyPaused) {
        om_wm_emit_playback(NO, YES, "paused");
        return;
    }

    if ((mode == OM_WALL_INTRO || mode == OM_WALL_INTRO_LOOP) && self.introPlayer != nil) {
        [self replayIntroOnMainWithReason:@"apply"];
    } else if (self.loopPlayer != nil) {
        [self.loopPlayer play];
        om_wm_emit_playback(YES, NO, "loop");
    } else {
        om_wm_emit_playback(NO, NO, "static");
    }
}

- (void)clearOverlayOnMain {
    [self teardownIntroPlayerOnMain];
    [self teardownLoopPlayerOnMain];
    [self destroyWindowsOnMain];
    self.hasConfig = NO;
    self.stillPath = nil;
    self.introPath = nil;
    self.loopPath = nil;
    self.posterCGImage = nil;
    self.desiredStaticURL = nil;
    [self syncEffectivePausedAtomicOnMain];
    om_wm_emit_playback(NO, NO, "idle");
}

- (void)installIntroBoundaryObserverForRunID:(NSUInteger)runID {
    if (runID != self.introRunID || !self.introPlayer || !self.introItem) {
        return;
    }
    if (self.introBoundaryObserver) {
        [self.introPlayer removeTimeObserver:self.introBoundaryObserver];
        self.introBoundaryObserver = nil;
    }
    CMTime duration = self.introItem.duration;
    if (!CMTIME_IS_NUMERIC(duration)) {
        return;
    }
    double seconds = CMTimeGetSeconds(duration);
    if (seconds <= 0.25) {
        return;
    }
    CMTime fadePoint = CMTimeSubtract(duration, CMTimeMakeWithSeconds(0.12, 600));
    NSValue *timeValue = [NSValue valueWithCMTime:fadePoint];
    __weak typeof(self) weakSelf = self;
    self.introBoundaryObserver = [self.introPlayer addBoundaryTimeObserverForTimes:@[timeValue]
                                                                             queue:dispatch_get_main_queue()
                                                                        usingBlock:^{
        __strong typeof(self) strongSelf = weakSelf;
        if (!strongSelf) {
            return;
        }
        [strongSelf handleIntroFinishedForRunID:runID];
    }];
}

- (void)handleIntroFinishedForRunID:(NSUInteger)runID {
    if (runID != self.introRunID) {
        return;
    }
    self.introRunID++;
    self.introCompleted = YES;
    self.isPlayingIntro = NO;
    [self removeIntroObserversOnMain];

    BOOL effectivelyPaused = [self isEffectivelyPausedOnMain];
    BOOL hasLoop = (self.wallMode == OM_WALL_INTRO_LOOP && self.loopPlayer != nil);

    if (hasLoop) {
        if (!effectivelyPaused) {
            [CATransaction begin];
            [CATransaction setDisableActions:YES];
            for (OMWallpaperWindowState *state in self.windowStates) {
                state.loopLayer.hidden = NO;
                state.loopLayer.opacity = 1.0f;
            }
            [CATransaction commit];
            [self.loopPlayer play];
        }

        NSUInteger postFadeRunID = self.introRunID;
        __weak typeof(self) weakSelf = self;
        [CATransaction begin];
        [CATransaction setAnimationDuration:0.18];
        [CATransaction setCompletionBlock:^{
            __strong typeof(self) strongSelf = weakSelf;
            if (!strongSelf || strongSelf.introRunID != postFadeRunID || strongSelf.isPlayingIntro) {
                return;
            }
            [CATransaction begin];
            [CATransaction setDisableActions:YES];
            for (OMWallpaperWindowState *state in strongSelf.windowStates) {
                state.introLayer.hidden = YES;
            }
            [CATransaction commit];
            if (strongSelf.introPlayer) {
                [strongSelf.introPlayer pause];
            }
        }];
        for (OMWallpaperWindowState *state in self.windowStates) {
            state.introLayer.opacity = 0.0f;
        }
        [CATransaction commit];

        om_wm_emit_playback(!effectivelyPaused, effectivelyPaused, effectivelyPaused ? "paused" : "loop");
    } else {
        [CATransaction begin];
        [CATransaction setDisableActions:YES];
        for (OMWallpaperWindowState *state in self.windowStates) {
            state.introLayer.opacity = 0.0f;
            state.introLayer.hidden = YES;
        }
        [CATransaction commit];
        if (self.introPlayer) {
            [self.introPlayer pause];
        }
        om_wm_emit_playback(NO, effectivelyPaused, effectivelyPaused ? "paused" : "static");
    }
}

- (void)replayIntroOnMainWithReason:(NSString *)reason {
    (void)reason;
    if (!self.hasConfig) {
        return;
    }
    if (self.wallMode != OM_WALL_INTRO && self.wallMode != OM_WALL_INTRO_LOOP) {
        return;
    }
    if (!self.introPlayer || !self.introItem) {
        return;
    }
    [self evaluatePowerPausedOnMain];
    [self syncEffectivePausedAtomicOnMain];
    if ([self isEffectivelyPausedOnMain]) {
        om_wm_emit_playback(NO, YES, "paused");
        return;
    }

    if (self.windowStates.count == 0) {
        [self rebuildWindowsOnMain];
    }

    [self removeIntroObserversOnMain];
    self.introRunID++;
    NSUInteger runID = self.introRunID;
    self.introCompleted = NO;
    self.isPlayingIntro = YES;

    BOOL hasLoop = (self.wallMode == OM_WALL_INTRO_LOOP && self.loopPlayer != nil);
    if (hasLoop) {
        [self.loopPlayer seekToTime:kCMTimeZero];
    }

    __weak typeof(self) weakSelf = self;
    self.introEndObserver = [[NSNotificationCenter defaultCenter]
        addObserverForName:AVPlayerItemDidPlayToEndTimeNotification
                    object:self.introItem
                     queue:[NSOperationQueue mainQueue]
                usingBlock:^(NSNotification * _Nonnull note) {
        (void)note;
        __strong typeof(self) strongSelf = weakSelf;
        if (!strongSelf) {
            return;
        }
        [strongSelf handleIntroFinishedForRunID:runID];
    }];

    CMTime duration = self.introItem.duration;
    if (CMTIME_IS_NUMERIC(duration) && CMTimeGetSeconds(duration) > 0.25) {
        [self installIntroBoundaryObserverForRunID:runID];
    } else {
        AVAsset *asset = self.introItem.asset;
        [asset loadValuesAsynchronouslyForKeys:@[@"duration"] completionHandler:^{
            dispatch_async(dispatch_get_main_queue(), ^{
                __strong typeof(self) strongSelf = weakSelf;
                if (!strongSelf || strongSelf.introRunID != runID) {
                    return;
                }
                [strongSelf installIntroBoundaryObserverForRunID:runID];
            });
        }];
    }

    [self.introPlayer seekToTime:kCMTimeZero
                 toleranceBefore:kCMTimeZero
                  toleranceAfter:kCMTimeZero
               completionHandler:^(BOOL finished) {
        dispatch_async(dispatch_get_main_queue(), ^{
            __strong typeof(self) strongSelf = weakSelf;
            if (!strongSelf || strongSelf.introRunID != runID) {
                return;
            }
            if (!finished || [strongSelf isEffectivelyPausedOnMain]) {
                strongSelf.isPlayingIntro = NO;
                om_wm_emit_playback(NO, [strongSelf isEffectivelyPausedOnMain], "paused");
                return;
            }
            [CATransaction begin];
            [CATransaction setDisableActions:YES];
            for (OMWallpaperWindowState *state in strongSelf.windowStates) {
                state.introLayer.hidden = NO;
                state.introLayer.opacity = 1.0f;
                state.loopLayer.hidden = !hasLoop;
                state.loopLayer.opacity = hasLoop ? 1.0f : 0.0f;
            }
            [CATransaction commit];

            [strongSelf.introPlayer play];
            om_wm_emit_playback(YES, NO, "intro");
        });
    }];
}

- (void)applyEffectivePlaybackStateOnMain {
    [self syncEffectivePausedAtomicOnMain];
    if (!self.hasConfig) {
        return;
    }

    BOOL paused = [self isEffectivelyPausedOnMain];
    if (paused) {
        if (self.introPlayer) {
            [self.introPlayer pause];
        }
        if (self.loopPlayer) {
            [self.loopPlayer pause];
        }
        om_wm_emit_playback(NO, YES, "paused");
        return;
    }

    if (self.wallMode == OM_WALL_STATIC) {
        om_wm_emit_playback(NO, NO, "static");
        return;
    }

    if (self.isPlayingIntro && self.introPlayer) {
        [self.introPlayer play];
        om_wm_emit_playback(YES, NO, "intro");
        return;
    }

    if ((self.wallMode == OM_WALL_LOOP || self.wallMode == OM_WALL_INTRO_LOOP) && self.loopPlayer) {
        [CATransaction begin];
        [CATransaction setDisableActions:YES];
        for (OMWallpaperWindowState *state in self.windowStates) {
            state.loopLayer.hidden = NO;
            state.loopLayer.opacity = 1.0f;
            state.introLayer.opacity = 0.0f;
            state.introLayer.hidden = YES;
        }
        [CATransaction commit];
        [self.loopPlayer play];
        om_wm_emit_playback(YES, NO, "loop");
        return;
    }

    om_wm_emit_playback(NO, NO, "static");
}

- (BOOL)setStaticAllScreensOnMain:(NSString *)imagePath {
    if (!imagePath || imagePath.length == 0) {
        return NO;
    }
    NSURL *url = [NSURL fileURLWithPath:imagePath];
    self.desiredStaticURL = url;

    NSWorkspace *ws = [NSWorkspace sharedWorkspace];
    NSArray<NSScreen *> *screens = [NSScreen screens];
    if (screens.count == 0) {
        return NO;
    }

    BOOL ok = YES;
    for (NSScreen *screen in screens) {
        NSDictionary *existing = [ws desktopImageOptionsForScreen:screen];
        NSMutableDictionary *opts = existing ? [existing mutableCopy] : [NSMutableDictionary dictionary];
        NSError *err = nil;
        if (![ws setDesktopImageURL:url forScreen:screen options:opts error:&err]) {
            ok = NO;
        }
    }
    return ok;
}

- (BOOL)setStaticByMapJSONOnMain:(NSString *)jsonMap {
    if (!jsonMap || jsonMap.length == 0) {
        return NO;
    }
    NSData *data = [jsonMap dataUsingEncoding:NSUTF8StringEncoding];
    if (!data) {
        return NO;
    }
    NSError *jsonErr = nil;
    id parsed = [NSJSONSerialization JSONObjectWithData:data options:0 error:&jsonErr];
    if (jsonErr || ![parsed isKindOfClass:[NSDictionary class]]) {
        return NO;
    }
    NSDictionary *map = (NSDictionary *)parsed;
    NSWorkspace *ws = [NSWorkspace sharedWorkspace];
    NSArray<NSScreen *> *screens = [NSScreen screens];
    if (screens.count == 0) {
        return NO;
    }

    BOOL ok = YES;
    NSUInteger index = 0;
    for (NSScreen *screen in screens) {
        NSString *key = om_screen_key(screen, index);
        NSString *fallbackKey = [NSString stringWithFormat:@"%lu", (unsigned long)index];
        id val = map[key];
        if (![val isKindOfClass:[NSString class]]) {
            val = map[fallbackKey];
        }
        if ([val isKindOfClass:[NSString class]] && [(NSString *)val length] > 0) {
            NSURL *url = [NSURL fileURLWithPath:(NSString *)val];
            NSDictionary *existing = [ws desktopImageOptionsForScreen:screen];
            NSMutableDictionary *opts = existing ? [existing mutableCopy] : [NSMutableDictionary dictionary];
            NSError *err = nil;
            if (![ws setDesktopImageURL:url forScreen:screen options:opts error:&err]) {
                ok = NO;
            }
        }
        index++;
    }
    self.desiredStaticURL = nil;
    return ok;
}

- (void)ensureStaticOnSpaceChangeOnMain {
    if (!self.desiredStaticURL) {
        return;
    }
    NSWorkspace *ws = [NSWorkspace sharedWorkspace];
    NSString *desiredPath = self.desiredStaticURL.path;
    for (NSScreen *screen in [NSScreen screens]) {
        NSURL *current = [ws desktopImageURLForScreen:screen];
        if (!current || ![current.path isEqualToString:desiredPath]) {
            NSDictionary *existing = [ws desktopImageOptionsForScreen:screen];
            NSMutableDictionary *opts = existing ? [existing mutableCopy] : [NSMutableDictionary dictionary];
            [ws setDesktopImageURL:self.desiredStaticURL forScreen:screen options:opts error:nil];
        }
    }
}

@end

static void om_wm_power_source_callback(void *context) {
    (void)context;
    dispatch_async(dispatch_get_main_queue(), ^{
        [[OMWallpaperManager shared] refreshPowerStateAndPlaybackOnMain];
    });
}

void om_wallpaper_set_power_policy(bool pauseOnLowPowerMode, bool pauseOnBattery) {
    dispatch_async(dispatch_get_main_queue(), ^{
        [[OMWallpaperManager shared] setPowerFlagsLowPower:(pauseOnLowPowerMode ? YES : NO)
                                                   battery:(pauseOnBattery ? YES : NO)];
    });
}

void om_wallpaper_manager_init(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        [[OMWallpaperManager shared] ensureInitializedOnMain];
    });
}

void om_wallpaper_manager_shutdown(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        [[OMWallpaperManager shared] shutdownOnMain];
    });
}

void om_wallpaper_apply(OMWallpaperConfig cfg) {
    OMWallMode mode = (OMWallMode)cfg.wallMode;
    NSString *still = om_nsstring_from_cstr(cfg.stillPath);
    NSString *intro = om_nsstring_from_cstr(cfg.introPath);
    NSString *loop = om_nsstring_from_cstr(cfg.loopPath);
    BOOL behindWidgets = cfg.behindWidgets ? YES : NO;

    dispatch_async(dispatch_get_main_queue(), ^{
        [[OMWallpaperManager shared] applyConfigWithMode:mode
                                               stillPath:still
                                               introPath:intro
                                                loopPath:loop
                                           behindWidgets:behindWidgets];
    });
}

void om_wallpaper_clear_overlay(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        [[OMWallpaperManager shared] clearOverlayOnMain];
    });
}

void om_wallpaper_replay_intro(const char *reason) {
    NSString *reasonStr = om_nsstring_from_cstr(reason);
    dispatch_async(dispatch_get_main_queue(), ^{
        [[OMWallpaperManager shared] replayIntroOnMainWithReason:reasonStr];
    });
}

void om_wallpaper_set_paused(bool paused) {
    dispatch_async(dispatch_get_main_queue(), ^{
        OMWallpaperManager *mgr = [OMWallpaperManager shared];
        mgr.userPaused = paused ? YES : NO;
        [mgr applyEffectivePlaybackStateOnMain];
    });
}

bool om_wallpaper_is_paused(void) {
    return atomic_load(&gEffectivePaused);
}

bool om_wallpaper_set_static_all_screens(const char *imagePath) {
    NSString *path = om_nsstring_from_cstr(imagePath);
    if (!path) {
        return false;
    }
    __block BOOL ok = NO;
    om_wm_run_main_sync_if_running(^{
        ok = [[OMWallpaperManager shared] setStaticAllScreensOnMain:path];
    });
    return ok ? true : false;
}

bool om_wallpaper_set_static_by_map(const char *jsonMap) {
    NSString *json = om_nsstring_from_cstr(jsonMap);
    if (!json) {
        return false;
    }
    __block BOOL ok = NO;
    om_wm_run_main_sync_if_running(^{
        ok = [[OMWallpaperManager shared] setStaticByMapJSONOnMain:json];
    });
    return ok ? true : false;
}

char *om_wallpaper_get_current_static(void) {
    __block char *result = NULL;
    om_wm_run_main_sync_if_running(^{
        @autoreleasepool {
            NSMutableDictionary<NSString *, NSString *> *map = [NSMutableDictionary dictionary];
            NSWorkspace *ws = [NSWorkspace sharedWorkspace];
            NSArray<NSScreen *> *screens = [NSScreen screens];
            NSUInteger index = 0;
            for (NSScreen *screen in screens) {
                NSString *key = om_screen_key(screen, index);
                NSURL *url = [ws desktopImageURLForScreen:screen];
                if (url) {
                    NSString *path = url.isFileURL ? url.path : url.absoluteString;
                    if (path && path.length > 0) {
                        map[key] = path;
                    }
                }
                index++;
            }
            NSError *err = nil;
            NSData *data = [NSJSONSerialization dataWithJSONObject:map options:0 error:&err];
            if (!err && data) {
                NSString *json = [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding];
                if (json) {
                    result = strdup([json UTF8String]);
                }
            }
        }
    });
    if (!result) {
        result = strdup("{}");
    }
    return result;
}

void om_wallpaper_notify_occlusion(bool occluded) {
    dispatch_async(dispatch_get_main_queue(), ^{
        OMWallpaperManager *mgr = [OMWallpaperManager shared];
        BOOL val = occluded ? YES : NO;
        if (mgr.occluded != val) {
            mgr.occluded = val;
            [mgr applyEffectivePlaybackStateOnMain];
        }
    });
}

void om_wallpaper_notify_system_active(bool active) {
    dispatch_async(dispatch_get_main_queue(), ^{
        OMWallpaperManager *mgr = [OMWallpaperManager shared];
        BOOL val = active ? YES : NO;
        if (mgr.systemActive != val) {
            mgr.systemActive = val;
            [mgr applyEffectivePlaybackStateOnMain];
        }
    });
}

void om_wallpaper_on_space_change(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        [[OMWallpaperManager shared] ensureStaticOnSpaceChangeOnMain];
    });
}
