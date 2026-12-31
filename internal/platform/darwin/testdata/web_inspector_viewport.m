#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

#include <assert.h>

#include "web_stubs.h"
#include "../web_darwin.m"

int main(void) {
    @autoreleasepool {
        // Stand in for WebKit with two plain views. No window or inspector SPI is needed.
        NSView *host = [[NSView alloc] initWithFrame:NSMakeRect(0, 0, 900, 700)];
        NSView *page = [[NSView alloc] initWithFrame:NSMakeRect(0, 0, 1, 1)];
        viva_web_attach(host, page);
        NSView *viewport = page.superview;
        assert(viewport.superview == host && viewport.hidden);
        viva_web_place(page, 1, 100, 50, 600, 400, NULL, 0, 0);
        assert(NSEqualRects(viewport.frame, NSMakeRect(100, 250, 600, 400)));
        assert(NSEqualRects(page.frame, viewport.bounds));

        // WebKit docks a sibling and shrinks the page. Repositioning the embed
        // must leave the split alone, even when the host resizes the embed.
        NSView *tools = [[NSView alloc] initWithFrame:NSMakeRect(400, 0, 200, 400)];
        tools.autoresizingMask = NSViewMinXMargin | NSViewHeightSizable;
        page.frame = NSMakeRect(0, 0, 400, 400);
        [viewport addSubview:tools];
        double cut[] = {650, 100, 40, 40, 0};
        viva_web_place(page, 1, 120, 60, 700, 450, cut, 1, 1);
        assert(NSEqualRects(viewport.frame, NSMakeRect(120, 190, 700, 450)));
        assert(NSEqualRects(page.frame, NSMakeRect(0, 0, 500, 450)));
        assert(NSEqualRects(tools.frame, NSMakeRect(500, 0, 200, 450)));
        assert([viewport hitTest:NSMakePoint(660, 590)] == nil);
        assert([viewport hitTest:NSMakePoint(710, 590)] == tools);
        viva_web_place(page, 0, 0, 0, 0, 0, NULL, 0, 0);
        assert(page.hiddenOrHasHiddenAncestor && tools.hiddenOrHasHiddenAncestor);

        [tools removeFromSuperview];
        page.frame = page.superview.bounds;
        viva_web_place(page, 1, 120, 60, 700, 450, NULL, 0, 0);
        assert(NSEqualRects([page convertRect:page.bounds toView:host], viewport.frame));
        [tools release];
        [page release];
        [host release];
    }
    return 0;
}
