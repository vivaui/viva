#!/bin/sh
# Runs the pure-Go benchmarks a change must not regress and writes one
# `go test -bench` stream that tools/perfhistory compare can read. The set
# covers scene diffing, renderer updates, input routing, text, wrapping and
# painter pages; GPU, window and platform benchmarks stay out so the job can run
# on a shared Linux runner.
#
#   benchmarks/ci.sh /tmp/base.txt          # in a base checkout or worktree
#   VIVA_ROOT=../base benchmarks/ci.sh /tmp/base.txt   # from the candidate tree
#   benchmarks/ci.sh /tmp/head.txt          # in the candidate tree
#   go run ./tools/perfhistory compare -require-base -threshold 0.20 -min-ns 100 /tmp/base.txt < /tmp/head.txt
set -eu

out=${1:?usage: ci.sh OUTFILE}
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
. "$here/run.sh"
root=${VIVA_ROOT:-"$here/.."}
: >"$out"

run() {
    pkg=$1
    shift
    run_benchmarks "$root" "$pkg" 200ms 5 "$@" >>"$out"
}

run ./internal/scene SceneNoChanges SceneLocalizedUpdate
run ./internal/render StoreAppendTail StoreDeleteAndAppend StoreDeleteShrink StoreLocalizedUpdate
run ./internal/input HitTest10KMiss FocusNext10K
run ./internal/textcache WorkingSet
run ./text CursorMoveMixedText ReplaceComposition TypingWithUndoHistory TypeInLargeDocument
run ./text/pinyin MatchInitials MatchFull MatchMiss
run ./gfx WrapRows WrapLines DrawIcon
run ./base TextareaLayoutOpen TextareaLayoutAppendLine FieldFollowAppendedLine
run ./ui ScrolledRows3000Change ScrolledRows3000Hover List100k
run ./components CheckboxPaint MarkdownLayout MarkdownSteadyPaint MarkdownViewClippedPaintSteady MarkdownCaretAtHit CodeEditorRelayoutOnEdit
run ./app PainterLabelledPage PainterLabelledPageOneChanged PainterSteadyStateRepaint PainterIconPageHoverToggle PainterModalToggle PainterFirstFrame PainterEmptyWindow PointerCaretOwnership

# The PR introducing a benchmark has no sample for it on the base revision.
# Only the base checkout can omit these new fixtures.
if [ -z "${VIVA_ROOT:-}" ] || grep -q '^func BenchmarkStyledWidthLayout(' "$root/gfx/text_widths_test.go"; then
    run ./gfx StyledWidthLayout
fi
if [ -z "${VIVA_ROOT:-}" ] || grep -q '^func BenchmarkStoreMiddleEdits(' "$root/internal/render/store_bench_test.go"; then
    run ./internal/render StoreMiddleEdits
fi

if [ -z "${VIVA_ROOT:-}" ] || grep -q '^func BenchmarkLabelPatch(' "$root/internal/framebuild/framebuild_test.go"; then
    run ./internal/framebuild LabelPatch
fi

if [ -z "${VIVA_ROOT:-}" ] || grep -q '^func BenchmarkMixedLabelPatch(' "$root/internal/framebuild/framebuild_test.go"; then
    run ./internal/framebuild MixedLabelPatch
fi
if [ -z "${VIVA_ROOT:-}" ] || grep -qs '^func BenchmarkSurroundingComposition(' "$root/internal/platform/linux/surrounding_test.go"; then
    run ./internal/platform/linux SurroundingComposition
fi
if [ -z "${VIVA_ROOT:-}" ] || grep -qs '^func BenchmarkIndexedSurrounding(' "$root/internal/platform/linux/surrounding_test.go"; then
    run ./internal/platform/linux IndexedSurrounding
fi
if [ -z "${VIVA_ROOT:-}" ] || grep -qs '^func BenchmarkEditorCaretLine(' "$root/internal/platform/text_index_test.go"; then
    run ./internal/platform EditorCaretLine ReconvertLongLine
fi
if [ -z "${VIVA_ROOT:-}" ] || grep -qs '^func BenchmarkScrollIdentifiedRows(' "$root/internal/softscene/scroll_test.go"; then
    run ./internal/softscene ScrollIdentifiedRows
fi
