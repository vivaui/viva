package ui_test

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// linkOf is the run of text a link covers, as Links takes it.
func linkOf(text, words, label string) ui.TextLink {
	at := strings.Index(text, words)
	return ui.TextLink{From: at, To: at + len(words), Label: label}
}

func linkHits(d *pageDriver, name string) []gfx.Hit {
	var out []gfx.Hit
	for _, hit := range d.driver.Snapshot().Hits {
		if hit.Label == name && !hit.IsLabel {
			out = append(out, hit)
		}
	}
	return out
}

func TestLinkClickReportsTheLinkAndNotTheWords(t *testing.T) {
	text := "评审材料见 设计稿 和 会议纪要，有问题随时找我。"
	links := []ui.TextLink{linkOf(text, "设计稿", "https://a.example/design"), linkOf(text, "会议纪要", "https://a.example/notes")}
	clicked := -1
	d := openPage(t, func() {
		ui.Column().Fill().Pad(16).Children(func() {
			box := ui.Wrap(text).FontSize(14).Links(links)
			if i, ok := box.LinkClicked(); ok {
				clicked = i
			}
		})
	})
	var words gfx.Rect
	for _, label := range d.driver.Snapshot().Labels {
		if strings.HasPrefix(text, label.Value) {
			words = label.Bounds
		}
	}
	d.click("会议纪要")
	if clicked != 1 {
		t.Fatalf("a click on the second link reported %d", clicked)
	}
	if hit := d.hit("设计稿"); hit.Role != gfx.RoleLink || hit.Description != "https://a.example/design" {
		t.Fatalf("the link is a %v described %q", hit.Role, hit.Description)
	}
	clicked = -1
	// The words before the first link are text: a click there follows nothing.
	if err := d.driver.Click(words.X+4, words.Y+words.Height/2); err != nil {
		t.Fatal(err)
	}
	if clicked != -1 {
		t.Fatalf("a click on plain words followed link %d", clicked)
	}
}

func TestAWrappedLinkIsOneLinkAndOneTabStop(t *testing.T) {
	text := "前言 " + strings.Repeat("很长的链接文字", 8) + " 后记"
	words := strings.Repeat("很长的链接文字", 8)
	links := []ui.TextLink{linkOf(text, words, "https://a.example/long")}
	clicked := -1
	d := openPage(t, func() {
		ui.Column().Width(220).Pad(8).Children(func() {
			ui.Button("Before")
			box := ui.Wrap(text).FontSize(14).Links(links)
			if i, ok := box.LinkClicked(); ok {
				clicked = i
			}
			ui.Button("After")
		})
	})
	parts := linkHits(d, words)
	if len(parts) < 2 {
		t.Fatalf("a link across lines declared %d parts; the layout did not wrap it", len(parts))
	}
	// Every part follows the link.
	last := parts[len(parts)-1]
	if err := d.driver.Click(center(last.Bounds)); err != nil {
		t.Fatal(err)
	}
	if clicked != 0 {
		t.Fatalf("a click on the link's last line reported %d", clicked)
	}
	// From Before, Tab reaches the link once, then After.
	d.click("Before")
	d.key(gfx.KeyTab)
	if got := d.Focused(); got != words {
		t.Fatalf("Tab from Before focused %q", got)
	}
	clicked = -1
	d.key(gfx.KeyEnter)
	if clicked != 0 {
		t.Fatal("Enter on the focused link did not follow it")
	}
	d.key(gfx.KeyTab)
	if got := d.Focused(); got != "After" {
		t.Fatalf("Tab after the link focused %q; a wrapped link took more than one stop", got)
	}
}

func TestLinksOutsideTheTextAreLeftAsText(t *testing.T) {
	text := "short"
	d := openPage(t, func() {
		ui.Text(text).Links([]ui.TextLink{{From: 2, To: 99}, {From: -5, To: 0}, {From: 3, To: 3}})
	})
	// The run that reaches past the end still covers what the text has.
	if len(linkHits(d, "ort")) != 1 {
		t.Fatalf("a run past the end did not link the text it covers: %v", d.driver.Snapshot().Hits)
	}
}

func TestLinksAreGoneWhenNotDeclared(t *testing.T) {
	on := true
	text := "see the guide"
	links := []ui.TextLink{linkOf(text, "the guide", "https://a.example")}
	d := openPage(t, func() {
		box := ui.Text(text)
		if on {
			box.Links(links)
		}
	})
	if !d.has("the guide") {
		t.Fatal("no link")
	}
	on = false
	d.repaint()
	if d.has("the guide") {
		t.Fatal("a link outlived the paint that declared it")
	}
}

func TestLinkWordsStaySelectable(t *testing.T) {
	var area ui.TextSelectionState
	text := "open https://a.example/x now"
	links := []ui.TextLink{linkOf(text, "https://a.example/x", "https://a.example/x")}
	d := openPage(t, func() {
		ui.TextSelectionArea(&area).Children(func() { ui.Text(text).Links(links) })
	})
	var words gfx.Rect
	for _, label := range d.driver.Snapshot().Labels {
		if label.Value == text {
			words = label.Bounds
		}
	}
	// A drag from the words before the link across it selects through it.
	y := words.Y + words.Height/2
	if err := d.driver.Press(words.X+1, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Move(words.X+words.Width-1, y); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Release(words.X+words.Width-1, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if got := area.Text(); !strings.Contains(got, "https://a.example/x") || !strings.HasPrefix(got, "open") {
		t.Fatalf("dragging across the link selected %q", got)
	}
}

func BenchmarkTextWithLinks(b *testing.B) {
	text := strings.Repeat("详见 https://a.example/item 的说明。", 12)
	links := []ui.TextLink{}
	for at := 0; ; {
		i := strings.Index(text[at:], "https://a.example/item")
		if i < 0 {
			break
		}
		links = append(links, ui.TextLink{From: at + i, To: at + i + len("https://a.example/item"), Label: "https://a.example/item"})
		at += i + 1
	}
	page := ui.NewPage(ui.PageConfig{})
	canvas := benchCanvas()
	view := func() { ui.Column().Width(360).Children(func() { ui.Wrap(text).Links(links) }) }
	drawPage(page, canvas, view)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		drawPage(page, canvas, view)
	}
}

func BenchmarkTextWithoutLinks(b *testing.B) {
	text := strings.Repeat("详见 https://a.example/item 的说明。", 12)
	page := ui.NewPage(ui.PageConfig{})
	canvas := benchCanvas()
	view := func() { ui.Column().Width(360).Children(func() { ui.Wrap(text) }) }
	drawPage(page, canvas, view)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		drawPage(page, canvas, view)
	}
}
