#import <AppKit/AppKit.h>
#include "pasteboard.h"

void slackfmt_write_pasteboard(const char *plain, int plainLen, const void *web, int webLen) {
    @autoreleasepool {
        NSPasteboard *pb = [NSPasteboard generalPasteboard];
        NSString *plainType = @"public.utf8-plain-text";
        NSString *webType = @"org.chromium.web-custom-data";
        [pb clearContents];
        [pb declareTypes:@[plainType, webType] owner:nil];
        [pb setData:[NSData dataWithBytes:plain length:plainLen] forType:plainType];
        [pb setData:[NSData dataWithBytes:web length:webLen] forType:webType];
    }
}
