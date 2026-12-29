#include "../core_text.m"
#include "../core_render.m"
#include "../watermark_darwin.m"
#include "../native.m"
#include "../window_blur_darwin.m"
#include "../main_menu_darwin.m"
#include <assert.h>
#include <objc/runtime.h>

_Static_assert(VIVA_TEXT_SELECT_ALL == GO_TEXT_SELECT_ALL, "SelectAll command mismatch");

// Records the click counts native button events report, and nothing else.
static int recordedKinds[16];
static int recordedClicks[16];
static int recordedCount;
void vivaTextOverlayChanged(uintptr_t callback_handle, void *view) {}
void vivaPointerEvent(uintptr_t handle, void *view, int kind, int button, int modifiers, int clickCount, double x, double y, double screenX, double screenY) {
    if (recordedCount < 16) {
        recordedKinds[recordedCount] = kind;
        recordedClicks[recordedCount++] = clickCount;
    }
}
void vivaViewResized(uintptr_t handle, void *view, double width, double height, double scale, int live) {}
void vivaRedrawRequested(uintptr_t handle, void *view) {}
void vivaCPUSurfaceLost(uintptr_t handle, void *view) {}
// viva_test_keyboard_event builds a real key event, so characters re-applied
// with modifiers are resolved by the active layout and key code.
static NSEvent *viva_test_keyboard_event(unsigned short key_code, CGEventFlags flags) {
    CGEventRef event = CGEventCreateKeyboardEvent(NULL, key_code, true);
    CGEventSetFlags(event, flags);
    NSEvent *result = [NSEvent eventWithCGEvent:event];
    CFRelease(event);
    return result;
}

// Raw key events a terminal view delivers.
static int rawKeys[16];
static int rawModifiers[16];
static char rawText[16][8];
static int rawCount;
void vivaKeyEvent(uintptr_t handle, void *view, int key, int modifiers, int repeat, const unsigned char *utf8, size_t utf8Length) {
    if (rawCount < 16) {
        rawKeys[rawCount] = key;
        rawModifiers[rawCount] = modifiers;
        memset(rawText[rawCount], 0, sizeof(rawText[rawCount]));
        memcpy(rawText[rawCount], utf8, MIN(utf8Length, sizeof(rawText[rawCount]) - 1));
        rawCount++;
    }
}
// Raw presses delivered with their identity and the text they type, which is
// what a surface showing another machine's desktop takes.
static int rawEventCount;
static int rawEventKeys[16];
static char rawEventText[16][8];
static char rawEventTyped[16][8];
void vivaRawKeyEvent(uintptr_t handle, void *view, int key, int modifiers, int flags, unsigned int code, const unsigned char *utf8, size_t utf8Length, const unsigned char *typed, size_t typedLength) {
    if (rawEventCount < 16) {
        rawEventKeys[rawEventCount] = key;
        memset(rawEventText[rawEventCount], 0, sizeof(rawEventText[0]));
        memset(rawEventTyped[rawEventCount], 0, sizeof(rawEventTyped[0]));
        if (utf8 != NULL) {
            memcpy(rawEventText[rawEventCount], utf8, MIN(utf8Length, sizeof(rawEventText[0]) - 1));
        }
        if (typed != NULL) {
            memcpy(rawEventTyped[rawEventCount], typed, MIN(typedLength, sizeof(rawEventTyped[0]) - 1));
        }
        rawEventCount++;
    }
}
void vivaWindowActivated(uintptr_t handle) {}
void vivaWindowDeactivated(uintptr_t handle, void *view) {}
void vivaFocusLost(uintptr_t handle, void *view) {}
// The terminal's table, reduced to what these tests use: CJK ideographs take two cells,
// combining marks none.
int vivaTerminalCells(uint32_t character) {
    if (character >= 0x0300 && character <= 0x036F) {
        return 0;
    }
    return character >= 0x4E00 && character <= 0x9FFF ? 2 : 1;
}
int vivaAccessibilityAction(uintptr_t handle, void *view, uint64_t node, int action, double number, const unsigned char *utf8, size_t utf8Length, int start, int end) { return 0; }
// The engine's shaped line, uncached: the caller releases it.
viva_text_line *vivaShapedLine(const unsigned char *utf8, size_t length, double size, double weight) { return viva_text_line_create(utf8, length, size, weight); }
viva_text_line *vivaShapedLineStyle(const unsigned char *utf8, size_t length, double size, double weight, int italic) { return viva_text_line_create_style(utf8, length, size, weight, italic); }
viva_text_line *vivaShapedLineFace(const unsigned char *utf8, size_t length, double size, double weight, int italic, int face) { return viva_text_line_create_face(utf8, length, size, weight, italic, face); }
int vivaShortcutEvent(uintptr_t handle, void *view, int key, int modifiers, int repeat, const unsigned char *utf8, size_t utf8Length) { return 0; }
void vivaOpenURL(const char *url) {}
void vivaOpenURLs(const char *urls, size_t length) {}
void vivaOpenFile(const char *path) {}
void vivaOpenFiles(const char *paths, size_t length) {}
int vivaApplicationQuitRequested(void) { return 0; }
int vivaApplicationReopenRequested(void) { return 0; }
int vivaFileDropEvent(uintptr_t handle, void *view, int phase, double x, double y, const char *paths, size_t length) { return 0; }
void vivaScrollEvent(uintptr_t handle, void *view, double deltaX, double deltaY, double x, double y, int modifiers, int precise) {}
void vivaPinchEvent(uintptr_t handle, void *view, int phase, double scale, double delta, double x, double y, int modifiers) {}
void vivaCloseRequested(uintptr_t handle, void *view) {}
void vivaWindowClosed(uintptr_t handle) {}
void vivaFrameChanged(uintptr_t handle, void *view, double x, double y, double width, double height) {}
void vivaWindowMinimized(uintptr_t handle, void *view, int minimized) {}
void vivaWindowOccluded(uintptr_t handle, void *view, int visible) {}
void vivaWindowFullscreen(uintptr_t handle, void *view, int fullscreen) {}
int vivaWindowReopenRequested(uintptr_t handle, void *view) { return 0; }
int vivaPressAt(uintptr_t handle, double x, double y) { return 0; }
void vivaTextInput(uintptr_t handle, void *view, int kind, const unsigned char *utf8,
                  size_t length, int64_t start, int64_t selectedLength,
                  int64_t replacementStart, int64_t replacementLength, int command) {}
void vivaCompositionInput(uintptr_t handle, void *view, int kind, const unsigned char *utf8,
                  size_t length, int64_t start, int64_t selectedLength,
                  int64_t replacementStart, int64_t replacementLength, int command,
                  int phase, int64_t rawStart, int64_t rawLength, int hasRaw) {}
void vivaTextCompositionLost(uintptr_t handle, void *view, int reason) {}

static NSUInteger copyRequests;

// RecordingInputContext counts what the platform editor asks of the input
// method's session. The harness runs no real input method, so these calls are
// the contract: a composition being typed must not be discarded by a layout
// update of the field it is typed into.
@interface RecordingInputContext : NSObject {
@public
    NSUInteger discards;
    NSUInteger activations;
    NSUInteger deactivations;
    NSUInteger invalidations;
    NSUInteger handles;
}
@end

@implementation RecordingInputContext
- (void)discardMarkedText { discards++; }
- (void)activate { activations++; }
- (void)deactivate { deactivations++; }
- (void)invalidateCharacterCoordinates { invalidations++; }
- (BOOL)handleEvent:(NSEvent *)event { handles++; return NO; }
@end

@interface SelectionView : VivaMetalView {
@public
    NSUInteger selectionEvents;
    NSUInteger textureRebuilds;
    NSUInteger renders;
    // Edit events (insert, command) are asserted away unless recordEdits is set,
    // so the selection tests keep proving they never emit one.
    BOOL recordEdits;
    NSUInteger editEvents;
    NSUInteger cancelEvents;
    int lastKind;
    int lastCommand;
    NSString *lastText;
    NSString *copyOverrideValue;
    // The modifiers the next Return key is taken to have.
    NSEventModifierFlags returnFlags;
    // What a fake input-method interpreter does for a composing key: 0 is the
    // system binding, 1 no update, 2 one empty mark, 3 two empty marks, 4 a
    // non-empty update, 5 empty mark + nested no-update key + empty mark, 6
    // empty mark + nested ordinary empty mark + empty mark, 7 non-empty then
    // empty mark, 8 empty insert, 9 non-empty insert, 10 empty mark followed by
    // cancelOperation:, 11 unmark.
    int fakeMarkedMode;
    RecordingInputContext *recordingContext;
}
- (void)resetText:(NSString *)value;
- (NSEvent *)mouseEvent:(NSEventType)type offset:(CGFloat)offset;
- (NSEvent *)mouseEvent:(NSEventType)type offset:(CGFloat)offset clicks:(NSInteger)clicks;
- (CGFloat)offsetForIndex:(NSUInteger)index;
- (BOOL)dragging;
- (void)enablePointerCallbacks;
- (void)disablePointerCallbacks;
- (NSEvent *)buttonEvent:(NSEventType)type clicks:(NSInteger)clicks;
- (void)setSecure:(BOOL)value;
- (void)setMultiline:(BOOL)value;
- (void)setEditing:(BOOL)value;
- (CGFloat)fontSize;
- (BOOL)hasCaretTimer;
- (void)beginComposition;
- (void)setTerminal:(BOOL)value;
- (void)setCopyOverride:(NSString *)value enabled:(BOOL)enabled;
- (void)setCellWidth:(CGFloat)value;
- (void)setKeyReleases:(BOOL)value;
- (void)setDisableIME:(BOOL)value;
- (void)enableKeyCallbacks;
- (void)endComposition;
- (BOOL)composing;
- (CGFloat)frameX;
- (NSRect)inputFrame;
- (void)setAlignment:(int)value;
- (void)interpretKeyEvents:(NSArray<NSEvent *> *)eventArray;
@end

