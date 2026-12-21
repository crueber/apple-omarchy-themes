#import <Cocoa/Cocoa.h>
#import <CoreGraphics/CoreGraphics.h>
#import <math.h>
#import <stdlib.h>
#import <unistd.h>

#import "bridge.h"

extern void om_wallpaper_set_power_policy(bool pauseOnLowPowerMode, bool pauseOnBattery);
extern void om_wallpaper_manager_init(void);
extern void om_wallpaper_manager_shutdown(void);

enum {
    kOMGridCols = 24,
    kOMGridRows = 16,
    kOMTotalCells = kOMGridCols * kOMGridRows
};

// Computes percentage of main display uncovered by layer-0 windows.
// IMPORTANT: Never accesses kCGWindowName or calls CGRequestScreenCaptureAccess().
static int om_compute_uncovered_pct(void) {
    CGRect mainBounds = CGDisplayBounds(CGMainDisplayID());
    if (CGRectIsEmpty(mainBounds) || mainBounds.size.width <= 0 || mainBounds.size.height <= 0) {
        return 100;
    }

    CFArrayRef windowList = CGWindowListCopyWindowInfo(
        kCGWindowListOptionOnScreenOnly | kCGWindowListExcludeDesktopElements,
        kCGNullWindowID
    );
    if (!windowList) {
        return 100;
    }

    bool covered[kOMTotalCells] = {false};
    int coveredCount = 0;
    pid_t selfPID = getpid();
    double cellW = mainBounds.size.width / (double)kOMGridCols;
    double cellH = mainBounds.size.height / (double)kOMGridRows;

    CFIndex count = CFArrayGetCount(windowList);
    for (CFIndex i = 0; i < count && coveredCount < kOMTotalCells; i++) {
        CFDictionaryRef info = (CFDictionaryRef)CFArrayGetValueAtIndex(windowList, i);
        if (!info || CFGetTypeID(info) != CFDictionaryGetTypeID()) {
            continue;
        }

        // Layer filter: only normal application windows (layer == 0).
        CFNumberRef layerRef = (CFNumberRef)CFDictionaryGetValue(info, kCGWindowLayer);
        int layer = -1;
        if (!layerRef || !CFNumberGetValue(layerRef, kCFNumberIntType, &layer) || layer != 0) {
            continue;
        }

        // Alpha filter: ignore transparent/invisible windows.
        CFNumberRef alphaRef = (CFNumberRef)CFDictionaryGetValue(info, kCGWindowAlpha);
        double alpha = 1.0;
        if (alphaRef) {
            CFNumberGetValue(alphaRef, kCFNumberDoubleType, &alpha);
        }
        if (alpha <= 0.05) {
            continue;
        }

        // Ignore our own app's windows.
        CFNumberRef pidRef = (CFNumberRef)CFDictionaryGetValue(info, kCGWindowOwnerPID);
        int pid = -1;
        if (pidRef && CFNumberGetValue(pidRef, kCFNumberIntType, &pid) && pid == selfPID) {
            continue;
        }

        // Bounds filter (Quartz coordinates, same space as CGDisplayBounds).
        CFDictionaryRef boundsDict = (CFDictionaryRef)CFDictionaryGetValue(info, kCGWindowBounds);
        CGRect bounds = CGRectZero;
        if (!boundsDict || !CGRectMakeWithDictionaryRepresentation(boundsDict, &bounds)) {
            continue;
        }
        if (bounds.size.width < 120.0 || bounds.size.height < 80.0) {
            continue;
        }

        CGRect clipped = CGRectIntersection(bounds, mainBounds);
        if (CGRectIsNull(clipped) || CGRectIsEmpty(clipped)) {
            continue;
        }

        int x0 = (int)floor((CGRectGetMinX(clipped) - mainBounds.origin.x) / cellW);
        int x1 = (int)ceil((CGRectGetMaxX(clipped) - mainBounds.origin.x) / cellW);
        int y0 = (int)floor((CGRectGetMinY(clipped) - mainBounds.origin.y) / cellH);
        int y1 = (int)ceil((CGRectGetMaxY(clipped) - mainBounds.origin.y) / cellH);

        if (x0 < 0) x0 = 0;
        if (y0 < 0) y0 = 0;
        if (x1 > kOMGridCols) x1 = kOMGridCols;
        if (y1 > kOMGridRows) y1 = kOMGridRows;

        for (int y = y0; y < y1; y++) {
            int rowOffset = y * kOMGridCols;
            for (int x = x0; x < x1; x++) {
                int idx = rowOffset + x;
                if (!covered[idx]) {
                    covered[idx] = true;
                    coveredCount++;
                }
            }
        }
    }

    CFRelease(windowList);

    int uncoveredPct = (int)lround(((double)(kOMTotalCells - coveredCount) * 100.0) / (double)kOMTotalCells);
    if (uncoveredPct < 0) uncoveredPct = 0;
    if (uncoveredPct > 100) uncoveredPct = 100;
    return uncoveredPct;
}

