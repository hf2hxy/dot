//go:build darwin && cgo

package menubar

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>
#include <stdlib.h>

// Implemented in Go (callback_darwin.go), and called on the main thread.
extern void dotMenuFill(uintptr_t menu, char *title);
extern void dotMenuChosen(char *id);

@interface DotMenus : NSObject <NSMenuDelegate>
@end

static DotMenus *mb_del;

@implementation DotMenus
// A menu is about to open: fill it in as things are now.
- (void)menuNeedsUpdate:(NSMenu *)m {
	if (m == NSApp.windowsMenu && m.numberOfItems > 0) return; // the system adds the windows
	[m removeAllItems];
	dotMenuFill((uintptr_t)(__bridge void *)m, (char *)m.title.UTF8String);
}

- (void)chosen:(NSMenuItem *)it {
	dotMenuChosen((char *)[it.representedObject UTF8String]);
}
@end

// The menus show the shortcuts but mustn't take the keys: the window does,
// so that typing, and shortcuts people have changed, work. Only what the
// system does by itself is taken here (⌘W is dot!'s own, and can be
// changed, so the window gets it too).
@interface DotMenuBar : NSMenu
@end

@implementation DotMenuBar
- (BOOL)performKeyEquivalent:(NSEvent *)e {
	NSEventModifierFlags f = e.modifierFlags & (NSEventModifierFlagCommand | NSEventModifierFlagShift | NSEventModifierFlagOption | NSEventModifierFlagControl);
	if (f != NSEventModifierFlagCommand) return NO;
	NSString *k = e.charactersIgnoringModifiers;
	NSWindow *w = NSApp.keyWindow;
	if ([k isEqualToString:@"q"]) { [NSApp terminate:nil]; return YES; }
	if (w != nil && [k isEqualToString:@"m"]) { [w performMiniaturize:nil]; return YES; }
	return NO;
}
@end

static SEL mb_native(NSString *what, id *target) {
	*target = nil; // whichever window is in front
	if ([what isEqualToString:@"native:close"]) return @selector(performClose:);
	if ([what isEqualToString:@"native:minimise"]) return @selector(performMiniaturize:);
	if ([what isEqualToString:@"native:zoom"]) return @selector(performZoom:);
	if ([what isEqualToString:@"native:fullScreen"]) return @selector(toggleFullScreen:);
	*target = NSApp;
	if ([what isEqualToString:@"native:about"]) return @selector(orderFrontStandardAboutPanel:);
	if ([what isEqualToString:@"native:hide"]) return @selector(hide:);
	if ([what isEqualToString:@"native:hideOthers"]) return @selector(hideOtherApplications:);
	if ([what isEqualToString:@"native:showAll"]) return @selector(unhideAllApplications:);
	if ([what isEqualToString:@"native:quit"]) return @selector(terminate:);
	if ([what isEqualToString:@"native:front"]) return @selector(arrangeInFront:);
	return NULL;
}

// mb_add adds an item to a menu; with sub, it's a submenu, which is returned.
static uintptr_t mb_add(uintptr_t menu, const char *cid, const char *label, unsigned int key, int mods, int off, int on, int sub) {
	NSMenu *m = (__bridge NSMenu *)(void *)menu;
	if (label[0] == 0) {
		[m addItem:[NSMenuItem separatorItem]];
		return 0;
	}
	NSString *name = [NSString stringWithUTF8String:label], *id_ = [NSString stringWithUTF8String:cid];
	NSString *k = @"";
	if (key != 0) {
		unichar u = (unichar)key;
		k = [NSString stringWithCharacters:&u length:1];
	}
	NSMenuItem *it = [[NSMenuItem alloc] initWithTitle:name action:@selector(chosen:) keyEquivalent:k];
	NSEventModifierFlags f = 0;
	if (mods & 1) f |= NSEventModifierFlagCommand;
	if (mods & 2) f |= NSEventModifierFlagShift;
	if (mods & 4) f |= NSEventModifierFlagOption;
	if (mods & 8) f |= NSEventModifierFlagControl;
	it.keyEquivalentModifierMask = f;
	it.target = mb_del;
	it.representedObject = id_;
	if ([id_ hasPrefix:@"native:"]) {
		id target = nil;
		it.action = mb_native(id_, &target);
		it.target = target;
	}
	it.enabled = !off;
	it.state = on ? NSControlStateValueOn : NSControlStateValueOff;
	[m addItem:it];
	if (!sub) return 0;
	NSMenu *s = [[NSMenu alloc] initWithTitle:name];
	s.autoenablesItems = NO;
	it.action = NULL;
	it.submenu = s;
	return (uintptr_t)(__bridge void *)s;
}

