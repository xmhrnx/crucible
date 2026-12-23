//go:build ios

#import <Foundation/Foundation.h>
#include <arpa/inet.h>
#include <string.h>

// Browse and resolve on the caller's background thread. No UI work or
// credentials cross the Bonjour boundary.
@interface CrucibleBrowser : NSObject <NSNetServiceBrowserDelegate, NSNetServiceDelegate> {
@public
    NSMutableArray *pending;
    NSMutableArray *results;
    BOOL failed;
}
@end

@implementation CrucibleBrowser
- (void)netServiceBrowser:(NSNetServiceBrowser *)browser didNotSearch:(NSDictionary *)error {
    failed = YES;
}

- (void)netServiceBrowser:(NSNetServiceBrowser *)browser didFindService:(NSNetService *)service moreComing:(BOOL)more {
    if (pending.count >= 32 || ![service.name hasPrefix:@"Crucible-"]) return;
    [pending addObject:service];
    service.delegate = self;
    [service resolveWithTimeout:2.5];
}

- (void)netServiceDidResolveAddress:(NSNetService *)service {
    NSData *txt = service.TXTRecordData;
    if (!txt) return;
    NSData *value = [NSNetService dictionaryFromTXTRecordData:txt][@"scheme"];
    if (!value) return;
    NSString *scheme = [[[NSString alloc] initWithData:value encoding:NSUTF8StringEncoding] autorelease];
    if (!scheme) return;
    for (NSData *data in service.addresses) {
        if (data.length < sizeof(struct sockaddr_in)) continue;
        const struct sockaddr_in *address = data.bytes;
        char ip[INET_ADDRSTRLEN];
        if (address->sin_family != AF_INET || !inet_ntop(AF_INET, &address->sin_addr, ip, sizeof(ip))) continue;
        [results addObject:@{@"Name":service.name, @"IP":[NSString stringWithUTF8String:ip],
                             @"Port":@(service.port), @"Scheme":scheme}];
        break;
    }
}
@end

char *crucibleBrowse(void) {
    @autoreleasepool {
        CrucibleBrowser *delegate = [[[CrucibleBrowser alloc] init] autorelease];
        delegate->pending = [NSMutableArray array];
        delegate->results = [NSMutableArray array];
        NSNetServiceBrowser *browser = [[[NSNetServiceBrowser alloc] init] autorelease];
        browser.delegate = delegate;
        [browser searchForServicesOfType:@"_crucible._tcp." inDomain:@"local."];
        NSDate *end = [NSDate dateWithTimeIntervalSinceNow:3.0];
        while (!delegate->failed && end.timeIntervalSinceNow > 0) {
            if (![[NSRunLoop currentRunLoop] runMode:NSDefaultRunLoopMode beforeDate:end]) break;
        }
        [browser stop];
        browser.delegate = nil;
        for (NSNetService *service in delegate->pending) {
            [service stop];
            service.delegate = nil;
        }
        if (delegate->failed) return NULL;
        NSData *json = [NSJSONSerialization dataWithJSONObject:delegate->results options:0 error:nil];
        return strndup(json.bytes, json.length);
    }
}