@interface OMDesktopMonitor : NSObject

@property (nonatomic, assign) BOOL initialized;
@property (nonatomic, assign) OMMonitorConfig config;
@property (nonatomic, assign) BOOL systemActive;

@property (nonatomic, assign) BOOL wasCovered;
@property (nonatomic, assign) CFAbsoluteTime lastRevealTriggerTime;
@property (nonatomic, assign) BOOL hasLastOcclusion;
@property (nonatomic, assign) BOOL lastNotifiedOccluded;
@property (nonatomic, assign) BOOL hasLastCoverage;
@property (nonatomic, assign) int lastEmittedUncovered;
@property (nonatomic, assign) BOOL lastEmittedOccluded;

@property (nonatomic, strong) NSTimer *coverageTimer;
@property (nonatomic, strong) NSMutableArray<id> *workspaceObservers;
@property (nonatomic, strong) NSMutableArray<id> *distributedObservers;

@end

@implementation OMDesktopMonitor

+ (instancetype)shared {
    static OMDesktopMonitor *instance = nil;
    static dispatch_once_t onceToken;
    dispatch_once(&onceToken, ^{
        instance = [[OMDesktopMonitor alloc] init];
    });
    return instance;
}

- (instancetype)init {
    self = [super init];
    if (self) {
        _systemActive = YES;
        _workspaceObservers = [NSMutableArray array];
        _distributedObservers = [NSMutableArray array];
        _config.onWake = true;
        _config.onUnlock = true;
        _config.onSessionActive = true;
        _config.onSpaceSwitch = false;
        _config.onDesktopReveal = true;
        _config.revealThresholdPct = 60;
        _config.cooldownSeconds = 10;
        _config.pauseWhenOccluded = true;
        _config.pauseOnLowPowerMode = true;
        _config.pauseOnBattery = false;
    }
    return self;
}

