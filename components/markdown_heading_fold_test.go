package components

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/markdown"
)

func TestMarkdownHeadingPrefixIsNonCopyableAndReportsHeadings(t *testing.T) {
	src := "# Overview\n\nBody paragraph.\n\n## Install\n\nDetails.\n"
	view, doc := layoutMarkdown(t, src, 360, MarkdownStyle{
		Size: 13,
		HeadingBlock: func(index int) MarkdownHeadingStyle {
			switch index {
			case 0:
				return MarkdownHeadingStyle{Prefix: "1", LeftInset: 20}
			case 2:
				return MarkdownHeadingStyle{Prefix: "1.1", LeftInset: 20, FoldedBadge: "…"}
			default:
				return MarkdownHeadingStyle{}
			}
		},
	})
	if got := len(doc.Blocks); got != 4 {
		t.Fatalf("blocks = %d, want 4", got)
	}
	headings := view.Headings()
	if len(headings) != 2 {
		t.Fatalf("headings = %d, want 2", len(headings))
	}
	if headings[0].Block != 0 || headings[0].Level != 1 {
		t.Fatalf("first heading = %+v, want block 0 level 1", headings[0])
	}
	if headings[1].Block != 2 || headings[1].Level != 2 {
		t.Fatalf("second heading = %+v, want block 2 level 2", headings[1])
	}
	plain := string(view.plain)
	if strings.Contains(plain, "1.1") || strings.Contains(plain, "…") {
		t.Fatalf("non-copyable heading decoration leaked into plain text: %q", plain)
	}
	if !strings.Contains(plain, "Overview") || !strings.Contains(plain, "Install") {
		t.Fatalf("plain text missing heading titles: %q", plain)
	}
}

func TestMarkdownBlockHiddenPreservesIndicesAnchorsAndCodeBlocks(t *testing.T) {
	src := "# First\n\nHidden body.\n\n```go\nfmt.Println(1)\n```\n\n# Second\n\nVisible [link](https://example.com).\n\n```go\nfmt.Println(2)\n```\n"
	full, doc := layoutMarkdown(t, src, 400, MarkdownStyle{
		Size: 13,
	})
	if len(doc.Blocks) != 6 {
		t.Fatalf("blocks = %d, want 6", len(doc.Blocks))
	}
	folded, _ := layoutMarkdown(t, src, 400, MarkdownStyle{
		Size: 13,
		BlockHidden: func(index int) bool {
			return index == 1 || index == 2
		},
	})
	if folded.Height() >= full.Height() {
		t.Fatalf("folded height %v should be smaller than full height %v", folded.Height(), full.Height())
	}
	if _, ok := folded.BlockAnchorTop(1); ok {
		t.Fatalf("hidden block 1 unexpectedly reported an anchor top")
	}
	if _, ok := folded.BlockAnchorTop(3); !ok {
		t.Fatalf("visible block 3 missing anchor top")
	}
	if top, bottom, ok := folded.BlockAnchorBounds(5); !ok || bottom <= top {
		t.Fatalf("visible block 5 bounds = (%v, %v, %v), want valid span", top, bottom, ok)
	}
	codes := folded.Codes()
	if len(codes) != 1 {
		t.Fatalf("visible codes = %d, want 1", len(codes))
	}
	if strings.TrimSpace(codes[0].Text) != "fmt.Println(2)" {
		t.Fatalf("visible code text = %q, want fmt.Println(2)", codes[0].Text)
	}
	if folded.LinkCount() != 1 || folded.Link(0) != "https://example.com" {
		t.Fatalf("visible link = %d %q, want 1 https://example.com", folded.LinkCount(), folded.Link(0))
	}
	if y, ok := folded.YAtSource(src, doc.Blocks[3].Start); !ok || y <= 0 {
		t.Fatalf("YAtSource for visible heading after folded section = (%v, %v)", y, ok)
	}
}

func TestMarkdownHeadingDecorationSteadyPaintZeroAllocs(t *testing.T) {
	src := "# One\n\nHidden body.\n\n## Two\n\nVisible paragraph.\n"
	var doc markdown.Document
	doc.Parse(src)
	canvas := markdownCanvas()
	var view MarkdownView
	look := MarkdownLookFor(gfx.DarkTheme())
	style := MarkdownStyle{
		Size: 13,
		HeadingBlock: func(index int) MarkdownHeadingStyle {
			switch index {
			case 0:
				return MarkdownHeadingStyle{Prefix: "1", LeftInset: 20, FoldedBadge: "…"}
			case 2:
				return MarkdownHeadingStyle{Prefix: "1.1", LeftInset: 20}
			default:
				return MarkdownHeadingStyle{}
			}
		},
		BlockHidden: func(index int) bool { return index == 1 },
	}
	view.Layout(canvas, style, &doc, 400)
	paint := MarkdownPaint{Look: look, Links: gfx.Scope(3), Clip: gfx.Rect{Width: 400, Height: 600}}
	// Warm up canvas backing slices before measuring steady-state paint allocations.
	canvas.Reset()
	view.Paint(canvas, paint)
	allocs := testing.AllocsPerRun(50, func() {
		canvas.Reset()
		view.Paint(canvas, paint)
	})
	if allocs != 0 {
		t.Fatalf("steady Paint with HeadingBlock/BlockHidden allocated %.2f allocs/op, want 0", allocs)
	}
}

func TestMarkdownBlockHiddenDisablesStaleIncrementalResume(t *testing.T) {
	canvas := markdownCanvas()
	var doc markdown.Document
	var view MarkdownView
	base := "# One\n\nBody paragraph.\n"
	doc.Parse(base)
	view.Layout(canvas, MarkdownStyle{
		Size:        13,
		BlockHidden: func(index int) bool { return index == 1 },
	}, &doc, 400)
	if _, ok := view.BlockAnchorTop(1); ok {
		t.Fatal("hidden block 1 reported anchor top")
	}

	// Clearing BlockHidden and appending text must not reuse the hidden-block snapshot.
	grown := base + "\n## Two\n"
	doc.Parse(grown)
	view.LayoutAppend(canvas, MarkdownStyle{Size: 13}, &doc, 400)
	if _, ok := view.BlockAnchorTop(1); !ok {
		t.Fatal("unhidden block 1 missing anchor top after LayoutAppend")
	}
	if !strings.Contains(string(view.plain), "Body paragraph.") {
		t.Fatalf("plain text missing previously hidden paragraph: %q", string(view.plain))
	}
}
