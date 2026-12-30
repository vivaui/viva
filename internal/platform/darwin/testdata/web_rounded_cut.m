#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

#include <assert.h>

#include "web_stubs.h"
#include "../web_darwin.m"

static BOOL visible(VivaWebView *web, CGFloat x, CGFloat y) {
    NSPoint point = [web convertPoint:NSMakePoint(x, web.superview.bounds.size.height - y) fromView:web.superview];
    for (CAShapeLayer *mask = (CAShapeLayer *)web.layer.mask; mask; mask = (CAShapeLayer *)mask.mask) {
        if (!CGPathContainsPoint(mask.path, NULL, point, [mask.fillRule isEqualToString:kCAFillRuleEvenOdd])) {
            return NO;
        }
    }
    return YES;
}

int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        NSView *host = [[NSView alloc] initWithFrame:NSMakeRect(0, 0, 400, 300)];
        WKWebViewConfiguration *config = [[WKWebViewConfiguration alloc] init];
        config.websiteDataStore = [WKWebsiteDataStore nonPersistentDataStore];
        VivaWebView *web = [[VivaWebView alloc] initWithFrame:host.bounds configuration:config];
        [config release];
        [host addSubview:web];
        [web setTopCornerRadius:8];

        // The card crosses the top of the page. Its bottom corners let the page
        // show through, but the rectangular hit area still belongs to Viva.
        double cut[] = {40, 20, 120, 100, 12};
        viva_web_place(web, 1, 0, 50, 400, 250, cut, 1, 1);
        assert(visible(web, 41, 119));
        assert(!visible(web, 41, 51));
        assert(!visible(web, 100, 119));
        assert([web hitTest:NSMakePoint(41, 300 - 119)] == nil);
        assert(!visible(web, 1, 51)); // the page's own rounded corner
        assert([web hitTest:NSMakePoint(200, 300 - 100)] != nil);

        cut[4] = 0;
        viva_web_place(web, 1, 0, 50, 400, 250, cut, 1, 1);
        assert(!visible(web, 41, 119));
        viva_web_place(web, 1, 0, 50, 400, 250, cut, 0, 1);
        assert(visible(web, 100, 119));
        assert([web hitTest:NSMakePoint(100, 300 - 119)] == nil);
        [web release];
        [host release];
    }
    return 0;
}