- (void)startOnMain {
    if (self.initialized) {
        return;
    }
    self.initialized = YES;
    self.systemActive = YES;

    NSNotificationCenter *wsNC = [[NSWorkspace sharedWorkspace] notificationCenter];
    NSDistributedNotificationCenter *distNC = [NSDistributedNotificationCenter defaultCenter];
    __weak typeof(self) weakSelf = self;

    [self addWorkspaceObserver:wsNC name:NSWorkspaceScreensDidWakeNotification block:^(NSNotification *note) {
        (void)note;
        __strong typeof(self) s = weakSelf;
        if (!s) return;
        [s handleSystemActiveChangedOnMain:YES];
        if (s.config.onWake) {
            omGoOnTriggerEvent((char *)"wake", om_compute_uncovered_pct());
        }
    }];

    [self addWorkspaceObserver:wsNC name:NSWorkspaceScreensDidSleepNotification block:^(NSNotification *note) {
        (void)note;
        __strong typeof(self) s = weakSelf;
        if (!s) return;
        [s handleSystemActiveChangedOnMain:NO];
    }];

    [self addWorkspaceObserver:wsNC name:NSWorkspaceWillSleepNotification block:^(NSNotification *note) {
        (void)note;
        __strong typeof(self) s = weakSelf;
        if (!s) return;
        [s handleSystemActiveChangedOnMain:NO];
    }];

    [self addWorkspaceObserver:wsNC name:NSWorkspaceDidWakeNotification block:^(NSNotification *note) {
        (void)note;
        __strong typeof(self) s = weakSelf;
        if (!s) return;
        [s handleSystemActiveChangedOnMain:YES];
    }];

    [self addWorkspaceObserver:wsNC name:NSWorkspaceSessionDidBecomeActiveNotification block:^(NSNotification *note) {
        (void)note;
        __strong typeof(self) s = weakSelf;
        if (!s) return;
        [s handleSystemActiveChangedOnMain:YES];
        if (s.config.onSessionActive) {
            omGoOnTriggerEvent((char *)"session", om_compute_uncovered_pct());
        }
    }];

    [self addWorkspaceObserver:wsNC name:NSWorkspaceSessionDidResignActiveNotification block:^(NSNotification *note) {
        (void)note;
        __strong typeof(self) s = weakSelf;
        if (!s) return;
        [s handleSystemActiveChangedOnMain:NO];
    }];

    [self addWorkspaceObserver:wsNC name:NSWorkspaceActiveSpaceDidChangeNotification block:^(NSNotification *note) {
        (void)note;
        __strong typeof(self) s = weakSelf;
        if (!s) return;
        om_wallpaper_on_space_change();
        int uncovered = [s evaluateCoverageOnMain];
        if (s.config.onSpaceSwitch) {
            omGoOnTriggerEvent((char *)"space", uncovered);
        }
    }];

    NSArray<NSNotificationName> *appEvents = @[
        NSWorkspaceDidActivateApplicationNotification,
        NSWorkspaceDidHideApplicationNotification,
        NSWorkspaceDidTerminateApplicationNotification,
    ];
    for (NSNotificationName name in appEvents) {
        [self addWorkspaceObserver:wsNC name:name block:^(NSNotification *note) {
            (void)note;
            __strong typeof(self) s = weakSelf;
            if (!s || !s.systemActive) return;
            [s evaluateCoverageOnMain];
        }];
    }

    [self addDistributedObserver:distNC name:@"com.apple.screenIsLocked" block:^(NSNotification *note) {
        (void)note;
        __strong typeof(self) s = weakSelf;
        if (!s) return;
        [s handleSystemActiveChangedOnMain:NO];
    }];

    [self addDistributedObserver:distNC name:@"com.apple.screenIsUnlocked" block:^(NSNotification *note) {
        (void)note;
        __strong typeof(self) s = weakSelf;
        if (!s) return;
        [s handleSystemActiveChangedOnMain:YES];
        if (s.config.onUnlock) {
            omGoOnTriggerEvent((char *)"unlock", om_compute_uncovered_pct());
        }
    }];

    [self startTimerOnMain];
    [self evaluateCoverageOnMain];
}

- (void)addWorkspaceObserver:(NSNotificationCenter *)nc
                        name:(NSNotificationName)name
                       block:(void (^)(NSNotification *))block {
    id obs = [nc addObserverForName:name object:nil queue:[NSOperationQueue mainQueue] usingBlock:block];
    if (obs) {
        [self.workspaceObservers addObject:obs];
    }
}

- (void)addDistributedObserver:(NSDistributedNotificationCenter *)nc
                          name:(NSNotificationName)name
                         block:(void (^)(NSNotification *))block {
    id obs = [nc addObserverForName:name object:nil queue:[NSOperationQueue mainQueue] usingBlock:block];
    if (obs) {
        [self.distributedObservers addObject:obs];
    }
}

- (void)stopOnMain {
    [self stopTimerOnMain];

    NSNotificationCenter *wsNC = [[NSWorkspace sharedWorkspace] notificationCenter];
    for (id obs in self.workspaceObservers) {
        [wsNC removeObserver:obs];
    }
    [self.workspaceObservers removeAllObjects];

    NSDistributedNotificationCenter *distNC = [NSDistributedNotificationCenter defaultCenter];
    for (id obs in self.distributedObservers) {
        [distNC removeObserver:obs];
    }
    [self.distributedObservers removeAllObjects];

    self.initialized = NO;
}

