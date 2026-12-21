#import <Cocoa/Cocoa.h>
#import <CoreFoundation/CoreFoundation.h>
#import <ServiceManagement/ServiceManagement.h>
#import <dlfcn.h>
#import <stdlib.h>
#import <string.h>

#import "bridge.h"

typedef void (*OMSLSSetAppearanceThemeNotifyingFn)(bool dark, bool notify);

static OMSLSSetAppearanceThemeNotifyingFn om_load_sls_set_appearance(void) {
    static OMSLSSetAppearanceThemeNotifyingFn fn = NULL;
    static dispatch_once_t onceToken;
    dispatch_once(&onceToken, ^{
        void *handle = dlopen("/System/Library/PrivateFrameworks/SkyLight.framework/SkyLight", RTLD_LAZY);
        if (handle) {
            fn = (OMSLSSetAppearanceThemeNotifyingFn)dlsym(handle, "SLSSetAppearanceThemeNotifying");
        }
    });
    return fn;
}

static bool om_set_dark_via_osascript(bool dark) {
    @autoreleasepool {
        NSTask *task = [[NSTask alloc] init];
        task.executableURL = [NSURL fileURLWithPath:@"/usr/bin/osascript"];
        NSString *script = dark
            ? @"tell application \"System Events\" to tell appearance preferences to set dark mode to true"
            : @"tell application \"System Events\" to tell appearance preferences to set dark mode to false";
        task.arguments = @[@"-e", script];
        NSError *err = nil;
        if (![task launchAndReturnError:&err]) {
            return false;
        }
        [task waitUntilExit];
        return task.terminationStatus == 0;
    }
}

static void om_post_accent_notifications(void) {
    NSDistributedNotificationCenter *dnc = [NSDistributedNotificationCenter defaultCenter];
    [dnc postNotificationName:@"AppleColorPreferencesChangedNotification"
                       object:nil
                     userInfo:nil
           deliverImmediately:YES];
    [dnc postNotificationName:@"AppleAquaColorVariantChanged"
                       object:nil
                     userInfo:nil
           deliverImmediately:YES];
}

static void om_apply_accent_prefs(bool useAccent, int accent, bool useHighlight, const char *highlightRGB) {
    if (useAccent) {
        CFNumberRef num = CFNumberCreate(kCFAllocatorDefault, kCFNumberIntType, &accent);
        if (num) {
            CFPreferencesSetAppValue(CFSTR("AppleAccentColor"), num, kCFPreferencesAnyApplication);
            CFRelease(num);
        }
    } else {
        CFPreferencesSetAppValue(CFSTR("AppleAccentColor"), NULL, kCFPreferencesAnyApplication);
    }

    if (useHighlight && highlightRGB && highlightRGB[0] != '\0') {
        CFStringRef str = CFStringCreateWithCString(kCFAllocatorDefault, highlightRGB, kCFStringEncodingUTF8);
        if (str) {
            CFPreferencesSetAppValue(CFSTR("AppleHighlightColor"), str, kCFPreferencesAnyApplication);
            CFRelease(str);
        }
    } else {
        CFPreferencesSetAppValue(CFSTR("AppleHighlightColor"), NULL, kCFPreferencesAnyApplication);
    }

    CFPreferencesAppSynchronize(kCFPreferencesAnyApplication);
    om_post_accent_notifications();
}

bool om_appearance_is_dark(void) {
    @autoreleasepool {
        NSString *style = [[NSUserDefaults standardUserDefaults] stringForKey:@"AppleInterfaceStyle"];
        return [style isEqualToString:@"Dark"] ? true : false;
    }
}

bool om_appearance_set_dark(bool dark) {
    OMSLSSetAppearanceThemeNotifyingFn fn = om_load_sls_set_appearance();
    if (fn) {
        void (^invoke)(void) = ^{
            fn(dark, true);
        };
        if ([NSThread isMainThread]) {
            invoke();
        } else if (NSApp != nil && [NSApp isRunning]) {
            dispatch_sync(dispatch_get_main_queue(), invoke);
        } else {
            invoke();
        }
        return true;
    }
    return om_set_dark_via_osascript(dark);
}

bool om_appearance_get_accent(bool *hasAccent, int *accentOut, bool *hasHighlight, char **highlightOut) {
    if (hasAccent) *hasAccent = false;
    if (accentOut) *accentOut = 0;
    if (hasHighlight) *hasHighlight = false;
    if (highlightOut) *highlightOut = NULL;

    CFPropertyListRef accentRef = CFPreferencesCopyAppValue(CFSTR("AppleAccentColor"), kCFPreferencesAnyApplication);
    if (accentRef) {
        if (CFGetTypeID(accentRef) == CFNumberGetTypeID()) {
            int val = 0;
            if (CFNumberGetValue((CFNumberRef)accentRef, kCFNumberIntType, &val)) {
                if (hasAccent) *hasAccent = true;
                if (accentOut) *accentOut = val;
            }
        }
        CFRelease(accentRef);
    }

    CFPropertyListRef highlightRef = CFPreferencesCopyAppValue(CFSTR("AppleHighlightColor"), kCFPreferencesAnyApplication);
    if (highlightRef) {
        if (CFGetTypeID(highlightRef) == CFStringGetTypeID()) {
            @autoreleasepool {
                NSString *str = (__bridge NSString *)highlightRef;
                const char *utf8 = [str UTF8String];
                if (utf8) {
                    if (hasHighlight) *hasHighlight = true;
                    if (highlightOut) *highlightOut = strdup(utf8);
                }
            }
        }
        CFRelease(highlightRef);
    }

    return true;
}

void om_appearance_set_accent(bool useAccent, int accent, bool useHighlight, const char *highlightRGB) {
    om_apply_accent_prefs(useAccent, accent, useHighlight, highlightRGB);
}

void om_appearance_reset_accent(bool hadAccent, int accent, bool hadHighlight, const char *highlightRGB) {
    om_apply_accent_prefs(hadAccent, accent, hadHighlight, highlightRGB);
}

bool om_login_item_is_enabled(void) {
    if (@available(macOS 13.0, *)) {
        return ([SMAppService mainAppService].status == SMAppServiceStatusEnabled) ? true : false;
    }
    return false;
}

bool om_login_item_set_enabled(bool enabled, char **errOut) {
    if (errOut) {
        *errOut = NULL;
    }
    if (@available(macOS 13.0, *)) {
        NSError *err = nil;
        SMAppService *svc = [SMAppService mainAppService];
        BOOL ok = enabled ? [svc registerAndReturnError:&err] : [svc unregisterAndReturnError:&err];
        if (!ok && err && errOut) {
            const char *msg = [err.localizedDescription UTF8String];
            if (msg) {
                *errOut = strdup(msg);
            }
        }
        return ok ? true : false;
    }
    if (errOut) {
        *errOut = strdup("login item management requires macOS 13.0 or later");
    }
    return false;
}

void om_activate_app(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (@available(macOS 14.0, *)) {
            [NSApp activate];
        } else {
            [NSApp activateIgnoringOtherApps:YES];
        }
    });
}
