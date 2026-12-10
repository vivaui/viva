#include "../recent_documents_darwin.m"
#include <assert.h>

@interface RecentRecorder : NSObject
@property(nonatomic, retain) NSURL *last;
- (void)noteNewRecentDocumentURL:(NSURL *)url;
@end
@implementation RecentRecorder
- (void)noteNewRecentDocumentURL:(NSURL *)url { self.last = url; }
- (void)dealloc { [_last release]; [super dealloc]; }
@end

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
        [recorder release];
    }
    return 0;
}