- (void)startTimerOnMain {
    if (self.coverageTimer || !self.systemActive) {
        return;
    }
    __weak typeof(self) weakSelf = self;
    self.coverageTimer = [NSTimer timerWithTimeInterval:0.45
                                                repeats:YES
                                                  block:^(NSTimer * _Nonnull timer) {
        (void)timer;
        __strong typeof(self) s = weakSelf;
        if (!s || !s.systemActive) return;
        [s evaluateCoverageOnMain];
    }];
    [[NSRunLoop mainRunLoop] addTimer:self.coverageTimer forMode:NSRunLoopCommonModes];
}

- (void)stopTimerOnMain {
    if (self.coverageTimer) {
        [self.coverageTimer invalidate];
        self.coverageTimer = nil;
    }
}

- (void)handleSystemActiveChangedOnMain:(BOOL)active {
    self.systemActive = active;
    om_wallpaper_notify_system_active(active ? true : false);
    if (active) {
        [self startTimerOnMain];
        [self evaluateCoverageOnMain];
    } else {
        [self stopTimerOnMain];
    }
}

- (int)evaluateCoverageOnMain {
    int uncovered = om_compute_uncovered_pct();
    BOOL occluded = (uncovered <= 3);

    int revealThreshold = self.config.revealThresholdPct;
    if (revealThreshold < 1) revealThreshold = 1;
    if (revealThreshold > 100) revealThreshold = 100;

    int coveredThreshold = revealThreshold - 20;
    if (coveredThreshold < 15) {
        coveredThreshold = 15;
    }

    if (uncovered < coveredThreshold) {
        self.wasCovered = YES;
    } else if (self.wasCovered && uncovered >= revealThreshold) {
        CFAbsoluteTime now = CFAbsoluteTimeGetCurrent();
        double cooldown = self.config.cooldownSeconds > 0 ? (double)self.config.cooldownSeconds : 0.0;
        if ((now - self.lastRevealTriggerTime) >= cooldown) {
            self.wasCovered = NO;
            self.lastRevealTriggerTime = now;
            if (self.config.onDesktopReveal) {
                omGoOnTriggerEvent((char *)"desktop-reveal", uncovered);
            }
        }
    }

    BOOL shouldPauseOccluded = (self.config.pauseWhenOccluded && occluded);
    if (!self.hasLastOcclusion || shouldPauseOccluded != self.lastNotifiedOccluded) {
        self.hasLastOcclusion = YES;
        self.lastNotifiedOccluded = shouldPauseOccluded;
        om_wallpaper_notify_occlusion(shouldPauseOccluded ? true : false);
    }

    if (!self.hasLastCoverage || abs(uncovered - self.lastEmittedUncovered) >= 4 || occluded != self.lastEmittedOccluded) {
        self.hasLastCoverage = YES;
        self.lastEmittedUncovered = uncovered;
        self.lastEmittedOccluded = occluded;
        omGoOnCoverageChanged(uncovered, occluded ? true : false);
    }

    return uncovered;
}

- (void)updateConfigOnMain:(OMMonitorConfig)cfg {
    self.config = cfg;
    om_wallpaper_set_power_policy(cfg.pauseOnLowPowerMode, cfg.pauseOnBattery);
    if (self.initialized) {
        [self evaluateCoverageOnMain];
    }
}

@end

void om_engine_init(void) {
    om_wallpaper_manager_init();
    dispatch_async(dispatch_get_main_queue(), ^{
        [[OMDesktopMonitor shared] startOnMain];
    });
}

void om_engine_shutdown(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        [[OMDesktopMonitor shared] stopOnMain];
    });
    om_wallpaper_manager_shutdown();
}

void om_monitor_update_config(OMMonitorConfig cfg) {
    dispatch_async(dispatch_get_main_queue(), ^{
        [[OMDesktopMonitor shared] updateConfigOnMain:cfg];
    });
}

int om_monitor_current_uncovered_pct(void) {
    return om_compute_uncovered_pct();
}