// mb_install puts the menus (their titles, one to a line) in the menu bar.
// The first is the app's own.
static void mb_install(char *titles) {
	NSString *all = [NSString stringWithUTF8String:titles];
	dispatch_async(dispatch_get_main_queue(), ^{
		if (mb_del != nil) return;
		mb_del = [DotMenus new];
		NSMenu *bar = [DotMenuBar new];
		NSMenu *window = nil, *help = nil;
		for (NSString *t in [all componentsSeparatedByString:@"\n"]) {
			NSMenuItem *top = [NSMenuItem new];
			NSMenu *m = [[NSMenu alloc] initWithTitle:t];
			m.autoenablesItems = NO;
			m.delegate = mb_del;
			top.title = t;
			top.submenu = m;
			[bar addItem:top];
			[mb_del menuNeedsUpdate:m];
			if ([t isEqualToString:@"Window"]) window = m;
			if ([t isEqualToString:@"Help"]) help = m;
		}
		NSApp.mainMenu = bar;
		NSApp.windowsMenu = window;
		NSApp.helpMenu = help;
		// AppKit keeps Control-Tab (and Control-Shift-Tab) for moving
		// between controls, so the window never sees them. dot! has no such
		// controls, and people may use the keys as shortcuts (to switch
		// windows, say): hand them to the window's view like any other key.
		[NSEvent addLocalMonitorForEventsMatchingMask:(NSEventMaskKeyDown | NSEventMaskKeyUp) handler:^NSEvent *(NSEvent *e) {
			if (e.keyCode != 48 || !(e.modifierFlags & NSEventModifierFlagControl)) return e; // 48: Tab
			NSResponder *r = e.window.firstResponder;
			if (r == nil || r == e.window) return e;
			if (e.type == NSEventTypeKeyDown) [r keyDown:e]; else [r keyUp:e];
			return nil;
		}];
	});
}
// mb_quit quits the app as Quit in the menu does.
static void mb_quit(void) {
	dispatch_async(dispatch_get_main_queue(), ^{ [NSApp terminate:nil]; });
}
*/
import "C"

import (
	"strings"
	"sync"
	"unsafe"
)

// Native: the system has a menu bar for the app.
const Native = true

var (
	once    sync.Once
	menusFn func() []Menu
	runFn   func(id string)
)

// Install puts the menus in the menu bar, once. menus says what's in them
// each time one opens; its titles don't change. run is told what's chosen.
// Both are called on the main thread, so they must be quick.
func Install(menus func() []Menu, run func(id string)) {
	once.Do(func() {
		menusFn, runFn = menus, run
		var titles []string
		for _, m := range menus() {
			titles = append(titles, m.Title)
		}
		c := C.CString(strings.Join(titles, "\n"))
		defer C.free(unsafe.Pointer(c))
		C.mb_install(c)
	})
}

func add(menu C.uintptr_t, items []Item) {
	for _, it := range items {
		id, label := C.CString(it.ID), C.CString(it.Label)
		sub := C.mb_add(menu, id, label, C.uint(it.Key), C.int(it.Mods), flag(it.Off), flag(it.On), flag(it.Sub != nil))
		C.free(unsafe.Pointer(id))
		C.free(unsafe.Pointer(label))
		if sub != 0 {
			add(sub, it.Sub)
		}
	}
}

func flag(b bool) C.int {
	if b {
		return 1
	}
	return 0
}

func fill(menu uintptr, title string) {
	for _, m := range menusFn() {
		if m.Title == title {
			add(C.uintptr_t(menu), m.Items)
		}
	}
}

// QuitApp quits the app, as Quit dot! in the menu does.
func QuitApp() { C.mb_quit() }