@implementation SelectionView
- (void)setCopyOverride:(NSString *)value enabled:(BOOL)enabled {
    _textCopyOverride = enabled;
    [copyOverrideValue release];
    copyOverrideValue = [value copy];
}
- (void)dealloc {
    [copyOverrideValue release];
    [super dealloc];
}
- (void)resetText:(NSString *)value {
    [self stopCaretBlink];
    [_text release];
    _text = [value copy];
    [_textColor release];
    _textColor = [[NSColor blackColor] retain];
    _textFontSize = 16;
    _textFrame = NSMakeRect(40, 80, 260, 32);
    _selectedRange = NSMakeRange(_text.length, 0);
    _hasMarkedText = NO;
    _textInputEnabled = YES;
    _dynamicTextInput = YES;
    _textSelectionDragging = NO;
    selectionEvents = 0;
    textureRebuilds = 0;
    renders = 0;
    recordEdits = NO;
    editEvents = 0;
    cancelEvents = 0;
    lastKind = 0;
    lastCommand = 0;
    [lastText release];
    lastText = nil;
    _textSecure = NO;
    _textInputMultiline = NO;
    _textKeyReleases = NO;
    _textDisableIME = NO;
    fakeMarkedMode = 0;
}
- (NSTextInputContext *)inputContext { return (NSTextInputContext *)recordingContext; }
- (NSEventModifierFlags)returnKeyModifierFlags { return returnFlags; }
- (BOOL)rebuildTextTexture { textureRebuilds++; return YES; }
- (void)render { renders++; }
- (void)emitTextKind:(int)kind text:(NSString *)value selectedRange:(NSRange)selected
    replacementRange:(NSRange)replacement command:(int)command {
    if (recordEdits && kind != VIVA_TEXT_SET_SELECTION) {
        editEvents++;
        if (kind == VIVA_TEXT_CANCEL_COMPOSITION) {
            cancelEvents++;
        }
        lastKind = kind;
        lastCommand = command;
        [lastText release];
        lastText = [value copy];
        return;
    }
    assert(kind == VIVA_TEXT_SET_SELECTION);
    assert(replacement.location == NSNotFound);
    assert(value.length == 0);
    selectionEvents++;
    _selectedRange = selected;
    _hasMarkedText = NO;
    [self restartCaretBlink];
}
- (NSEvent *)mouseEvent:(NSEventType)type offset:(CGFloat)offset {
    return [self mouseEvent:type offset:offset clicks:1];
}
- (NSEvent *)mouseEvent:(NSEventType)type offset:(CGFloat)offset clicks:(NSInteger)clicks {
    return [NSEvent mouseEventWithType:type
        location:NSMakePoint(_textFrame.origin.x + offset,
                             self.bounds.size.height - NSMidY(_textFrame))
        modifierFlags:0 timestamp:0 windowNumber:0 context:nil eventNumber:0 clickCount:clicks pressure:1];
}
- (CGFloat)offsetForIndex:(NSUInteger)index {
    viva_editor_line line = [self newTextLine];
    CGFloat offset = [self textOffsetForIndex:index line:line];
    viva_editor_line_free(line);
    return offset;
}
- (BOOL)dragging { return _textSelectionDragging; }
- (void)enablePointerCallbacks { _callbackHandle = 1; _pointerEventsEnabled = YES; }
- (void)disablePointerCallbacks { _callbackHandle = 0; _pointerEventsEnabled = NO; }
- (NSEvent *)buttonEvent:(NSEventType)type clicks:(NSInteger)clicks {
    return [NSEvent mouseEventWithType:type location:NSMakePoint(5, 5) modifierFlags:0 timestamp:0
        windowNumber:0 context:nil eventNumber:0 clickCount:clicks pressure:1];
}
- (void)setSecure:(BOOL)value { _textSecure = value; }
- (void)setMultiline:(BOOL)value { _textInputMultiline = value; }
- (void)setEditing:(BOOL)value { _textInputEnabled = value; }
- (CGFloat)fontSize { return _textFontSize; }
- (BOOL)hasCaretTimer { return _caretTimer != nil; }
- (void)beginComposition { _hasMarkedText = YES; }
- (void)setTerminal:(BOOL)value { _textTerminal = value; }
- (void)setCellWidth:(CGFloat)value { _textCellWidth = value; }
- (void)setKeyReleases:(BOOL)value { _textKeyReleases = value; }
- (void)setDisableIME:(BOOL)value { _textDisableIME = value; }
- (void)enableKeyCallbacks { _callbackHandle = 1; _keyEventsEnabled = YES; }
- (void)endComposition { _hasMarkedText = NO; }
- (BOOL)composing { return _hasMarkedText; }
- (CGFloat)frameX { return _textFrame.origin.x; }
- (NSRect)inputFrame { return _textFrame; }
- (void)setAlignment:(int)value { _textAlignment = value; }
- (void)interpretKeyEvents:(NSArray<NSEvent *> *)eventArray {
    if (!_hasMarkedText || fakeMarkedMode == 0) {
        [super interpretKeyEvents:eventArray];
        return;
    }
    int mode = fakeMarkedMode;
    if (mode == 1) {
        return;
    }
    if (mode == 8) {
        [self insertText:@"" replacementRange:NSMakeRange(NSNotFound, 0)];
        return;
    }
    if (mode == 9) {
        [self insertText:@"x" replacementRange:NSMakeRange(NSNotFound, 0)];
        return;
    }
    if (mode == 11) {
        [self unmarkText];
        return;
    }
    if (mode == 5 || mode == 6) {
        [self setMarkedText:@"" selectedRange:NSMakeRange(0, 0) replacementRange:NSMakeRange(NSNotFound, 0)];
        fakeMarkedMode = mode == 6 ? 2 : 1;
        NSEvent *nested = [NSEvent keyEventWithType:NSEventTypeKeyDown location:NSZeroPoint
            modifierFlags:0 timestamp:0 windowNumber:0 context:nil characters:@"x"
            charactersIgnoringModifiers:@"x" isARepeat:NO keyCode:7];
        [self keyDown:nested];
        [self setMarkedText:@"" selectedRange:NSMakeRange(0, 0) replacementRange:NSMakeRange(NSNotFound, 0)];
        return;
    }
    if (mode == 10) {
        [self setMarkedText:@"" selectedRange:NSMakeRange(0, 0) replacementRange:NSMakeRange(NSNotFound, 0)];
        [self doCommandBySelector:@selector(cancelOperation:)];
        return;
    }
    if (mode == 7) {
        [self setMarkedText:@"ni" selectedRange:NSMakeRange(2, 0) replacementRange:NSMakeRange(NSNotFound, 0)];
        [self setMarkedText:@"" selectedRange:NSMakeRange(0, 0) replacementRange:NSMakeRange(NSNotFound, 0)];
        return;
    }
    if (mode == 3) {
        [self setMarkedText:@"" selectedRange:NSMakeRange(0, 0) replacementRange:NSMakeRange(NSNotFound, 0)];
    }
    if (mode == 2 || mode == 3) {
        [self setMarkedText:@"" selectedRange:NSMakeRange(0, 0) replacementRange:NSMakeRange(NSNotFound, 0)];
        return;
    }
    [self setMarkedText:@"ni" selectedRange:NSMakeRange(2, 0) replacementRange:NSMakeRange(NSNotFound, 0)];
}
@end

unsigned char *vivaCopyText(uintptr_t handle, void *view, size_t *length) {
    copyRequests++;
    NSString *value = ((SelectionView *)view)->copyOverrideValue;
    const char *utf8 = [value UTF8String];
    *length = utf8 == NULL ? 0 : strlen(utf8);
    if (*length == 0) {
        return NULL;
    }
    unsigned char *result = malloc(*length);
    memcpy(result, utf8, *length);
    return result;
}

static NSEvent *keyEvent(NSString *characters, NSEventModifierFlags modifiers) {
    return [NSEvent keyEventWithType:NSEventTypeKeyDown location:NSZeroPoint
        modifierFlags:modifiers timestamp:0 windowNumber:0 context:nil characters:characters
        charactersIgnoringModifiers:characters isARepeat:NO keyCode:0];
}

@interface RecordingSubview : NSView {
@public
    int keyEquivalents;
}
@end

@implementation RecordingSubview
- (BOOL)acceptsFirstResponder { return YES; }
- (BOOL)performKeyEquivalent:(NSEvent *)event {
    (void)event;
    keyEquivalents++;
    return YES;
}
@end

