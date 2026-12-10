#include "../core_text.m"
#include "../core_render.m"
#include <assert.h>
#include <math.h>
#include <stdio.h>

int vivaTerminalCells(uint32_t character) { (void)character; return 1; }
viva_text_line *vivaShapedLine(const unsigned char *utf8, size_t length, double size, double weight) {
    return viva_text_line_create(utf8, length, size, weight);
}
viva_text_line *vivaShapedLineStyle(const unsigned char *utf8, size_t length, double size, double weight, int italic) {
    return viva_text_line_create_style(utf8, length, size, weight, italic);
}
viva_text_line *vivaShapedLineFace(const unsigned char *utf8, size_t length, double size, double weight, int italic, int face) { return viva_text_line_create_face(utf8, length, size, weight, italic, face); }

static viva_rectangle make_rect(float x, float y, float layer) {
    viva_rectangle rect = {0};
    rect.x = x;
    rect.y = y;
    rect.width = 10.0f;
    rect.height = 10.0f;
    rect.alpha = 1.0f;
    rect.reserved0 = layer;
    return rect;
}

static viva_clip make_clip(void) {
    viva_clip clip = {0};
    return clip;
}

static int failures = 0;

static void check(int condition, const char *msg) {
    if (!condition) {
        fprintf(stderr, "FAIL: %s\n", msg);
        failures++;
    }
}

