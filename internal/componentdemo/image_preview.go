package componentdemo

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/image"
	"github.com/vivaui/viva/ui/imagepreview"
)

var imagePreviewComponent = Component{
	ID: "image-preview", Title: "Image Preview", Category: "Data Display", Summary: "图片预览：点缩略图打开对话框，缩放、适应、实际大小，拖动平移。",
	initialize: (*State).initializeImageView, Source: "ui/imagepreview/imagepreview.go", paint: (*State).paintImagePreview,
	Examples: []Example{
		{ID: "default", Title: "缩略图与预览", Description: "缩略图是页面自己的控件，按下时调用 Open；滚轮、+ 和 - 缩放，0 回到适应，拖动平移，Esc 关闭。", Snippet: `m.preview = imagepreview.New()
// when the thumbnail is pressed:
if m.thumbnail.Clicked() {
    m.preview.Open()
}
m.preview.View(imagepreview.Spec{Bitmap: m.bitmap, Title: "Screenshot"})`, PageSnippet: `m.preview = imagepreview.New()
// when the thumbnail is pressed:
if m.thumbnail.Clicked() {
    m.preview.Open()
}
m.preview.View(imagepreview.Spec{Bitmap: m.bitmap, Title: "Screenshot"})`, PageSnippetZh: `m.preview = imagepreview.New()
// 按下缩略图时：
if m.thumbnail.Clicked() {
    m.preview.Open()
}
m.preview.View(imagepreview.Spec{Bitmap: m.bitmap, Title: "Screenshot"})`},
		{ID: "overview", Title: "总览", Description: "缩略图与放大预览。", Height: 320},
	},
}

type imagePreviewDemo struct {
	preview   *imagepreview.Preview
	thumbnail image.State
	// The overview shows a strip of thumbnails: they are the page's own
	// controls, and each one opens the same preview.
	gallery    [3]image.State
	galleryPix [3]*gfx.Bitmap
}

func imagePreviewDemoFor(state *State) *imagePreviewDemo {
	if demo := state.models().imagePreview; demo != nil {
		return demo
	}
	demo := &imagePreviewDemo{preview: imagepreview.New()}
	if state.exampleID == "overview" {
		for i := range demo.galleryPix {
			demo.galleryPix[i] = galleryBitmap(uint64(i+2), [3]uint8{uint8(40 + i*70), uint8(90 + i*50), 150})
		}
	}
	state.models().imagePreview = demo
	return demo
}

// galleryBitmap paints a small picture with its own tint, so the thumbnail
// strip reads as several images instead of one repeated.
func galleryBitmap(id uint64, tint [3]uint8) *gfx.Bitmap {
	const w, h = 120, 80
	pix := make([]byte, w*h*4)
	for y := range h {
		for x := range w {
			i := (y*w + x) * 4
			pix[i], pix[i+1], pix[i+2] = uint8(int(tint[0])*x/w), uint8(int(tint[1])*y/h), tint[2]
			pix[i+3] = 255
		}
	}
	return &gfx.Bitmap{Pix: pix, Width: w, Height: h, Stride: w * 4, ID: id, Version: 1}
}

func (state *State) paintImagePreview(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	demo := imagePreviewDemoFor(state)
	state.drawPage(canvas, theme, size, 520, state.Text("Image Preview · 图片预览", "Image Preview"), func() {
		if state.exampleID == "overview" {
			ui.Row().Gap(12).Children(func() {
				for i := range demo.gallery {
					demo.gallery[i].Reset().Bitmap(*demo.galleryPix[i]).Fit()
					image.View(state.Text("缩略图", "Thumbnail"), &demo.gallery[i]).Size(120, 80)
					if demo.gallery[i].Clicked() {
						demo.preview.Open()
					}
				}
			})
		} else {
			demo.thumbnail.Reset().Bitmap(*state.imageBitmap).Fit()
			image.View(state.Text("缩略图", "Thumbnail"), &demo.thumbnail).Size(160, 100)
			if demo.thumbnail.Clicked() {
				demo.preview.Open()
			}
		}
		demo.preview.View(imagepreview.Spec{
			Bitmap: *state.imageBitmap, Title: state.Text("图片预览", "Image preview"), Width: 440, Height: 260,
			Labels: [4]string{state.Text("缩小", "Zoom out"), state.Text("放大", "Zoom in"), state.Text("适应", "Fit"), state.Text("实际大小", "Actual size")},
		})
	})
}
