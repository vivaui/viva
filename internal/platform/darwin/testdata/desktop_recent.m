#include "../recent_documents_darwin.m"
#include <assert.h>
#include <dispatch/dispatch.h>
#include <pthread.h>

@interface RecentRecorder : NSObject
@property(nonatomic, retain) NSURL *last;
@property(nonatomic, assign) NSUInteger calls;
- (void)noteNewRecentDocumentURL:(NSURL *)url;
@end
@implementation RecentRecorder
- (void)noteNewRecentDocumentURL:(NSURL *)url {
    self.last = url;
    self.calls++;
}
- (void)dealloc { [_last release]; [super dealloc]; }
@end

typedef struct {
    dispatch_semaphore_t returned;
    int accepted;
    RecentRecorder *recorder;
} RecentCall;

static void *schedule_recent_off_main(void *context) {
    RecentCall *call = (RecentCall *)context;
    @autoreleasepool {
        call->accepted = viva_schedule_recent_document(@"/queued.md", ^(NSString *value) {
            [call->recorder noteNewRecentDocumentURL:[NSURL fileURLWithPath:value]];
        });
    }
    dispatch_semaphore_signal(call->returned);
    return NULL;
}

int main(void) {
    @autoreleasepool {
        RecentRecorder *recorder = [[RecentRecorder alloc] init];
        assert(viva_note_recent_document(recorder, "/tmp/中文 ' notes.md") == 1);
        assert(recorder.last.isFileURL);
        assert([recorder.last.path isEqualToString:@"/tmp/中文 ' notes.md"]);
        NSURL *before = recorder.last;
        const char invalid[] = { (char)0xff, 0 };
        assert(viva_note_recent_document(recorder, invalid) == 0);
        assert(recorder.last == before);
        recorder.calls = 0;

        RecentCall call = {dispatch_semaphore_create(0), 0, recorder};
        pthread_t thread;
        assert(pthread_create(&thread, NULL, schedule_recent_off_main, &call) == 0);
        if (dispatch_semaphore_wait(call.returned, dispatch_time(DISPATCH_TIME_NOW, 2 * NSEC_PER_SEC)) != 0) {
            return 2;
        }
        assert(pthread_join(thread, NULL) == 0);
        assert(call.accepted == 1);
        assert(recorder.calls == 0);
        NSDate *deadline = [NSDate dateWithTimeIntervalSinceNow:2];
        while (recorder.calls == 0 && deadline.timeIntervalSinceNow > 0) {
            [[NSRunLoop mainRunLoop] runMode:NSDefaultRunLoopMode
                                  beforeDate:[NSDate dateWithTimeIntervalSinceNow:0.01]];
        }
        assert(recorder.calls == 1);
        assert([recorder.last.path isEqualToString:@"/queued.md"]);
        [recorder release];
    }
    return 0;
}