int main(void) {
    @autoreleasepool {
        SelectionView *view = [[SelectionView alloc] initWithFrame:NSMakeRect(0, 0, 480, 320)];
        // An empty field must still get a caret of real height: a line with no
        // glyphs reports zero ascent and descent.
        [view resetText:@"x"];
        viva_editor_line filled = [view newTextLine];
        CGFloat filledHeight = filled.shaped->ascent + filled.shaped->descent;
        viva_editor_line_free(filled);
        [view resetText:@""];
        viva_editor_line blank = [view newTextLine];
        assert(blank.shaped != NULL);
        CGFloat rawAscent = 0, rawDescent = 0, rawLeading = 0;
        CTLineGetTypographicBounds((CTLineRef)blank.shaped->line, &rawAscent, &rawDescent, &rawLeading);
        assert(rawAscent + rawDescent == 0);
        CGFloat blankHeight = blank.shaped->ascent + blank.shaped->descent;
        viva_editor_line_free(blank);
        assert(blankHeight >= 10.0);
        assert(fabs(blankHeight - filledHeight) < 1.0);

        // A scale change (window dragged to another display) arrives with no
        // resize or input event, so the frame must be redrawn right there.
        [view resetText:@"A中😀B"];
        [view viewDidChangeBackingProperties];
        assert(view->renders == 1);

        [view resetText:@"A中😀B"];
        NSEvent *start = [view mouseEvent:NSEventTypeLeftMouseDown offset:[view offsetForIndex:2]];
        assert([view eventIsInsideTextInput:start]);
        [view mouseDown:start];
        assert(NSEqualRanges(view.selectedRange, NSMakeRange(2, 0)));
        assert([view hasCaretTimer]);
        [view mouseDragged:[view mouseEvent:NSEventTypeLeftMouseDragged offset:1000]];
        assert(NSEqualRanges(view.selectedRange, NSMakeRange(2, 3)));
        assert(![view hasCaretTimer]);
        [view mouseDragged:[view mouseEvent:NSEventTypeLeftMouseDragged offset:-100]];
        assert(NSEqualRanges(view.selectedRange, NSMakeRange(0, 2)));
        NSUInteger events = view->selectionEvents;
        [view mouseUp:[view mouseEvent:NSEventTypeLeftMouseUp offset:-100]];
        assert(![view dragging]);
        assert(view->selectionEvents == events);
        for (NSUInteger iteration = 0; iteration < 1000; iteration++) {
            [view selectTextRange:NSMakeRange(0, 2)];
        }
        assert(view->selectionEvents == events);
        assert(view->textureRebuilds == 0);

        for (NSString *value in @[@"/data/bdss", @"😀 preview forward"]) {
            [view resetText:value];
            NSString *word = [value hasPrefix:@"/"] ? @"bdss" : @"preview";
            NSRange expected = [value rangeOfString:word];
            CGFloat inside = [view offsetForIndex:expected.location + 1];
            [view mouseDown:[view mouseEvent:NSEventTypeLeftMouseDown offset:inside]];
            [view mouseUp:[view mouseEvent:NSEventTypeLeftMouseUp offset:inside]];
            [view mouseDown:[view mouseEvent:NSEventTypeLeftMouseDown offset:inside clicks:2]];
            assert(NSEqualRanges(view.selectedRange, expected));
            [view mouseUp:[view mouseEvent:NSEventTypeLeftMouseUp offset:inside clicks:2]];
            assert(NSEqualRanges(view.selectedRange, expected));
            assert(![view dragging]);

            [view mouseDown:[view mouseEvent:NSEventTypeLeftMouseDown offset:inside clicks:2]];
            [view mouseDragged:[view mouseEvent:NSEventTypeLeftMouseDragged offset:-100]];
            assert(NSEqualRanges(view.selectedRange, NSMakeRange(0, NSMaxRange(expected))));
            [view mouseUp:[view mouseEvent:NSEventTypeLeftMouseUp offset:-100 clicks:2]];
            assert(NSEqualRanges(view.selectedRange, NSMakeRange(0, NSMaxRange(expected))));

            [view mouseDown:[view mouseEvent:NSEventTypeLeftMouseDown offset:inside clicks:3]];
            assert(NSEqualRanges(view.selectedRange, NSMakeRange(0, value.length)));
            [view mouseUp:[view mouseEvent:NSEventTypeLeftMouseUp offset:inside clicks:3]];
            assert(NSEqualRanges(view.selectedRange, NSMakeRange(0, value.length)));
        }

        [view resetText:@"A中😀B"];
        view->recordEdits = YES;
        assert([view performKeyEquivalent:keyEvent(@"a", NSEventModifierFlagCommand)]);
        assert([view performKeyEquivalent:keyEvent(@"a", NSEventModifierFlagCommand)]);
        assert(view->editEvents == 2);
        assert(view->lastKind == VIVA_TEXT_COMMAND_EVENT);
        assert(view->lastCommand == GO_TEXT_SELECT_ALL);
        assert(view->selectionEvents == 0);
        view->recordEdits = NO;
        [view doCommandBySelector:@selector(selectAll:)];
        [view selectAll:nil];
        assert(view->selectionEvents == 1);
        [view resetText:@"A中😀B"];
        assert(![view performKeyEquivalent:keyEvent(@"a", NSEventModifierFlagCommand | NSEventModifierFlagShift)]);
        assert(![view performKeyEquivalent:keyEvent(@"a", NSEventModifierFlagControl)]);
        assert(![view performKeyEquivalent:keyEvent(@"q", NSEventModifierFlagCommand)]);
        assert(view->selectionEvents == 0);
        view->recordEdits = YES;
        assert([view performKeyEquivalent:keyEvent(@"A", NSEventModifierFlagCommand | NSEventModifierFlagCapsLock)]);
        assert(view->editEvents == 1 && view->lastCommand == GO_TEXT_SELECT_ALL);
        assert(view->selectionEvents == 0);
        RecordingInputContext *selectContext = [[RecordingInputContext alloc] init];
        view->recordingContext = selectContext;
        [view beginComposition];
        assert([view performKeyEquivalent:keyEvent(@"a", NSEventModifierFlagCommand)]);
        assert(selectContext->discards == 1);
        assert(view->editEvents == 3 && view->cancelEvents == 1 && view->lastCommand == GO_TEXT_SELECT_ALL);
        view->recordingContext = nil;
        [selectContext release];
        [view endComposition];
        [view resetText:@"drag selection"];
        [view enablePointerCallbacks];
        [view mouseDown:[view mouseEvent:NSEventTypeLeftMouseDown offset:0]];
        assert([view dragging]);
        view->recordEdits = YES;
        assert([view performKeyEquivalent:keyEvent(@"a", NSEventModifierFlagCommand)]);
        assert(![view dragging]);
        assert(view->editEvents == 1 && view->lastCommand == GO_TEXT_SELECT_ALL);
        [view disablePointerCallbacks];
        view->recordEdits = NO;

        for (NSString *value in @[@"", @"A中😀B", @"Ae\u0301👩‍💻🇨🇳Z"]) {
            [view resetText:value];
            for (CGFloat offset = -10; offset < 200; offset += 0.25) {
                NSUInteger index = [view textIndexForEvent:[view mouseEvent:NSEventTypeLeftMouseDown offset:offset]];
                assert(index <= value.length);
                assert(index == value.length || index == [value rangeOfComposedCharacterSequenceAtIndex:index].location);
            }
        }

        // The editor places its caret, selection and clicks at the boundaries of the line it
        // draws: they never go backwards, and a click at a boundary lands on it.
        [view resetText:@"Ab cd  ef"];
        CGFloat previous = -1;
        for (NSUInteger index = 0; index <= 9; index++) {
            CGFloat boundary = [view offsetForIndex:index];
            assert(boundary >= previous);
            previous = boundary;
            assert([view textIndexForEvent:[view mouseEvent:NSEventTypeLeftMouseDown offset:boundary + 0.01]] == index);
        }
        assert([view offsetForIndex:0] == 0);
        [view resetText:@"A中😀B"];
        for (NSUInteger index = 0; index <= 5; index++) {
            if (index == 3) {
                continue; // inside the emoji
            }
            CGFloat boundary = [view offsetForIndex:index];
            assert([view textIndexForEvent:[view mouseEvent:NSEventTypeLeftMouseDown offset:boundary + 0.01]] == index);
        }

        for (int alignment = 1; alignment <= 2; alignment++) {
            NSString *value = @"A中B";
            NSData *utf8 = [value dataUsingEncoding:NSUTF8StringEncoding];
            viva_text_input_config config = {0};
            config.enabled = 1;
            config.utf8 = utf8.bytes;
            config.utf8_length = utf8.length;
            config.x = 40;
            config.y = 80;
            config.width = 260;
            config.height = 32;
            config.font_size = 16;
            config.alpha = 1;
            config.alignment = alignment;
            assert([view updateTextInput:config] == 0);
            viva_editor_line line = [view newTextLine];
            CGFloat inset = MAX(0, 260 - line.shaped->width) / (alignment == 1 ? 2 : 1);
            viva_editor_line_free(line);
            for (NSUInteger index = 0; index <= value.length; index++) {
                CGFloat boundary = inset + [view offsetForIndex:index];
                assert([view textIndexForEvent:[view mouseEvent:NSEventTypeLeftMouseDown offset:boundary + 0.01]] == index);
            }
        }

        // A field that grows a row while someone composes keeps the input
        // method's marked text: the frame and caret follow the new layout, but
        // the session is neither discarded nor deactivated. A replacing update
        // of the same config still ends it.
        {
            NSString *value = @"ni";
            NSData *utf8 = [value dataUsingEncoding:NSUTF8StringEncoding];
            RecordingInputContext *context = [[RecordingInputContext alloc] init];
            view->recordingContext = context;
            [view resetText:value];
            [view setEditing:NO];
            viva_text_input_config composing = {0};
            composing.enabled = 1;
            composing.utf8 = utf8.bytes;
            composing.utf8_length = utf8.length;
            composing.x = 40;
            composing.y = 80;
            composing.width = 260;
            composing.height = 32;
            composing.font_size = 16;
            composing.alpha = 1;
            composing.marked_start = 0;
            composing.marked_length = 2;
            composing.has_marked_text = 1;
            composing.placed = 1;
            composing.caret_x = 70;
            composing.caret_y = 85;
            composing.caret_width = 1;
            composing.caret_height = 16;
            assert([view updateTextInput:composing] == 0);
            assert(context->discards == 0 && context->deactivations == 0 && context->activations == 1);
            assert([view hasMarkedText]);
            NSUInteger rebuilds = view->textureRebuilds;
            NSUInteger invalidations = context->invalidations;
            viva_text_input_config taller = composing;
            taller.y = 64;
            taller.height = 48;
            assert(viva_view_update_text_input_keeping_composition(view, taller) == 0);
            assert(context->discards == 0 && context->deactivations == 0 && context->activations == 1);
            assert(context->invalidations == invalidations + 1);
            assert([view hasMarkedText]);
            assert(NSEqualRanges([view markedRange], NSMakeRange(0, 2)));
            assert(NSEqualRects([view inputFrame], NSMakeRect(40, 64, 260, 48)));
            assert(view->textureRebuilds == rebuilds + 1);
            assert([view updateTextInput:composing] == 0);
            assert(context->discards == 1 && context->deactivations == 1);
            assert([view updateTextInput:(viva_text_input_config){0}] == 0);
            view->recordingContext = nil;
            [context release];
        }

        NSWindow *candidateWindow = [[NSWindow alloc] initWithContentRect:NSMakeRect(120, 120, 480, 320)
            styleMask:NSWindowStyleMaskBorderless backing:NSBackingStoreBuffered defer:NO];
        [candidateWindow setContentView:view];
        for (int alignment = 0; alignment <= 2; alignment++) {
            [view resetText:@"A中B"];
            [view setAlignment:alignment];
            viva_editor_line line = [view newTextLine];
            NSRect inputFrame = [view inputFrame];
            CGFloat inset = viva_editor_alignment_inset(line, inputFrame.size.width, alignment, NO);
            CGFloat caret = [view textOffsetForIndex:2 line:line];
            viva_editor_line_free(line);
            NSRect expectedLocal = NSMakeRect(inputFrame.origin.x + inset + caret,
                view.bounds.size.height - NSMaxY(inputFrame), 1, inputFrame.size.height);
            NSRect expectedScreen = [candidateWindow convertRectToScreen:[view convertRect:expectedLocal toView:nil]];
            NSRange actual = NSMakeRange(NSNotFound, 0);
            NSRect candidate = [view firstRectForCharacterRange:NSMakeRange(2, 0) actualRange:&actual];
            assert(NSEqualRanges(actual, NSMakeRange(2, 0)));
            assert(fabs(NSMinX(candidate) - NSMinX(expectedScreen)) < 0.01);
            if (alignment == 2) {
                NSRect endCandidate = [view firstRectForCharacterRange:NSMakeRange(3, 0) actualRange:NULL];
                NSRect field = [candidateWindow convertRectToScreen:[view convertRect:
                    NSMakeRect(inputFrame.origin.x, view.bounds.size.height - NSMaxY(inputFrame), inputFrame.size.width, inputFrame.size.height) toView:nil]];
                assert(NSMinX(endCandidate) < NSMaxX(field));
            }
        }
        // Two visual edges may have the same logical range. A geometry-only
        // update must move the candidate rectangle without ending marked text.
        {
            RecordingInputContext *context = [[RecordingInputContext alloc] init];
            view->recordingContext = context;
            NSString *value = @"a \u05d0\u05d1 z";
            NSData *utf8 = [value dataUsingEncoding:NSUTF8StringEncoding];
            [view resetText:value];
            [view setEditing:NO];
            viva_text_input_config config = {0};
            config.enabled = 1;
            config.utf8 = utf8.bytes;
            config.utf8_length = utf8.length;
            config.x = 40;
            config.y = 60;
            config.width = 300;
            config.height = 100;
            config.font_size = 16;
            config.placed = 1;
            config.selected_start = 2;
            config.marked_start = 2;
            config.marked_length = 2;
            config.has_marked_text = 1;
            config.caret_y = 85;
            config.caret_width = 2;
            config.caret_height = 19;
            config.caret_x = 75;
            assert([view updateTextInput:config] == 0);
            for (int edge = 0; edge < 2; edge++) {
                if (edge == 1) {
                    config.caret_x = 130;
                    assert(viva_view_update_text_input_keeping_composition(view, config) == 0);
                }
                NSRange actual = NSMakeRange(NSNotFound, 0);
                NSRect candidate = [view firstRectForCharacterRange:NSMakeRange(2, 0) actualRange:&actual];
                NSRect local = NSMakeRect(config.caret_x, view.bounds.size.height - config.caret_y - config.caret_height,
                    config.caret_width, config.caret_height);
                NSRect expected = [candidateWindow convertRectToScreen:[view convertRect:local toView:nil]];
                assert(NSEqualRanges(actual, NSMakeRange(2, 0)) && NSEqualRects(candidate, expected));
                assert(NSEqualRanges([view markedRange], NSMakeRange(2, 2)));
                assert(context->discards == 0 && context->deactivations == 0);
            }
            assert([view updateTextInput:(viva_text_input_config){0}] == 0);
            view->recordingContext = nil;
            [context release];
        }
        [candidateWindow setContentView:nil];
        [candidateWindow release];

        [view resetText:@"marked"];
        [view beginComposition];
        [view selectTextRange:view.selectedRange];
        assert(view->selectionEvents == 1);
        assert(![view hasMarkedText]);
        [view mouseDown:[view mouseEvent:NSEventTypeLeftMouseDown offset:0]];
        assert([view dragging]);
        assert([view hasCaretTimer]);
        assert([view updateTextInput:(viva_text_input_config){0}] == 0);
        assert(![view dragging]);
        assert(![view hasCaretTimer]);
        events = view->selectionEvents;
        [view mouseDragged:[view mouseEvent:NSEventTypeLeftMouseDragged offset:80]];
        [view selectAll:nil];
        assert(![view performKeyEquivalent:keyEvent(@"a", NSEventModifierFlagCommand)]);
        assert(view->selectionEvents == events);


        // Button events carry the system's click count; moves and drags carry 0.
        [view resetText:@""];
        [view setEditing:NO];
        [view enablePointerCallbacks];
        recordedCount = 0;
        [view mouseDown:[view buttonEvent:NSEventTypeLeftMouseDown clicks:1]];
        [view mouseUp:[view buttonEvent:NSEventTypeLeftMouseUp clicks:1]];
        [view mouseDown:[view buttonEvent:NSEventTypeLeftMouseDown clicks:2]];
        [view mouseDragged:[view buttonEvent:NSEventTypeLeftMouseDragged clicks:2]];
        [view mouseUp:[view buttonEvent:NSEventTypeLeftMouseUp clicks:2]];
        [view mouseDown:[view buttonEvent:NSEventTypeLeftMouseDown clicks:0]];
        const int wantKinds[] = {VIVA_POINTER_DOWN, VIVA_POINTER_UP, VIVA_POINTER_DOWN, VIVA_POINTER_MOVE, VIVA_POINTER_UP, VIVA_POINTER_DOWN};
        const int wantClicks[] = {1, 1, 2, 0, 2, 1};
        assert(recordedCount == 6);
        for (int index = 0; index < 6; index++) {
            assert(recordedKinds[index] == wantKinds[index]);
            assert(recordedClicks[index] == wantClicks[index]);
        }
        [view disablePointerCallbacks];
        [view setEditing:YES];

        // Return asks to submit; Shift, Option or Control with it ask for a line
        // break, and so do the selectors AppKit sends for a line break.
        [view resetText:@""];
        view->recordEdits = YES;
        const struct { NSEventModifierFlags flags; int command; } returns[] = {
            {0, VIVA_TEXT_INSERT_NEWLINE},
            {NSEventModifierFlagCapsLock, VIVA_TEXT_INSERT_NEWLINE},
            {NSEventModifierFlagShift, VIVA_TEXT_INSERT_LINE_BREAK},
            {NSEventModifierFlagOption, VIVA_TEXT_INSERT_LINE_BREAK},
            {NSEventModifierFlagControl, VIVA_TEXT_INSERT_LINE_BREAK},
            {NSEventModifierFlagShift | NSEventModifierFlagCommand, VIVA_TEXT_INSERT_LINE_BREAK},
        };
        for (size_t index = 0; index < sizeof(returns) / sizeof(returns[0]); index++) {
            view->returnFlags = returns[index].flags;
            NSUInteger before = view->editEvents;
            [view doCommandBySelector:@selector(insertNewline:)];
            assert(view->editEvents == before + 1);
            assert(view->lastKind == VIVA_TEXT_COMMAND_EVENT);
            assert(view->lastCommand == returns[index].command);
        }
        view->returnFlags = 0;
        [view doCommandBySelector:@selector(insertLineBreak:)];
        assert(view->lastCommand == VIVA_TEXT_INSERT_LINE_BREAK);
        [view doCommandBySelector:@selector(insertNewlineIgnoringFieldEditor:)];
        assert(view->lastCommand == VIVA_TEXT_INSERT_LINE_BREAK);
        [view doCommandBySelector:@selector(undo:)];
        assert(view->lastCommand == VIVA_TEXT_UNDO);
        [view doCommandBySelector:@selector(redo:)];
        assert(view->lastCommand == VIVA_TEXT_REDO);
        assert([view performKeyEquivalent:keyEvent(@"z", NSEventModifierFlagCommand)]);
        assert(view->lastCommand == VIVA_TEXT_UNDO);
        assert([view performKeyEquivalent:keyEvent(@"Z", NSEventModifierFlagCommand | NSEventModifierFlagShift)]);
        assert(view->lastCommand == VIVA_TEXT_REDO);

        // The navigation chords AppKit's key bindings turn into selectors: Option
        // moves and deletes by word, Command goes to the ends of the line, and
        // Command with Up and Down, like Home and End, to the ends of the text.
        // The numbers are platform.TextCommand's, which the Go test passes in.
        _Static_assert(VIVA_TEXT_MOVE_LINE_START == GO_TEXT_MOVE_LINE_START, "line start");
        _Static_assert(VIVA_TEXT_MOVE_LINE_END == GO_TEXT_MOVE_LINE_END, "line end");
        _Static_assert(VIVA_TEXT_MOVE_LINE_START_AND_MODIFY_SELECTION == GO_TEXT_MOVE_LINE_START_AND_MODIFY_SELECTION, "line start selection");
        _Static_assert(VIVA_TEXT_MOVE_LINE_END_AND_MODIFY_SELECTION == GO_TEXT_MOVE_LINE_END_AND_MODIFY_SELECTION, "line end selection");
        _Static_assert(VIVA_TEXT_MOVE_DOCUMENT_START == GO_TEXT_MOVE_DOCUMENT_START, "document start");
        _Static_assert(VIVA_TEXT_MOVE_DOCUMENT_END == GO_TEXT_MOVE_DOCUMENT_END, "document end");
        _Static_assert(VIVA_TEXT_MOVE_DOCUMENT_START_AND_MODIFY_SELECTION == GO_TEXT_MOVE_DOCUMENT_START_AND_MODIFY_SELECTION, "document start selection");
        _Static_assert(VIVA_TEXT_MOVE_DOCUMENT_END_AND_MODIFY_SELECTION == GO_TEXT_MOVE_DOCUMENT_END_AND_MODIFY_SELECTION, "document end selection");
        _Static_assert(VIVA_TEXT_MOVE_WORD_LEFT == GO_TEXT_MOVE_WORD_LEFT, "word left");
        _Static_assert(VIVA_TEXT_MOVE_WORD_RIGHT == GO_TEXT_MOVE_WORD_RIGHT, "word right");
        _Static_assert(VIVA_TEXT_MOVE_WORD_LEFT_AND_MODIFY_SELECTION == GO_TEXT_MOVE_WORD_LEFT_AND_MODIFY_SELECTION, "word left selection");
        _Static_assert(VIVA_TEXT_MOVE_WORD_RIGHT_AND_MODIFY_SELECTION == GO_TEXT_MOVE_WORD_RIGHT_AND_MODIFY_SELECTION, "word right selection");
        _Static_assert(VIVA_TEXT_DELETE_WORD_BACKWARD == GO_TEXT_DELETE_WORD_BACKWARD, "delete word backward");
        _Static_assert(VIVA_TEXT_DELETE_WORD_FORWARD == GO_TEXT_DELETE_WORD_FORWARD, "delete word forward");
        _Static_assert(VIVA_TEXT_DELETE_TO_LINE_START == GO_TEXT_DELETE_TO_LINE_START, "delete to line start");
        _Static_assert(VIVA_TEXT_DELETE_TO_LINE_END == GO_TEXT_DELETE_TO_LINE_END, "delete to line end");
        _Static_assert(VIVA_TEXT_CANCEL_COMPOSITION == GO_TEXT_CANCEL_COMPOSITION, "cancel composition");
        const struct { const char *selector; int command; } navigation[] = {
            {"moveWordLeft:", VIVA_TEXT_MOVE_WORD_LEFT},
            {"moveWordRight:", VIVA_TEXT_MOVE_WORD_RIGHT},
            {"moveWordLeftAndModifySelection:", VIVA_TEXT_MOVE_WORD_LEFT_AND_MODIFY_SELECTION},
            {"moveWordRightAndModifySelection:", VIVA_TEXT_MOVE_WORD_RIGHT_AND_MODIFY_SELECTION},
            {"deleteWordBackward:", VIVA_TEXT_DELETE_WORD_BACKWARD},
            {"deleteWordForward:", VIVA_TEXT_DELETE_WORD_FORWARD},
            {"moveToBeginningOfLine:", VIVA_TEXT_MOVE_LINE_START},
            {"moveToLeftEndOfLine:", VIVA_TEXT_MOVE_LINE_START},
            {"moveToEndOfLine:", VIVA_TEXT_MOVE_LINE_END},
            {"moveToRightEndOfLine:", VIVA_TEXT_MOVE_LINE_END},
            {"moveToBeginningOfLineAndModifySelection:", VIVA_TEXT_MOVE_LINE_START_AND_MODIFY_SELECTION},
            {"moveToLeftEndOfLineAndModifySelection:", VIVA_TEXT_MOVE_LINE_START_AND_MODIFY_SELECTION},
            {"moveToEndOfLineAndModifySelection:", VIVA_TEXT_MOVE_LINE_END_AND_MODIFY_SELECTION},
            {"moveToRightEndOfLineAndModifySelection:", VIVA_TEXT_MOVE_LINE_END_AND_MODIFY_SELECTION},
            {"moveToBeginningOfDocument:", VIVA_TEXT_MOVE_DOCUMENT_START},
            {"scrollToBeginningOfDocument:", VIVA_TEXT_MOVE_DOCUMENT_START},
            {"moveToEndOfDocument:", VIVA_TEXT_MOVE_DOCUMENT_END},
            {"scrollToEndOfDocument:", VIVA_TEXT_MOVE_DOCUMENT_END},
            {"moveToBeginningOfDocumentAndModifySelection:", VIVA_TEXT_MOVE_DOCUMENT_START_AND_MODIFY_SELECTION},
            {"moveToEndOfDocumentAndModifySelection:", VIVA_TEXT_MOVE_DOCUMENT_END_AND_MODIFY_SELECTION},
            {"deleteToBeginningOfLine:", VIVA_TEXT_DELETE_TO_LINE_START},
            {"deleteToEndOfLine:", VIVA_TEXT_DELETE_TO_LINE_END},
            {"deleteToBeginningOfParagraph:", VIVA_TEXT_DELETE_TO_LINE_START},
            {"deleteToEndOfParagraph:", VIVA_TEXT_DELETE_TO_LINE_END},
        };
        for (size_t index = 0; index < sizeof(navigation) / sizeof(navigation[0]); index++) {
            NSUInteger before = view->editEvents;
            [view doCommandBySelector:NSSelectorFromString(@(navigation[index].selector))];
            assert(view->editEvents == before + 1);
            assert(view->lastKind == VIVA_TEXT_COMMAND_EVENT);
            assert(view->lastCommand == navigation[index].command);
        }
        // The chords themselves, through AppKit's own key bindings: what each
        // key sends is the system's, and these are the commands it must become.
        // Command with Forward Delete is bound to nothing (noop:), so it stays so.
        {
            const struct { unichar character; unsigned short code; NSEventModifierFlags flags; int command; } chords[] = {
                {0x7f, 51, NSEventModifierFlagCommand, VIVA_TEXT_DELETE_TO_LINE_START},
                {0x7f, 51, NSEventModifierFlagOption, VIVA_TEXT_DELETE_WORD_BACKWARD},
                {NSDeleteFunctionKey, 117, NSEventModifierFlagOption, VIVA_TEXT_DELETE_WORD_FORWARD},
                {NSLeftArrowFunctionKey, 123, NSEventModifierFlagOption, VIVA_TEXT_MOVE_WORD_LEFT},
                {NSRightArrowFunctionKey, 124, NSEventModifierFlagOption | NSEventModifierFlagShift, VIVA_TEXT_MOVE_WORD_RIGHT_AND_MODIFY_SELECTION},
                {NSLeftArrowFunctionKey, 123, NSEventModifierFlagCommand, VIVA_TEXT_MOVE_LINE_START},
                {NSRightArrowFunctionKey, 124, NSEventModifierFlagCommand | NSEventModifierFlagShift, VIVA_TEXT_MOVE_LINE_END_AND_MODIFY_SELECTION},
                {NSUpArrowFunctionKey, 126, NSEventModifierFlagCommand, VIVA_TEXT_MOVE_DOCUMENT_START},
                {NSHomeFunctionKey, 115, 0, VIVA_TEXT_MOVE_DOCUMENT_START},
                {NSEndFunctionKey, 119, 0, VIVA_TEXT_MOVE_DOCUMENT_END},
                {NSDeleteFunctionKey, 117, NSEventModifierFlagCommand, -1},
            };
            for (size_t index = 0; index < sizeof(chords) / sizeof(chords[0]); index++) {
                NSString *characters = [NSString stringWithCharacters:&chords[index].character length:1];
                NSEvent *event = [NSEvent keyEventWithType:NSEventTypeKeyDown location:NSZeroPoint
                    modifierFlags:chords[index].flags timestamp:0 windowNumber:0 context:nil
                    characters:characters charactersIgnoringModifiers:characters isARepeat:NO
                    keyCode:chords[index].code];
                view->lastCommand = -1;
                [view interpretKeyEvents:@[event]];
                assert(view->lastCommand == chords[index].command);
            }
        }
        // A selector no key binding of ours stands for does nothing.
        NSUInteger unmapped = view->editEvents;
        [view doCommandBySelector:@selector(moveUp:)];
        assert(view->editEvents == unmapped);
        view->recordEdits = NO;

        // Clipboard shortcuts. A private pasteboard keeps the test away from the
        // user's clipboard.
        viva_test_pasteboard = [NSPasteboard pasteboardWithUniqueName];
        NSPasteboard *board = viva_test_pasteboard;
        NSEventModifierFlags command = NSEventModifierFlagCommand;

        // Copy: the selected UTF-16 range, emoji included, lands on the pasteboard.
        [view resetText:@"A中😀B"];
        view->recordEdits = YES;
        [view selectTextRange:NSMakeRange(1, 3)];
        assert([view performKeyEquivalent:keyEvent(@"c", command)]);
        assert([[board stringForType:NSPasteboardTypeString] isEqualToString:@"中😀"]);
        assert(view->editEvents == 0);

        // An empty selection leaves the pasteboard as it was.
        [board clearContents];
        [board setString:@"keep" forType:NSPasteboardTypeString];
        [view selectTextRange:NSMakeRange(2, 0)];
        assert([view performKeyEquivalent:keyEvent(@"c", command)]);
        assert([[board stringForType:NSPasteboardTypeString] isEqualToString:@"keep"]);

        // Cut copies, then emits an empty paste to delete the application selection.
        [view selectTextRange:NSMakeRange(0, 1)];
        assert([view performKeyEquivalent:keyEvent(@"x", command)]);
        assert([[board stringForType:NSPasteboardTypeString] isEqualToString:@"A"]);
        assert(view->editEvents == 1 && view->lastKind == VIVA_TEXT_PASTE &&
               view->lastCommand == 0);
        [view selectTextRange:NSMakeRange(2, 0)];
        NSUInteger clipboardEdits = view->editEvents;
        assert([view performKeyEquivalent:keyEvent(@"x", command)]);
        assert(view->editEvents == clipboardEdits);

        // A component-owned disjoint selection copies its prepared text even
        // though the native primary selection is collapsed.
        [view setCopyOverride:@"bc\n  " enabled:YES];
        NSUInteger previousCopies = copyRequests;
        vivaTestCutAllowed = 0;
        [board clearContents];
        [board setString:@"sentinel" forType:NSPasteboardTypeString];
        NSRange refusedSelection = view.selectedRange;
        [view cut:nil];
        assert(view->editEvents == clipboardEdits && copyRequests == previousCopies);
        assert(NSEqualRanges(view.selectedRange, refusedSelection));
        assert([[board stringForType:NSPasteboardTypeString] isEqualToString:@"sentinel"]);
        [view copy:nil];
        assert(copyRequests == previousCopies + 1);
        assert([[board stringForType:NSPasteboardTypeString] isEqualToString:@"bc\n  "]);
        vivaTestCutAllowed = 1;
        [view cut:nil];
        assert(copyRequests == previousCopies + 2);
        assert(view->editEvents == clipboardEdits + 1 && view->lastKind == VIVA_TEXT_PASTE &&
               view->lastCommand == 0);
        [view setCopyOverride:@"" enabled:YES];
        [board clearContents];
        [board setString:@"keep" forType:NSPasteboardTypeString];
        [view copy:nil];
        [view cut:nil];
        assert([[board stringForType:NSPasteboardTypeString] isEqualToString:@"keep"]);
        assert(view->editEvents == clipboardEdits + 1);
        [view setCopyOverride:nil enabled:YES];
        [view selectTextRange:NSMakeRange(0, 1)];
        [view copy:nil];
        [view cut:nil];
        assert([[board stringForType:NSPasteboardTypeString] isEqualToString:@"keep"]);
        assert(view->editEvents == clipboardEdits + 1);
        [view setCopyOverride:nil enabled:NO];

        [view resetText:@"preedit"];
        view->recordEdits = YES;
        [view selectTextRange:NSMakeRange(0, 3)];
        [view beginComposition];
        [board clearContents];
        [board setString:@"keep" forType:NSPasteboardTypeString];
        NSUInteger preeditEdits = view->editEvents;
        NSRange preeditSelection = view.selectedRange;
        [view cut:nil];
        assert(view->editEvents == preeditEdits && NSEqualRanges(view.selectedRange, preeditSelection));
        assert([[board stringForType:NSPasteboardTypeString] isEqualToString:@"keep"]);
        [view endComposition];

        // Paste inserts the pasteboard text; the case of the key does not matter.
        [board clearContents];
        [board setString:@"粘贴 text" forType:NSPasteboardTypeString];
        assert([view performKeyEquivalent:keyEvent(@"V", command)]);
        assert(view->lastKind == VIVA_TEXT_PASTE && [view->lastText isEqualToString:@"粘贴 text"]);

        // Single-line fields flatten line breaks and drop trailing ones;
        // multiline fields keep what was copied.
        [board clearContents];
        [board setString:@"one\r\ntwo\nthree\n" forType:NSPasteboardTypeString];
        [view paste:nil];
        assert([view->lastText isEqualToString:@"one two three"]);
        [view setMultiline:YES];
        [view paste:nil];
        assert([view->lastText isEqualToString:@"one\r\ntwo\nthree\n"]);
        [view setMultiline:NO];

        // An empty or non-text pasteboard inserts nothing, and says so: a field
        // that takes pictures then looks at the pasteboard's other formats.
        [board clearContents];
        clipboardEdits = view->editEvents;
        [view paste:nil];
        assert(view->editEvents == clipboardEdits + 1 && view->lastKind == VIVA_TEXT_PASTE_NO_TEXT);
        assert([view->lastText length] == 0);
        // Text that is only line breaks flattens to nothing and says nothing.
        [board setString:@"\n\r\n" forType:NSPasteboardTypeString];
        clipboardEdits = view->editEvents;
        [view paste:nil];
        assert(view->editEvents == clipboardEdits);
        [board clearContents];

        // A password field never exports its text but accepts a paste.
        [view setSecure:YES];
        [board clearContents];
        [board setString:@"clip" forType:NSPasteboardTypeString];
        [view selectTextRange:NSMakeRange(0, 2)];
        clipboardEdits = view->editEvents;
        assert([view performKeyEquivalent:keyEvent(@"c", command)]);
        assert([[board stringForType:NSPasteboardTypeString] isEqualToString:@"clip"]);
        assert([view performKeyEquivalent:keyEvent(@"x", command)]);
        assert([[board stringForType:NSPasteboardTypeString] isEqualToString:@"clip"]);
        assert(view->editEvents == clipboardEdits);
        assert([view performKeyEquivalent:keyEvent(@"v", command)]);
        assert(view->editEvents == clipboardEdits + 1 && [view->lastText isEqualToString:@"clip"]);
        [view setSecure:NO];

        // Only a bare Command chord counts, and only while a field is editing.
        clipboardEdits = view->editEvents;
        assert(![view performKeyEquivalent:keyEvent(@"v", command | NSEventModifierFlagShift)]);
        assert(![view performKeyEquivalent:keyEvent(@"v", NSEventModifierFlagControl)]);
        assert(![view performKeyEquivalent:keyEvent(@"v", command | NSEventModifierFlagOption)]);
        [view setEditing:NO];
        assert(![view performKeyEquivalent:keyEvent(@"v", command)]);
        assert(![view performKeyEquivalent:keyEvent(@"c", command)]);
        assert(view->editEvents == clipboardEdits);
        [view setEditing:YES];
        view->recordEdits = NO;
        viva_test_pasteboard = nil;

        // A single-line field gives composing Enter and Escape to the input
        // method; once committed, Enter is the application's key again.
        [view resetText:@"marked"];
        [view enableKeyCallbacks];
        view->recordEdits = YES;
        [view beginComposition];
        rawCount = 0;
        [view keyDown:keyEvent(@"\r", 0)];
        unichar escapeKey = 0x1b;
        [view keyDown:keyEvent([NSString stringWithCharacters:&escapeKey length:1], 0)];
        assert(rawCount == 0);
        [view endComposition];
        [view keyDown:keyEvent(@"\r", 0)];
        assert(rawCount == 1 && rawKeys[0] == VIVA_KEY_ENTER);
        view->recordEdits = NO;

        // Paging candidates need not change the marked text. A fallback Tab
        // command must not replace it, and focus traversal resumes afterwards.
        [view resetText:@"zhong"];
        [view enableKeyCallbacks];
        view->recordEdits = YES;
        view->fakeMarkedMode = 1;
        [view beginComposition];
        rawCount = 0;
        [view keyDown:keyEvent(@"\t", 0)];
        [view doCommandBySelector:@selector(insertTab:)];
        assert(rawCount == 0 && view->editEvents == 0 && [view composing]);
        [view endComposition];
        [view keyDown:keyEvent(@"\t", 0)];
        assert(rawCount == 1 && rawKeys[0] == VIVA_KEY_TAB);

        // An input method's explicit Escape cancellation is one distinct event.
        // A non-empty update, no update, an ordinary empty mark, Unmark and a
        // commit are not cancellation, and duplicate callbacks from the same
        // Escape interpretation do not emit a second one.
        [view resetText:@"A中B"];
        view->recordEdits = YES;
        rawCount = 0;
        NSEvent *escape = keyEvent([NSString stringWithCharacters:&escapeKey length:1], 0);
        NSUInteger edits = view->editEvents;
        NSUInteger cancels = view->cancelEvents;
        [view beginComposition];
        view->fakeMarkedMode = 2;
        [view keyDown:escape];
        assert(view->editEvents == edits + 1);
        assert(view->cancelEvents == cancels + 1);
        assert(view->lastKind == VIVA_TEXT_CANCEL_COMPOSITION);
        assert([view->lastText length] == 0);
        assert(rawCount == 0);

        edits = view->editEvents;
        cancels = view->cancelEvents;
        [view beginComposition];
        view->fakeMarkedMode = 3;
        [view keyDown:escape];
        assert(view->editEvents == edits + 1);
        assert(view->cancelEvents == cancels + 1);
        assert(view->lastKind == VIVA_TEXT_CANCEL_COMPOSITION);

        edits = view->editEvents;
        cancels = view->cancelEvents;
        [view beginComposition];
        view->fakeMarkedMode = 10;
        [view keyDown:escape];
        assert(view->editEvents == edits + 1);
        assert(view->cancelEvents == cancels + 1);
        assert(view->lastKind == VIVA_TEXT_CANCEL_COMPOSITION);

        edits = view->editEvents;
        cancels = view->cancelEvents;
        [view beginComposition];
        view->fakeMarkedMode = 4;
        [view keyDown:escape];
        assert(view->editEvents == edits + 1);
        assert(view->cancelEvents == cancels);
        assert(view->lastKind == VIVA_TEXT_SET_MARKED);
        assert([view->lastText isEqualToString:@"ni"]);

        edits = view->editEvents;
        cancels = view->cancelEvents;
        [view beginComposition];
        view->fakeMarkedMode = 7;
        [view keyDown:escape];
        // The emptied mark still left a composition, so it is committed.
        assert(view->editEvents == edits + 3);
        assert(view->cancelEvents == cancels);
        assert(view->lastKind == VIVA_TEXT_UNMARK);

        edits = view->editEvents;
        cancels = view->cancelEvents;
        [view beginComposition];
        view->fakeMarkedMode = 1;
        [view keyDown:escape];
        assert(view->editEvents == edits);
        assert(view->cancelEvents == cancels);

        edits = view->editEvents;
        cancels = view->cancelEvents;
        [view beginComposition];
        view->fakeMarkedMode = 5;
        [view keyDown:escape];
        assert(view->editEvents == edits + 1);
        assert(view->cancelEvents == cancels + 1);
        assert(view->lastKind == VIVA_TEXT_CANCEL_COMPOSITION);

        edits = view->editEvents;
        cancels = view->cancelEvents;
        [view beginComposition];
        view->fakeMarkedMode = 6;
        [view keyDown:escape];
        assert(view->editEvents == edits + 3);
        assert(view->cancelEvents == cancels + 1);
        assert(view->lastKind == VIVA_TEXT_UNMARK);

        edits = view->editEvents;
        cancels = view->cancelEvents;
        [view beginComposition];
        view->fakeMarkedMode = 8;
        [view keyDown:escape];
        assert(view->editEvents == edits + 1);
        assert(view->cancelEvents == cancels + 1);
        assert(view->lastKind == VIVA_TEXT_CANCEL_COMPOSITION);

        edits = view->editEvents;
        cancels = view->cancelEvents;
        [view beginComposition];
        view->fakeMarkedMode = 9;
        [view keyDown:escape];
        assert(view->editEvents == edits + 1);
        assert(view->cancelEvents == cancels);
        assert(view->lastKind == VIVA_TEXT_INSERT);
        assert([view->lastText isEqualToString:@"x"]);

        edits = view->editEvents;
        cancels = view->cancelEvents;
        [view beginComposition];
        view->fakeMarkedMode = 11;
        [view keyDown:escape];
        assert(view->editEvents == edits + 1);
        assert(view->cancelEvents == cancels);
        assert(view->lastKind == VIVA_TEXT_UNMARK);

        // A second Escape is a new interpretation and cancels again.
        edits = view->editEvents;
        cancels = view->cancelEvents;
        [view beginComposition];
        view->fakeMarkedMode = 2;
        [view keyDown:escape];
        [view keyDown:escape];
        assert(view->editEvents == edits + 2);
        assert(view->cancelEvents == cancels + 2);

        // Outside an Escape interpretation an empty mark and an empty insert
        // stay ordinary text events rather than being inferred as cancellation.
        // An empty mark that leaves a composition open commits it: AppKit has
        // no other end, and an open one would keep the input method's keys.
        edits = view->editEvents;
        cancels = view->cancelEvents;
        view->fakeMarkedMode = 0;
        [view beginComposition];
        [view setMarkedText:@"" selectedRange:NSMakeRange(0, 0) replacementRange:NSMakeRange(NSNotFound, 0)];
        assert(view->editEvents == edits + 2);
        assert(view->cancelEvents == cancels);
        assert(view->lastKind == VIVA_TEXT_UNMARK);
        // With nothing marked an empty mark is only the text event.
        edits = view->editEvents;
        [view endComposition];
        [view setMarkedText:@"" selectedRange:NSMakeRange(0, 0) replacementRange:NSMakeRange(NSNotFound, 0)];
        assert(view->editEvents == edits + 1);
        assert(view->lastKind == VIVA_TEXT_SET_MARKED);
        [view beginComposition];
        [view insertText:@"" replacementRange:NSMakeRange(NSNotFound, 0)];
        assert(view->editEvents == edits + 2);
        assert(view->cancelEvents == cancels);
        assert(view->lastKind == VIVA_TEXT_INSERT);

        // cancelOperation: is cancellation only while composing, and Escape
        // when idle still reaches the application as a raw key.
        edits = view->editEvents;
        cancels = view->cancelEvents;
        [view beginComposition];
        [view doCommandBySelector:@selector(cancelOperation:)];
        assert(view->editEvents == edits + 1);
        assert(view->cancelEvents == cancels + 1);
        assert(view->lastKind == VIVA_TEXT_CANCEL_COMPOSITION);
        [view endComposition];
        edits = view->editEvents;
        cancels = view->cancelEvents;
        [view doCommandBySelector:@selector(cancelOperation:)];
        assert(view->editEvents == edits);
        rawCount = 0;
        [view keyDown:escape];
        assert(rawCount == 1 && rawKeys[0] == VIVA_KEY_ESCAPE);
        assert(view->editEvents == edits);
        assert(view->cancelEvents == cancels);
        view->recordEdits = NO;

        // A terminal view: every key that is not text goes to the application
        // raw, text and composition go to the text system, the cursor is steady
        // and pasting says that it is a paste.
        [view resetText:@""];
        [view setTerminal:YES];
        [view enableKeyCallbacks];
        view->recordEdits = YES;
        rawCount = 0;
        NSEvent *controlC = [NSEvent keyEventWithType:NSEventTypeKeyDown location:NSZeroPoint
            modifierFlags:NSEventModifierFlagControl timestamp:0 windowNumber:0 context:nil characters:@"\x03"
            charactersIgnoringModifiers:@"c" isARepeat:NO keyCode:8];
        [view keyDown:controlC];
        // Control+C: the characters carry the control code, the base letter is "c".
        assert(rawCount == 1);
        assert(rawKeys[0] == 0 && rawModifiers[0] == VIVA_MODIFIER_CONTROL && strcmp(rawText[0], "c") == 0);
        rawCount = 0;
        unichar up = NSUpArrowFunctionKey;
        NSString *upText = [NSString stringWithCharacters:&up length:1];
        [view keyDown:keyEvent(upText, NSEventModifierFlagOption)];
        assert(rawCount == 1 && rawKeys[0] == VIVA_KEY_UP && rawModifiers[0] == VIVA_MODIFIER_ALT && rawText[0][0] == 0);
        unichar macDelete = 0x7f;
        [view keyDown:keyEvent([NSString stringWithCharacters:&macDelete length:1], 0)];
        assert(rawCount == 2 && rawKeys[1] == VIVA_KEY_BACKSPACE);
        unichar f5 = NSF5FunctionKey;
        [view keyDown:keyEvent([NSString stringWithCharacters:&f5 length:1], 0)];
        assert(rawCount == 3 && rawKeys[2] == VIVA_KEY_F1 + 4);
        // AppKit's window keeps Control+Tab for itself, so the view claims it as a
        // key equivalent and hands it to the application; the other Tab chords
        // are left to the normal key path.
        rawCount = 0;
        assert([view performKeyEquivalent:keyEvent(@"\t", NSEventModifierFlagControl)]);
        assert(rawCount == 1 && rawKeys[0] == VIVA_KEY_TAB && rawModifiers[0] == VIVA_MODIFIER_CONTROL && rawText[0][0] == 0);
        unichar backTab = NSBackTabCharacter;
        assert([view performKeyEquivalent:keyEvent([NSString stringWithCharacters:&backTab length:1],
            NSEventModifierFlagControl | NSEventModifierFlagShift)]);
        assert(rawCount == 2 && rawKeys[1] == VIVA_KEY_TAB && rawModifiers[1] == (VIVA_MODIFIER_CONTROL | VIVA_MODIFIER_SHIFT));
        assert(![view performKeyEquivalent:keyEvent(@"\t", 0)]);
        assert(![view performKeyEquivalent:keyEvent(@"\t", NSEventModifierFlagShift)]);
        assert(![view performKeyEquivalent:keyEvent(@"\t", NSEventModifierFlagCommand)]);
        assert(![view performKeyEquivalent:keyEvent(@"\t", NSEventModifierFlagControl | NSEventModifierFlagCommand)]);
        // A Control chord is claimed before AppKit can match a main-menu key
        // equivalent: the application gets it as a shortcut event first, and
        // the terminal receives what the application declines.
        assert([view performKeyEquivalent:controlC]);
        assert(rawCount == 3 && rawKeys[2] == 0 && rawModifiers[2] == VIVA_MODIFIER_CONTROL &&
            strcmp(rawText[2], "c") == 0);
        // A Command chord still goes through AppKit's menus (Toggle Full Screen).
        assert(![view performKeyEquivalent:keyEvent(@"f",
            NSEventModifierFlagControl | NSEventModifierFlagCommand)]);
        assert(rawCount == 3);
        rawCount = 0;
        [view beginComposition];
        assert(![view performKeyEquivalent:keyEvent(@"\t", NSEventModifierFlagControl)] && rawCount == 0);
        [view endComposition];
        // Plain text and composition never come out raw.
        rawCount = 0;
        [view keyDown:keyEvent(@"a", 0)];
        [view keyDown:keyEvent(@"A", NSEventModifierFlagShift)];
        [view keyDown:keyEvent(@" ", 0)];
        assert(rawCount == 0);
        [view beginComposition];
        [view keyDown:keyEvent(upText, 0)];
        [view keyDown:keyEvent(@"\r", 0)];
        assert(rawCount == 0);
        [view endComposition];
        // The cursor does not blink and a click does not start a selection.
        [view restartCaretBlink];
        assert(![view hasCaretTimer]);
        [view mouseDown:[view mouseEvent:NSEventTypeLeftMouseDown offset:2]];
        assert(![view dragging] && view->selectionEvents == 0);
        // Command+V pastes untouched, line breaks and all; the other editing
        // chords are not claimed.
        NSPasteboard *terminalBoard = [NSPasteboard pasteboardWithName:@"viva.test.terminal"];
        viva_test_pasteboard = terminalBoard;
        [terminalBoard clearContents];
        [terminalBoard setString:@"ls\nrm\r\n" forType:NSPasteboardTypeString];
        NSUInteger pastes = view->editEvents;
        assert([view performKeyEquivalent:keyEvent(@"v", NSEventModifierFlagCommand)]);
        assert(view->editEvents == pastes + 1 && view->lastKind == VIVA_TEXT_PASTE);
        assert([view->lastText isEqualToString:@"ls\nrm\r\n"]);
        // An input source can resolve Command+V to v while exposing a
        // different text character when Command is ignored.
        NSEvent *imePaste = [NSEvent keyEventWithType:NSEventTypeKeyDown location:NSZeroPoint
            modifierFlags:NSEventModifierFlagCommand timestamp:0 windowNumber:0 context:nil
            characters:@"v" charactersIgnoringModifiers:@"女" isARepeat:NO keyCode:9];
        pastes = view->editEvents;
        assert([view performKeyEquivalent:imePaste]);
        assert(view->editEvents == pastes + 1 && view->lastKind == VIVA_TEXT_PASTE);
        assert([view->lastText isEqualToString:@"ls\nrm\r\n"]);
        // The application shortcut/raw-key path uses the same identity.
        rawCount = 0;
        [view keyDown:imePaste];
        assert(rawCount == 1 && strcmp(rawText[0], "v") == 0 && rawModifiers[0] == VIVA_MODIFIER_META);
        // Identity is independent of the input source's text. Shift remains
        // meaningful, while Control/Option must not turn a Command shortcut
        // into a control code or an Option-generated symbol.
        for (NSArray<NSString *> *pair in @[@[@"c", @"金"], @[@"a", @"日"],
                @[@"f", @"火"], @[@"v", @"м"], @[@"V", @"女"]]) {
            NSEvent *shortcut = [NSEvent keyEventWithType:NSEventTypeKeyDown location:NSZeroPoint
                modifierFlags:NSEventModifierFlagCommand timestamp:0 windowNumber:0 context:nil
                characters:pair[0] charactersIgnoringModifiers:pair[1] isARepeat:NO keyCode:0];
            assert([viva_key_characters(shortcut) isEqualToString:pair[0]]);
        }
        // Control and Option must not change what the Command chord means,
        // whatever the layout maps the physical key to: compare against the
        // same key with Command alone.
        NSEvent *commandV = viva_test_keyboard_event(9, kCGEventFlagMaskCommand);
        assert([viva_key_characters(viva_test_keyboard_event(9,
            kCGEventFlagMaskCommand | kCGEventFlagMaskAlternate)) isEqualToString:viva_key_characters(commandV)]);
        assert([viva_key_characters(viva_test_keyboard_event(9,
            kCGEventFlagMaskCommand | kCGEventFlagMaskControl)) isEqualToString:viva_key_characters(commandV)]);
        // Named keys keep their NSEvent character. Re-applying the modifiers
        // would turn them into control codes (Up became U+001E, Forward
        // Delete U+007F) and the application would lose the key.
        NSEvent *commandOptionUp =
            viva_test_keyboard_event(126, kCGEventFlagMaskCommand | kCGEventFlagMaskAlternate);
        assert([viva_key_characters(commandOptionUp) isEqualToString:commandOptionUp.charactersIgnoringModifiers]);
        rawCount = 0;
        [view keyDown:commandOptionUp];
        assert(rawCount == 1 && rawKeys[0] == VIVA_KEY_UP && rawModifiers[0] == (VIVA_MODIFIER_META | VIVA_MODIFIER_ALT));
        NSEvent *commandControlDelete =
            viva_test_keyboard_event(117, kCGEventFlagMaskCommand | kCGEventFlagMaskControl);
        rawCount = 0;
        [view keyDown:commandControlDelete];
        assert(rawCount == 1 && rawKeys[0] == VIVA_KEY_DELETE);
        NSEvent *commandOptionBackspace =
            viva_test_keyboard_event(51, kCGEventFlagMaskCommand | kCGEventFlagMaskAlternate);
        assert([viva_key_characters(commandOptionBackspace) isEqualToString:commandOptionBackspace.charactersIgnoringModifiers]);
        assert([viva_key_characters(controlC) isEqualToString:@"c"]);
        NSEvent *optionV = [NSEvent keyEventWithType:NSEventTypeKeyDown location:NSZeroPoint
            modifierFlags:NSEventModifierFlagOption timestamp:0 windowNumber:0 context:nil
            characters:@"√" charactersIgnoringModifiers:@"v" isARepeat:NO keyCode:9];
        assert([viva_key_characters(optionV) isEqualToString:@"v"]);
        assert(![view performKeyEquivalent:keyEvent(@"a", NSEventModifierFlagCommand)]);
        assert(![view performKeyEquivalent:keyEvent(@"x", NSEventModifierFlagCommand)]);
        // A terminal receives the non-text paste so it can handle images.
        [terminalBoard clearContents];
        pastes = view->editEvents;
        [view paste:nil];
        assert(view->editEvents == pastes + 1 && view->lastKind == VIVA_TEXT_PASTE_NO_TEXT);
        assert([view->lastText length] == 0);
        // Moving the editor does not cancel a composition and checks its size.
        [view beginComposition];
        assert([view moveTextInputToFrame:NSMakeRect(100, 50, 8, 16)] == 0);
        assert([view composing] && [view frameX] == 100);
        assert([view moveTextInputToFrame:NSMakeRect(100, 50, 0, 16)] == 1);
        [view setTerminal:NO];
        assert([view moveTextInputToFrame:NSMakeRect(100, 50, 8, 16)] == 1);
        [view endComposition];
        view->recordEdits = NO;
        viva_test_pasteboard = nil;

        // A surface that shows another machine's desktop keeps the host's input
        // method off its keys (DisableIME): a printable key is the remote's own
        // key, delivered raw with its identity and what it types, and no
        // composition is opened for it.
        RecordingInputContext *method = [[RecordingInputContext alloc] init];
        view->recordingContext = method;
        [view resetText:@""];
        [view setTerminal:YES];
        [view setKeyReleases:YES];
        [view setDisableIME:YES];
        [view enableKeyCallbacks];
        view->recordEdits = YES;
        NSUInteger desktopEdits = view->editEvents;
        rawEventCount = 0;
        [view keyDown:keyEvent(@"z", 0)];
        assert(rawEventCount == 1);
        // The key's identity is the layout's own base character, which a
        // synthetic event has no physical key to resolve here; what it types
        // is the event's character.
        assert(strcmp(rawEventTyped[0], "z") == 0);
        assert(method->handles == 0);
        assert(view->editEvents == desktopEdits);
        assert(![view composing]);
        // A named key keeps going to the application, and a composition that
        // was in flight is impossible: nothing here would own a key.
        rawEventCount = 0;
        [view keyDown:keyEvent(@"\r", 0)];
        assert(rawEventCount == 1 && rawEventKeys[0] == VIVA_KEY_ENTER);
        assert(view->editEvents == desktopEdits);
        rawEventCount = 0;
        unichar remoteBackspace = 0x7f;
        [view keyDown:keyEvent([NSString stringWithCharacters:&remoteBackspace length:1], 0)];
        assert(rawEventCount == 1 && rawEventKeys[0] == VIVA_KEY_BACKSPACE);
        assert(view->editEvents == desktopEdits);
        // With the method back on, the same key reaches it again.
        [view setDisableIME:NO];
        rawEventCount = 0;
        [view keyDown:keyEvent(@"z", 0)];
        assert(method->handles > 0);
        [view setKeyReleases:NO];
        [view setTerminal:NO];
        view->recordEdits = NO;
        view->recordingContext = nil;
        [method release];
        // A masked secure field keeps the host input method off its keys too,
        // but it is not a raw keyboard: Backspace and the other editing keys
        // still reach its text editor as commands, while plain characters
        // insert directly without a composition.
        [view resetText:@"secret"];
        [view setSecure:YES];
        [view setDisableIME:YES];
        [view enableKeyCallbacks];
        RecordingInputContext *secureContext = [[RecordingInputContext alloc] init];
        view->recordingContext = secureContext;
        view->recordEdits = YES;
        rawCount = 0;
        rawEventCount = 0;
        unichar secureBackspace = 0x7f;
        [view keyDown:keyEvent([NSString stringWithCharacters:&secureBackspace length:1], 0)];
        assert(rawCount == 0 && rawEventCount == 0);
        assert(secureContext->handles == 0);
        assert(view->editEvents == 1);
        assert(view->lastKind == VIVA_TEXT_COMMAND_EVENT);
        assert(view->lastCommand == VIVA_TEXT_DELETE_BACKWARD);
        unichar secureForwardDelete = NSDeleteFunctionKey;
        [view keyDown:keyEvent([NSString stringWithCharacters:&secureForwardDelete length:1], 0)];
        assert(rawCount == 0 && rawEventCount == 0);
        assert(secureContext->handles == 0);
        assert(view->editEvents == 2 && view->lastCommand == VIVA_TEXT_DELETE_FORWARD);
        unichar secureLeft = NSLeftArrowFunctionKey;
        [view keyDown:keyEvent([NSString stringWithCharacters:&secureLeft length:1], 0)];
        assert(rawCount == 0 && rawEventCount == 0);
        assert(secureContext->handles == 0);
        assert(view->editEvents == 3 && view->lastCommand == VIVA_TEXT_MOVE_LEFT);
        [view keyDown:keyEvent(@"z", 0)];
        assert(rawCount == 0 && rawEventCount == 0);
        assert(secureContext->handles == 0);
        assert(view->editEvents == 4);
        assert(view->lastKind == VIVA_TEXT_INSERT);
        assert([view->lastText isEqualToString:@"z"]);
        [view keyDown:keyEvent([NSString stringWithCharacters:&secureBackspace length:1], NSEventModifierFlagOption)];
        assert(view->editEvents == 5 && view->lastCommand == VIVA_TEXT_DELETE_WORD_BACKWARD);
        assert(rawCount == 0 && rawEventCount == 0 && secureContext->handles == 0);
        [view keyDown:keyEvent([NSString stringWithCharacters:&secureBackspace length:1], NSEventModifierFlagCommand)];
        assert(view->editEvents == 6 && view->lastCommand == VIVA_TEXT_DELETE_TO_LINE_START);
        assert(rawCount == 0 && rawEventCount == 0 && secureContext->handles == 0);
        // Enter and Escape are still the application's keys in a single-line
        // field rather than text commands.
        rawCount = 0;
        [view keyDown:keyEvent(@"\r", 0)];
        assert(rawCount == 1 && rawKeys[0] == VIVA_KEY_ENTER);
        assert(view->editEvents == 6);
        rawCount = 0;
        unichar secureEscape = 0x1b;
        [view keyDown:keyEvent([NSString stringWithCharacters:&secureEscape length:1], 0)];
        assert(rawCount == 1 && rawKeys[0] == VIVA_KEY_ESCAPE);
        assert(view->editEvents == 6);
        // A multi-line field edits Return as a text command, with the line
        // break modifiers AppKit gives it.
        rawCount = 0;
        [view setMultiline:YES];
        [view keyDown:keyEvent(@"\r", 0)];
        assert(view->editEvents == 7 && view->lastCommand == VIVA_TEXT_INSERT_NEWLINE);
        [view keyDown:keyEvent(@"\r", NSEventModifierFlagShift)];
        assert(view->editEvents == 8 && view->lastCommand == VIVA_TEXT_INSERT_LINE_BREAK);
        [view keyDown:keyEvent(@"\r", NSEventModifierFlagOption)];
        assert(view->editEvents == 9 && view->lastCommand == VIVA_TEXT_INSERT_LINE_BREAK);
        [view keyDown:keyEvent(@"\r", NSEventModifierFlagControl)];
        assert(view->editEvents == 10 && view->lastCommand == VIVA_TEXT_INSERT_LINE_BREAK);
        unichar secureBackspaceChar = 0x08;
        [view keyDown:keyEvent([NSString stringWithCharacters:&secureBackspaceChar length:1], 0)];
        assert(view->editEvents == 11 && view->lastCommand == VIVA_TEXT_DELETE_BACKWARD);
        assert(rawCount == 0 && rawEventCount == 0 && secureContext->handles == 0);
        view->recordingContext = nil;
        [secureContext release];
        view->recordEdits = NO;
        [view setMultiline:NO];
        [view setDisableIME:NO];
        [view setSecure:NO];

        // No composition session opens for such a surface, and one that does not
        // ask for that still activates the input context.
        {
            RecordingInputContext *context = [[RecordingInputContext alloc] init];
            view->recordingContext = context;
            [view resetText:@""];
            [view setEditing:NO];
            viva_text_input_config remote = {0};
            remote.enabled = 1;
            remote.x = 40;
            remote.y = 80;
            remote.width = 260;
            remote.height = 32;
            remote.font_size = 16;
            remote.alpha = 1;
            remote.terminal = 1;
            remote.key_releases = 1;
            remote.disable_ime = 1;
            // An application that mirrors a composition anyway must not make
            // the host's method open one here.
            remote.has_marked_text = 1;
            assert([view updateTextInput:remote] == 0);
            assert(context->activations == 0 && context->deactivations == 0);
            assert(![view hasMarkedText]);
            remote.disable_ime = 0;
            remote.has_marked_text = 0;
            assert([view updateTextInput:remote] == 0);
            assert(context->activations == 1 && context->deactivations == 1);
            assert([view updateTextInput:(viva_text_input_config){0}] == 0);
            view->recordingContext = nil;
            [context release];
        }

        // A terminal's preedit is laid on the terminal's cells, as its grid is: a wide
        // character takes two, a combining mark none, and the caret, the hit test and the
        // candidate window follow them, not the advances of the font.
        [view resetText:@"A中e\u0301好b"];
        [view setTerminal:YES];
        [view setCellWidth:10];
        {
            // UTF-16 units: A 0, 中 1, e 2, the mark 3, 好 4, b 5; the cell column of the
            // boundary before each, and the end.
            const int columns[] = {0, 1, 3, 4, 4, 6, 7};
            for (NSUInteger index = 0; index <= 6; index++) {
                assert([view offsetForIndex:index] == columns[index] * 10.0);
            }
            NSPoint origin = NSMakePoint([view frameX], 0);
            assert([view textIndexForLocalPoint:NSMakePoint(origin.x - 5, 0)] == 0);
            assert([view textIndexForLocalPoint:NSMakePoint(origin.x + 14, 0)] == 1);
            assert([view textIndexForLocalPoint:NSMakePoint(origin.x + 33, 0)] == 2);
            // Between the base and its mark is no boundary: the nearer edge of the pair is.
            assert([view textIndexForLocalPoint:NSMakePoint(origin.x + 36, 0)] == 4);
            assert([view textIndexForLocalPoint:NSMakePoint(origin.x + 500, 0)] == 6);
        }
        [view setTerminal:NO];

        // When a native subview (such as a WKWebView) owns first responder, VivaView
        // must yield performKeyEquivalent: to it even if a canvas text field stayed enabled.
        {
            NSWindow *hostWindow = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 400, 300)
                                                               styleMask:NSWindowStyleMaskTitled
                                                                 backing:NSBackingStoreBuffered
                                                                   defer:NO];
            hostWindow.contentView = view;
            [view resetText:@"keep canvas text"];
            view->recordEdits = YES;
            RecordingSubview *child = [[RecordingSubview alloc] initWithFrame:NSMakeRect(0, 0, 200, 200)];
            [view addSubview:child];
            assert([hostWindow makeFirstResponder:child]);
            // Control+Tab is claimed before the subview check: a page that owns
            // the keyboard must not take the tab-switch chord from the application.
            rawCount = 0;
            assert([view performKeyEquivalent:keyEvent(@"\t", NSEventModifierFlagControl)]);
            assert(rawCount == 1 && rawKeys[0] == VIVA_KEY_TAB && rawModifiers[0] == VIVA_MODIFIER_CONTROL);
            assert(child->keyEquivalents == 0);
            assert([view performKeyEquivalent:keyEvent(@"a", NSEventModifierFlagCommand)]);
            assert([view performKeyEquivalent:keyEvent(@"c", NSEventModifierFlagCommand)]);
            assert(child->keyEquivalents == 2);
            assert(view->editEvents == 0);
            [child removeFromSuperview];
            [child release];
            hostWindow.contentView = nil;
            [hostWindow release];
            view->recordEdits = NO;
        }

        [view resetText:@"close"];
        [view mouseDown:[view mouseEvent:NSEventTypeLeftMouseDown offset:0]];
        [view shutdownTextInput];
        assert(![view dragging]);
        assert(![view hasCaretTimer]);
        printf("native selection passed; view instance bytes=%zu; unchanged selections=1000, events=0, texture rebuilds=0\n",
               class_getInstanceSize([VivaMetalView class]));
        [view release];
    }
    return 0;
}

// The promised content callbacks the drag source reports to Go.
int vivaFilePromiseContent(intptr_t drag, int item, const char *path) { return 1; }
void vivaFileDragFinished(intptr_t drag) {}