int main(void) {
    @autoreleasepool {
        id<MTLDevice> device = MTLCreateSystemDefaultDevice();
        if (device == nil) {
            printf("rectangle buffer: skipped (no Metal device)\n");
            return 0;
        }

        CAMetalLayer *layer = [[CAMetalLayer alloc] init];
        layer.device = device;
        id<MTLCommandQueue> queue = [device newCommandQueue];
        // A non-nil placeholder satisfies updateRectangles rebuild:YES without
        // compiling shaders; this test exercises buffer ownership and copies.
        id<MTLRenderPipelineState> dummyPipeline = (id<MTLRenderPipelineState>)[[NSObject alloc] init];

        viva_rectangle initial[4] = {
            make_rect(10.0f, 1.0f, 0.0f),
            make_rect(20.0f, 2.0f, 0.0f),
            make_rect(30.0f, 3.0f, 0.0f),
            make_rect(40.0f, 4.0f, 0.0f),
        };
        viva_clip clips[4] = {make_clip(), make_clip(), make_clip(), make_clip()};
        id<MTLBuffer> rawInitial = [device newBufferWithBytes:initial
                                                       length:sizeof(initial)
                                                      options:MTLResourceStorageModeShared];
        check(rawInitial != nil, "initial MTLBuffer allocated");

        VivaRenderer *renderer = [[VivaRenderer alloc]
                initWithLayer:layer
                 commandQueue:queue
            rectanglePipeline:dummyPipeline
              rectangleBuffer:rawInitial
               rectangleCount:4
               rectangleClips:clips
                 textPipeline:nil
                   textLabels:NULL
               textLabelCount:0
                   clearColor:(MTLClearColor){0, 0, 0, 1}
                     viewport:CGSizeMake(400, 300)];
        check(renderer != nil, "VivaRenderer initialized");

        VivaRectangleBuffer *buf0 = [[(id)renderer valueForKey:@"_rectangleBuffer"] retain];
        NSMutableArray<VivaRectangleBuffer *> *pool = [(id)renderer valueForKey:@"_rectangleBufferPool"];
        check(buf0 != nil, "active VivaRectangleBuffer created");
        check(![buf0 isInFlight], "initial buffer is idle");
        check(pool.count == 1, "pool starts with initial buffer");

        // 1. Idle partial update mutates in place without allocating another buffer.
        viva_rectangle idlePatch[2] = {
            make_rect(21.0f, 2.0f, 0.0f),
            make_rect(31.0f, 3.0f, 0.0f),
        };
        int status = [renderer updateRectangles:idlePatch clips:clips totalCount:4 first:1 count:2 rebuild:NO];
        check(status == 0, "idle partial update succeeded");
        check([(id)renderer valueForKey:@"_rectangleBuffer"] == buf0, "idle partial update stayed in place");
        check(pool.count == 1, "idle partial update did not grow pool");
        const viva_rectangle *p0 = (const viva_rectangle *)buf0.buffer.contents;
        check(p0[0].x == 10.0f && p0[1].x == 21.0f && p0[2].x == 31.0f && p0[3].x == 40.0f,
              "idle partial update wrote expected range");

        // 2. While buf0 is in-flight on the GPU, a partial update must switch buffers
        // and leave buf0's bytes completely untouched.
        [buf0 beginGPUUse];
        check([buf0 isInFlight], "buf0 marked in-flight");
        viva_rectangle inflightPatch1[2] = {
            make_rect(22.0f, 2.0f, 0.0f),
            make_rect(32.0f, 3.0f, 0.0f),
        };
        status = [renderer updateRectangles:inflightPatch1 clips:clips totalCount:4 first:1 count:2 rebuild:NO];
        check(status == 0, "in-flight partial update succeeded");
        VivaRectangleBuffer *buf1 = [[(id)renderer valueForKey:@"_rectangleBuffer"] retain];
        check(buf1 != nil && buf1 != buf0, "in-flight update switched to a fresh buffer");
        check(pool.count == 2, "pool now holds both buffers");
        p0 = (const viva_rectangle *)buf0.buffer.contents;
        const viva_rectangle *p1 = (const viva_rectangle *)buf1.buffer.contents;
        check(p0[0].x == 10.0f && p0[1].x == 21.0f && p0[2].x == 31.0f && p0[3].x == 40.0f,
              "in-flight buf0 bytes were not modified");
        check(p1[0].x == 10.0f && p1[1].x == 22.0f && p1[2].x == 32.0f && p1[3].x == 40.0f,
              "buf1 preserved prefix/suffix and applied partial update");

        // 3. Releasing buf0 makes it eligible for reuse when buf1 is in-flight.
        [buf1 beginGPUUse];
        [buf0 endGPUUse];
        check(![buf0 isInFlight], "buf0 returned to idle after GPU completion");
        viva_rectangle reusePatch[1] = {make_rect(33.0f, 3.0f, 0.0f)};
        status = [renderer updateRectangles:reusePatch clips:clips totalCount:4 first:2 count:1 rebuild:NO];
        check(status == 0, "update reusing idle pooled buffer succeeded");
        check([(id)renderer valueForKey:@"_rectangleBuffer"] == buf0,
              "idle pooled buf0 was reused instead of allocating a third buffer");
        check(pool.count == 2, "pool size stayed bounded on reuse");
        p0 = (const viva_rectangle *)buf0.buffer.contents;
        p1 = (const viva_rectangle *)buf1.buffer.contents;
        check(p1[2].x == 32.0f, "in-flight buf1 remained untouched during buf0 reuse");
        check(p0[0].x == 10.0f && p0[1].x == 22.0f && p0[2].x == 33.0f && p0[3].x == 40.0f,
              "reused buf0 received latest prefix, patch, and suffix");

        // 4. Growing while the active buffer is in-flight allocates a larger buffer
        // without corrupting the in-flight buffer.
        [buf0 beginGPUUse];
        viva_rectangle appendPatch[2] = {
            make_rect(50.0f, 5.0f, 0.0f),
            make_rect(60.0f, 6.0f, 0.0f),
        };
        viva_clip appendClips[2] = {make_clip(), make_clip()};
        status = [renderer updateRectangles:appendPatch clips:appendClips totalCount:6 first:4 count:2 rebuild:NO];
        check(status == 0, "in-flight grow update succeeded");
        VivaRectangleBuffer *bufGrown = [[(id)renderer valueForKey:@"_rectangleBuffer"] retain];
        check(bufGrown != buf0 && bufGrown != buf1 && bufGrown.capacity >= 6,
              "grow allocated buffer with sufficient capacity");
        check(renderer.rectangleCount == 6, "renderer updated rectangleCount after grow");
        const viva_rectangle *pg = (const viva_rectangle *)bufGrown.buffer.contents;
        check(pg[0].x == 10.0f && pg[3].x == 40.0f && pg[4].x == 50.0f && pg[5].x == 60.0f,
              "grown buffer preserved prefix and appended rectangles");

        // 5. Full rebuild drops idle buffers while preserving any in-flight buffer.
        [buf1 endGPUUse];
        // buf0 is still in-flight; buf1 and bufGrown are idle.
        viva_rectangle rebuilt[2] = {
            make_rect(100.0f, 1.0f, 0.0f),
            make_rect(200.0f, 2.0f, 0.0f),
        };
        viva_clip rebuiltClips[2] = {make_clip(), make_clip()};
        status = [renderer updateRectangles:rebuilt clips:rebuiltClips totalCount:2 first:0 count:2 rebuild:YES];
        check(status == 0, "full rebuild succeeded");
        VivaRectangleBuffer *bufRebuilt = [(id)renderer valueForKey:@"_rectangleBuffer"];
        check(bufRebuilt != nil && bufRebuilt.capacity == 2 && renderer.rectangleCount == 2,
              "full rebuild re-tightened active buffer capacity");
        check([pool containsObject:buf0], "in-flight buf0 stayed tracked across rebuild");
        check(![pool containsObject:buf1] && ![pool containsObject:bufGrown],
              "idle buffers were evicted on rebuild");
        check([pool containsObject:bufRebuilt], "rebuilt buffer entered pool");
        [buf0 endGPUUse];
        [bufGrown release];
        [buf1 release];
        [buf0 release];

        [renderer release];
        [rawInitial release];
        [(NSObject *)dummyPipeline release];
        [queue release];
        [layer release];
        [device release];
    }
    return failures == 0 ? 0 : 1;
}
