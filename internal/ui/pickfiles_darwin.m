// SPDX-License-Identifier: Unlicense OR MIT

//go:build darwin && cgo

// The native multiple-file picker for macOS (plan 53): the Gio explorer
// has no multi-select on macOS. Kept in its own .m file because cgo
// forbids C definitions in a file that also has //export functions
// (pickfiles_darwin.go has dotPickFilesDone).

#import <AppKit/AppKit.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>

// dotPickFilesDone lives in pickfiles_darwin.go.
extern void dotPickFilesDone(uintptr_t token, char *paths);

// dot_pick_files shows an NSOpenPanel and reports the chosen paths (one per
// line) through dotPickFilesDone. It always returns 1: the panel is shown
// asynchronously on the main queue and the result comes back later.
//
// Plan 64: AppKit requires NSWindow (and NSOpenPanel, which is an NSSavePanel
// subclass) to be created AND driven on the main thread. Callers invoke this
// from a Go goroutine (App.async in insertImageFile), so touching AppKit here
// directly threw 'NSWindow should only be instantiated on the main thread!'
// and aborted the process. The whole panel setup now runs via
// dispatch_async(dispatch_get_main_queue(), ...).
int dot_pick_files(uintptr_t view, char *exts, uintptr_t token) {
	// The caller frees `exts` as soon as this C call returns, but the block
	// below runs later on the main queue. Copy it first; the block frees its
	// copy when done.
	char *extsCopy = exts != NULL ? strdup(exts) : NULL;
	dispatch_async(dispatch_get_main_queue(), ^{
		@autoreleasepool {
			NSString *list = extsCopy != NULL ? [NSString stringWithUTF8String:extsCopy] : @"";
			free(extsCopy);

			NSOpenPanel *panel = [NSOpenPanel openPanel];
			panel.canChooseFiles = YES;
			panel.canChooseDirectories = NO;
			panel.allowsMultipleSelection = YES;
			panel.resolvesAliases = YES;
			NSMutableArray<UTType *> *types = [[NSMutableArray alloc] init];
			for (NSString *e in [list componentsSeparatedByString:@","]) {
				if (e.length == 0) continue;
				UTType *t = [UTType typeWithFilenameExtension:e];
				if (t != nil) [types addObject:t];
			}
			if (types.count > 0) panel.allowedContentTypes = types;
			void (^done)(NSModalResponse) = ^(NSModalResponse r) {
				NSMutableString *out = [[NSMutableString alloc] init];
				if (r == NSModalResponseOK) {
					for (NSURL *u in panel.URLs) {
						if (u.path != nil) {
							[out appendString:u.path];
							[out appendString:@"\n"];
						}
					}
				}
				dotPickFilesDone(token, strdup([out UTF8String]));
			};
			NSView *v = view != 0 ? (__bridge NSView *)(void *)view : nil;
			NSWindow *w = nil;
			if (v != nil && [v isKindOfClass:[NSView class]]) w = v.window;
			if (w == nil) w = NSApp.keyWindow ?: NSApp.mainWindow;
			if (w != nil) {
				[panel beginSheetModalForWindow:w completionHandler:done];
				return;
			}
			// No window to hang a sheet on (e.g. before the view is attached):
			// run the panel modally. We are already on the main queue here.
			done([panel runModal]);
		}
	});
	return 1;
}
