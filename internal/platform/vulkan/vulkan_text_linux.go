package vulkan

import (
	"fmt"
	"hash/maphash"
	"math"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

const (
	vkStructureTextImageCreateInfo           = 14
	vkStructureTextSamplerCreateInfo         = 31
	vkStructureDescriptorSetLayoutCreateInfo = 32
	vkStructureDescriptorPoolCreateInfo      = 33
	vkStructureDescriptorSetAllocateInfo     = 34
	vkStructureWriteDescriptorSet            = 35
	vkStructureImageMemoryBarrier            = 45
	vkImageType2D                            = 1
	vkImageTilingOptimal                     = 0
	vkImageUsageTransferDestination          = 0x2
	vkImageUsageSampled                      = 0x4
	vkBufferUsageTransferSource              = 0x1
	vkMemoryDeviceLocal                      = 0x1
	vkImageLayoutTransferDestination         = 7
	vkImageLayoutShaderReadOnly              = 5
	vkPipelineStageTop                       = 0x1
	vkPipelineStageFragment                  = 0x80
	vkPipelineStageTransfer                  = 0x1000
	vkAccessShaderRead                       = 0x20
	vkAccessTransferWrite                    = 0x1000
	vkQueueFamilyIgnored                     = ^uint32(0)
	vkDescriptorCombinedImageSampler         = 1
	vkFilterLinear                           = 1
	vkSamplerMipmapLinear                    = 1
	vkSamplerAddressClampEdge                = 2
	vkCommandOneTimeSubmit                   = 1
	vkCommandPoolResetCommandBuffer          = 2
	vkMaximumTextLabels                      = 2048
	vkVertexInputRateVertex                  = 0
	vkFormatRG32Float                        = 103
	vkLabelVertexBytes                       = 32
	vkLabelVertices                          = 6
)

type vulkanLabelVertex struct {
	Pixel [2]float32
	UV    [2]float32
	Tint  [4]float32
}

func quadArea2(first, second, third gfx.Point) float64 {
	return (float64(second.X)-float64(first.X))*(float64(third.Y)-float64(first.Y)) -
		(float64(second.Y)-float64(first.Y))*(float64(third.X)-float64(first.X))
}

// labelVertexOrder selects the diagonal of a (TL, TR, BL, BR) quad matching
// label_geometry.h:16-33 and gfx.Quad.
func labelVertexOrder(quad [4]gfx.Point) [vkLabelVertices]int {
	if quadArea2(quad[0], quad[1], quad[2])*quadArea2(quad[1], quad[3], quad[2]) < 0 {
		return [vkLabelVertices]int{0, 1, 3, 0, 3, 2}
	}
	return [vkLabelVertices]int{0, 1, 2, 1, 3, 2}
}

func writeLabelVertices(dst *[vkLabelVertices]vulkanLabelVertex, label platform.TextLabel, box [4]float32) {
	var corners [4]vulkanLabelVertex
	if label.HasQuad {
		for index := range 4 {
			tint := label.Tint[index]
			corners[index] = vulkanLabelVertex{
				Pixel: [2]float32{label.Quad[index].X, label.Quad[index].Y},
				UV:    [2]float32{float32(index & 1), float32(index >> 1)},
				Tint:  [4]float32{float32(tint.Red), float32(tint.Green), float32(tint.Blue), float32(tint.Alpha)},
			}
		}
		for index, corner := range labelVertexOrder(label.Quad) {
			dst[index] = corners[corner]
		}
		return
	}
	x0, y0, x1, y1 := box[0], box[1], box[0]+box[2], box[1]+box[3]
	tint := [4]float32{1, 1, 1, 1}
	if label.HasImageTint {
		color := label.ImageTint
		tint = [4]float32{color.Red, color.Green, color.Blue, color.Alpha}
	}
	corners[0] = vulkanLabelVertex{Pixel: [2]float32{x0, y0}, UV: [2]float32{0, 0}, Tint: tint}
	corners[1] = vulkanLabelVertex{Pixel: [2]float32{x1, y0}, UV: [2]float32{1, 0}, Tint: tint}
	corners[2] = vulkanLabelVertex{Pixel: [2]float32{x0, y1}, UV: [2]float32{0, 1}, Tint: tint}
	corners[3] = vulkanLabelVertex{Pixel: [2]float32{x1, y1}, UV: [2]float32{1, 1}, Tint: tint}
	for index, corner := range [vkLabelVertices]int{0, 1, 2, 1, 3, 2} {
		dst[index] = corners[corner]
	}
}

type vkExtent3D struct{ Width, Height, Depth uint32 }
type vkImageCreateInfo struct {
	SType            uint32
	Padding0         uint32
	Next             uintptr
	Flags            uint32
	ImageType        uint32
	Format           uint32
	Extent           vkExtent3D
	MipLevels        uint32
	ArrayLayers      uint32
	Samples          uint32
	Tiling           uint32
	Usage            uint32
	SharingMode      uint32
	QueueFamilyCount uint32
	Padding1         uint32
	QueueFamilies    uintptr
	InitialLayout    uint32
	Padding2         uint32
}
type vkSamplerCreateInfo struct {
	SType                   uint32
	Padding0                uint32
	Next                    uintptr
	Flags                   uint32
	MagFilter               uint32
	MinFilter               uint32
	MipmapMode              uint32
	AddressU                uint32
	AddressV                uint32
	AddressW                uint32
	MipLodBias              float32
	AnisotropyEnable        uint32
	MaxAnisotropy           float32
	CompareEnable           uint32
	CompareOperation        uint32
	MinLod                  float32
	MaxLod                  float32
	BorderColor             uint32
	UnnormalizedCoordinates uint32
}
type vkDescriptorSetLayoutBinding struct {
	Binding, DescriptorType, DescriptorCount, StageFlags uint32
	ImmutableSamplers                                    uintptr
}
type vkDescriptorSetLayoutCreateInfo struct {
	SType        uint32
	Padding0     uint32
	Next         uintptr
	Flags        uint32
	BindingCount uint32
	Bindings     *vkDescriptorSetLayoutBinding
}
type vkDescriptorPoolSize struct{ Type, Count uint32 }
type vkDescriptorPoolCreateInfo struct {
	SType     uint32
	Padding0  uint32
	Next      uintptr
	Flags     uint32
	MaxSets   uint32
	PoolCount uint32
	Padding1  uint32
	PoolSizes *vkDescriptorPoolSize
}
type vkDescriptorSetAllocateInfo struct {
	SType      uint32
	Padding0   uint32
	Next       uintptr
	Pool       uintptr
	SetCount   uint32
	Padding1   uint32
	SetLayouts *uintptr
}
type vkDescriptorImageInfo struct {
	Sampler, ImageView uintptr
	ImageLayout        uint32
	Padding0           uint32
}
type vkWriteDescriptorSet struct {
	SType           uint32
	Padding0        uint32
	Next            uintptr
	DestinationSet  uintptr
	Binding         uint32
	ArrayElement    uint32
	DescriptorCount uint32
	DescriptorType  uint32
	ImageInfo       *vkDescriptorImageInfo
	BufferInfo      uintptr
	TexelBufferView uintptr
}
type vkImageMemoryBarrier struct {
	SType                  uint32
	Padding0               uint32
	Next                   uintptr
	SourceAccess           uint32
	DestinationAccess      uint32
	OldLayout              uint32
	NewLayout              uint32
	SourceQueueFamily      uint32
	DestinationQueueFamily uint32
	Image                  uintptr
	Range                  vkSubresourceRange
	Padding1               uint32
}
type vkImageSubresourceLayers struct{ Aspect, MipLevel, BaseArrayLayer, LayerCount uint32 }
type vkBufferImageCopy struct {
	BufferOffset      uint64
	BufferRowLength   uint32
	BufferImageHeight uint32
	ImageSubresource  vkImageSubresourceLayers
	ImageOffset       [3]int32
	ImageExtent       vkExtent3D
}

type vulkanLabelTexture struct {
	label                    platform.TextLabel
	runs                     []gfx.TextRun
	image, memory, view, set uintptr
	// slice is where memory came from: a span of the pool's block, or its own.
	slice imageSlice
	pool  *imagePool
	scale float32
	// width and height are the texture's size in device pixels.
	width, height int
	// skip is the device column of the label the texture starts at: a line wider than a
	// texture holds, wide, has a texture of the window of it that can be seen
	// (platform.WideTextLabelWindow). It is 0 for every other label.
	skip int
	wide bool
	// dropped is set when the label has no texture at scale because none holds it or,
	// wide, none of it can be seen: it draws nothing, and is not rasterized every frame
	// for that.
	dropped bool
	// lcd is set when the texture holds the coverage of each channel of LCD text, to be
	// blended with the label's color by the LCD pipeline.
	lcd bool
	// spans are the columns of an lcd grid label's texture that are text of one color;
	// empty for a label that is all in label.Color.
	spans []ColorSpan
}

type vulkanText struct {
	services                          TextRasterizer
	descriptorLayout, descriptorPool  uintptr
	sampler, pipelineLayout, pipeline uintptr
	lcdPipeline                       uintptr
	labels                            []vulkanLabelTexture
	order                             []int
	// A resize can insert or remove labels ahead of retained textures. These
	// buffers match them by content without scanning every old slot per label.
	match, next []int
	used        []bool
	candidates  map[vulkanTextureKey]int
	reordered   []vulkanLabelTexture
	// generation counts the uploads that replaced label textures: commands that
	// bind the old ones are stale once it moves.
	generation     uint64
	staging        textStaging
	images         imagePool
	vertexBuffer   uintptr
	vertexMemory   uintptr
	vertexMapped   unsafe.Pointer
	vertexCapacity int
	vertexCursor   int
}

type vulkanTextureKey struct {
	value                          string
	width, height                  float32
	fontSize, weight, cellWidth    float32
	baseline                       float32
	color                          platform.Color
	fontGeneration                 uint32
	monoFace                       gfx.MonoFace
	face                           gfx.FontFace
	italic, mono, hasQuad, tabular bool
	content                        uint64
	bitmap                         *byte
	bitmapLength                   int
	bitmapID                       uint64
	bitmapVersion                  uint32
}

var vulkanTextRunSeed = maphash.MakeSeed()

// textureKey normalizes away unused width. Grid labels also ignore the viewport
// width here; contentChanged checks whether their retained texture covers it.
func textureKey(label platform.TextLabel) vulkanTextureKey {
	key := vulkanTextureKey{
		value: label.Value, width: label.Width, height: label.Height,
		fontSize: label.FontSize, weight: label.Weight, cellWidth: label.CellWidth, baseline: label.Baseline,
		color: label.Color, fontGeneration: label.FontGeneration, monoFace: label.MonoFace, face: label.Face,
		italic: label.Italic, mono: label.Mono, hasQuad: label.HasQuad, tabular: label.TabularNums,
		bitmapLength: len(label.Bitmap), bitmapID: label.BitmapID, bitmapVersion: label.BitmapVersion,
	}
	// Keep the key small enough for inline map storage. The final comparison
	// checks the runs and bitmap dimensions as well, so a hash collision
	// cannot make two different pictures share a texture.
	key.content = uint64(label.BitmapWidth)
	key.content = (key.content ^ uint64(label.BitmapHeight)) * 1099511628211
	key.content = (key.content ^ uint64(label.BitmapStride)) * 1099511628211
	for _, run := range label.Runs {
		key.content = (key.content ^ maphash.Comparable(vulkanTextRunSeed, run)) * 1099511628211
	}
	if len(label.Bitmap) > 0 {
		key.bitmap = &label.Bitmap[0]
		key.width, key.height = 0, 0
	} else if len(label.Runs) > 0 {
		// A grid texture may cover more than the visible width. Its owner checks
		// the actual allocation before reusing it at a different width.
		key.width = 0
	} else if needed, ok := NeededLabelWidth(label); ok {
		key.width = min(key.width, needed)
	}
	return key
}

func registerVulkanText(api *vulkanAPI, library uintptr) {
	puregoRegister(&api.createImage, library, "vkCreateImage")
	puregoRegister(&api.destroyImage, library, "vkDestroyImage")
	puregoRegister(&api.getImageMemoryRequirements, library, "vkGetImageMemoryRequirements")
	puregoRegister(&api.bindImageMemory, library, "vkBindImageMemory")
	puregoRegister(&api.createSampler, library, "vkCreateSampler")
	puregoRegister(&api.destroySampler, library, "vkDestroySampler")
	puregoRegister(&api.createDescriptorSetLayout, library, "vkCreateDescriptorSetLayout")
	puregoRegister(&api.destroyDescriptorSetLayout, library, "vkDestroyDescriptorSetLayout")
	puregoRegister(&api.createDescriptorPool, library, "vkCreateDescriptorPool")
	puregoRegister(&api.destroyDescriptorPool, library, "vkDestroyDescriptorPool")
	puregoRegister(&api.allocateDescriptorSets, library, "vkAllocateDescriptorSets")
	puregoRegister(&api.updateDescriptorSets, library, "vkUpdateDescriptorSets")
	puregoRegister(&api.cmdPipelineBarrier, library, "vkCmdPipelineBarrier")
	puregoRegister(&api.cmdCopyBufferToImage, library, "vkCmdCopyBufferToImage")
}

func (textState *vulkanText) initialize(renderer *Renderer) error {
	if textState.services != nil {
		return nil
	}
	services, err := renderer.newRasterizer()
	if err != nil {
		return err
	}
	textState.services = services
	binding := vkDescriptorSetLayoutBinding{DescriptorType: vkDescriptorCombinedImageSampler, DescriptorCount: 1, StageFlags: vkShaderStageFragment}
	layoutInfo := vkDescriptorSetLayoutCreateInfo{SType: vkStructureDescriptorSetLayoutCreateInfo, BindingCount: 1, Bindings: &binding}
	if err := vkCheck(renderer.api.createDescriptorSetLayout(renderer.device, &layoutInfo, nil, &textState.descriptorLayout), "create text descriptor layout"); err != nil {
		textState.close(renderer)
		return err
	}
	samplerInfo := vkSamplerCreateInfo{
		SType: vkStructureTextSamplerCreateInfo, MagFilter: vkFilterLinear, MinFilter: vkFilterLinear,
		MipmapMode: vkSamplerMipmapLinear, AddressU: vkSamplerAddressClampEdge,
		AddressV: vkSamplerAddressClampEdge, AddressW: vkSamplerAddressClampEdge, MaxLod: 1,
	}
	if err := vkCheck(renderer.api.createSampler(renderer.device, &samplerInfo, nil, &textState.sampler), "create text sampler"); err != nil {
		textState.close(renderer)
		return err
	}
	poolSize := vkDescriptorPoolSize{Type: vkDescriptorCombinedImageSampler, Count: vkMaximumTextLabels}
	poolInfo := vkDescriptorPoolCreateInfo{SType: vkStructureDescriptorPoolCreateInfo, MaxSets: vkMaximumTextLabels, PoolCount: 1, PoolSizes: &poolSize}
	if err := vkCheck(renderer.api.createDescriptorPool(renderer.device, &poolInfo, nil, &textState.descriptorPool), "create text descriptor pool"); err != nil {
		textState.close(renderer)
		return err
	}
	return nil
}

func (textState *vulkanText) createPipeline(renderer *Renderer) (err error) {
	if textState.services == nil || textState.pipeline != 0 {
		return nil
	}
	vertex, err := renderer.shaderModule(textVertexShader)
	if err != nil {
		return err
	}
	defer renderer.api.destroyShaderModule(renderer.device, vertex, nil)
	fragment, err := renderer.shaderModule(textFragmentShader)
	if err != nil {
		return err
	}
	defer renderer.api.destroyShaderModule(renderer.device, fragment, nil)
	entry := append([]byte("main"), 0)
	stages := [2]vkPipelineShaderStageCreateInfo{
		{SType: vkStructurePipelineShaderStageCreateInfo, Stage: vkShaderStageVertex, Module: vertex, Name: &entry[0]},
		{SType: vkStructurePipelineShaderStageCreateInfo, Stage: vkShaderStageFragment, Module: fragment, Name: &entry[0]},
	}
	binding := vkVertexInputBindingDescription{Stride: vkLabelVertexBytes, InputRate: vkVertexInputRateVertex}
	attributes := [3]vkVertexInputAttributeDescription{
		{Location: 0, Format: vkFormatRG32Float, Offset: 0},
		{Location: 1, Format: vkFormatRG32Float, Offset: 8},
		{Location: 2, Format: vkFormatRGBA32Float, Offset: 16},
	}
	vertexInput := vkPipelineVertexInputStateCreateInfo{
		SType: vkStructurePipelineVertexInputStateCreateInfo, BindingCount: 1, Bindings: &binding,
		AttributeCount: uint32(len(attributes)), Attributes: &attributes[0],
	}
	assembly := vkPipelineInputAssemblyStateCreateInfo{SType: vkStructurePipelineInputAssemblyStateCreateInfo, Topology: vkPrimitiveTriangleList}
	viewport := vkPipelineViewportStateCreateInfo{SType: vkStructurePipelineViewportStateCreateInfo, ViewportCount: 1, ScissorCount: 1}
	raster := vkPipelineRasterizationStateCreateInfo{SType: vkStructurePipelineRasterizationStateCreateInfo, PolygonMode: vkPolygonFill, CullMode: vkCullNone, FrontFace: vkFrontFaceCounterClockwise, LineWidth: 1}
	multisample := vkPipelineMultisampleStateCreateInfo{SType: vkStructurePipelineMultisampleStateCreateInfo, RasterizationSamples: vkSampleCountOne}
	blendAttachment := vkPipelineColorBlendAttachmentState{
		BlendEnable: 1, SourceColor: vkBlendOne, DestColor: vkBlendOneMinusSourceAlpha, ColorOperation: vkBlendAdd,
		SourceAlpha: vkBlendOne, DestAlpha: vkBlendOneMinusSourceAlpha, AlphaOperation: vkBlendAdd, WriteMask: vkColorComponentRGBA,
	}
	blend := vkPipelineColorBlendStateCreateInfo{SType: vkStructurePipelineColorBlendStateCreateInfo, AttachmentCount: 1, Attachments: &blendAttachment}
	dynamics := [2]uint32{vkDynamicViewport, vkDynamicScissor}
	dynamic := vkPipelineDynamicStateCreateInfo{SType: vkStructurePipelineDynamicStateCreateInfo, DynamicCount: 2, Dynamics: &dynamics[0]}
	// The vertex shader takes the label's frame; the fragment shaders the LCD
	// color and the image mask (size, radius, fade).
	push := [2]vkPushConstantRange{{StageFlags: vkShaderStageVertex, Size: 32}, {StageFlags: vkShaderStageFragment, Offset: 32, Size: 32}}
	layoutInfo := vkPipelineLayoutCreateInfo{
		SType: vkStructurePipelineLayoutCreateInfo, SetLayoutCount: 1,
		SetLayouts: uintptr(unsafe.Pointer(&textState.descriptorLayout)), PushConstantCount: 2, PushConstants: &push[0],
	}
	if err := vkCheck(renderer.api.createPipelineLayout(renderer.device, &layoutInfo, nil, &textState.pipelineLayout), "create text pipeline layout"); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			textState.destroyPipeline(renderer)
		}
	}()
	info := vkGraphicsPipelineCreateInfo{
		SType: vkStructureGraphicsPipelineCreateInfo, StageCount: 2, Stages: &stages[0],
		VertexInput: &vertexInput, InputAssembly: &assembly, Viewport: &viewport, Rasterization: &raster,
		Multisample: &multisample, ColorBlend: &blend, Dynamic: &dynamic,
		Layout: textState.pipelineLayout, RenderPass: renderer.renderPass,
	}
	if err := vkCheck(renderer.api.createGraphicsPipelines(renderer.device, 0, 1, &info, nil, &textState.pipeline), "create text pipeline"); err != nil {
		return err
	}
	if !renderer.dualSource {
		return nil
	}
	// LCD text: the fragment shader's second output is the factor that keeps the target
	// per channel (dual-source blending).
	lcdFragment, err := renderer.shaderModule(textLCDFragmentShader)
	if err != nil {
		return err
	}
	defer renderer.api.destroyShaderModule(renderer.device, lcdFragment, nil)
	lcdStages := stages
	lcdStages[1].Module = lcdFragment
	lcdAttachment := blendAttachment
	lcdAttachment.DestColor, lcdAttachment.DestAlpha = vkBlendOneMinusSource1Color, vkBlendOneMinusSource1Alpha
	lcdBlend := blend
	lcdBlend.Attachments = &lcdAttachment
	lcdInfo := info
	lcdInfo.Stages, lcdInfo.ColorBlend = &lcdStages[0], &lcdBlend
	return vkCheck(renderer.api.createGraphicsPipelines(renderer.device, 0, 1, &lcdInfo, nil, &textState.lcdPipeline), "create LCD text pipeline")
}

// Matching has already released every unused image. A matched texture
// also owns an identical copy of the runs, even when its slot moved.
func (label *vulkanLabelTexture) update(next platform.TextLabel, matched bool) {
	keptWidth := label.label.Width
	if !matched {
		label.runs = append(label.runs[:0], next.Runs...)
	}
	label.label = next
	if matched && label.view != 0 && len(next.Bitmap) == 0 && len(next.Runs) == 0 && next.Width > keptWidth {
		label.label.Width = keptWidth
	}
	label.label.Runs = label.runs
}

// A grid's glyphs stay on their cells when its visible width changes. Keep a
// larger texture while shrinking, or while growing inside its reserved columns;
// the scissor supplies the new right edge. All other content still has to match.
func (label *vulkanLabelTexture) contentChanged(next platform.TextLabel) bool {
	previous := label.label
	if len(next.Bitmap) == 0 && len(next.Runs) > 0 && label.view != 0 && label.scale > 0 {
		if needed, ok := NeededLabelWidth(next); ok &&
			math.Ceil(float64(min(next.Width, needed)*label.scale)) <= float64(label.width) {
			previous.Width = next.Width
		}
	}
	return textureContentChanged(previous, next)
}

// bitmapTextureStale is whether an image's texture no longer suits the size it is drawn at.
func bitmapTextureStale(label *vulkanLabelTexture, scale float32) bool {
	return len(label.label.Bitmap) > 0 && label.view != 0 && platform.BitmapTextureStale(label.label, scale, label.width, label.height)
}

func NeededLabelWidth(label platform.TextLabel) (float32, bool) {
	if label.HasQuad || len(label.Bitmap) > 0 {
		return 0, false
	}
	if label.Value == "" {
		return 0, true
	}
	if len(label.Runs) > 0 {
		lastRun := label.Runs[len(label.Runs)-1]
		return float32(lastRun.Column+lastRun.Cells+1)*label.CellWidth + 2, true
	}
	// Proportional advances do not bound glyph ink (especially italics).
	// Keep their full label bounds unless actual ink extents are available.
	if label.Mono {
		if label.CellWidth > 0 {
			return float32(len(label.Value)+1)*label.CellWidth + 4, true
		}
		if label.FontSize > 0 {
			return float32(len(label.Value)+1)*label.FontSize + 4, true
		}
	}
	return 0, false
}

// textureContentChanged reports whether the texture a label owns holds a different picture.
// An image's texture is independent of its drawn size, which bitmapTextureStale follows
// instead; text is laid out for its size, so a new size is a new picture.
// (soft_scene_linux.go's labelContentChanged is the CPU scene's, which repaints on any size.)
func textureContentChanged(previous, next platform.TextLabel) bool {
	if previous.Value != next.Value || previous.FontSize != next.FontSize ||
		previous.Weight != next.Weight || previous.Italic != next.Italic || previous.TabularNums != next.TabularNums || previous.Face != next.Face || previous.Color != next.Color || previous.FontGeneration != next.FontGeneration || previous.Mono != next.Mono || previous.MonoFace != next.MonoFace || previous.CellWidth != next.CellWidth ||
		previous.Baseline != next.Baseline || previous.HasQuad != next.HasQuad ||
		!platform.SameTextRuns(previous.Runs, next.Runs) || previous.BitmapID != next.BitmapID || previous.BitmapVersion != next.BitmapVersion ||
		previous.BitmapWidth != next.BitmapWidth || previous.BitmapHeight != next.BitmapHeight || previous.BitmapStride != next.BitmapStride ||
		!platform.SameBitmapBytes(previous.Bitmap, next.Bitmap) {
		return true
	}
	if len(previous.Bitmap) > 0 || len(next.Bitmap) > 0 {
		return false
	}
	if previous.Height != next.Height {
		return true
	}
	if previous.Width == next.Width {
		return false
	}
	if needed, ok := NeededLabelWidth(next); ok {
		return min(previous.Width, needed) != min(next.Width, needed)
	}
	return true
}

func (textState *vulkanText) update(renderer *Renderer, labels []platform.TextLabel) error {
	if len(labels) > vkMaximumTextLabels {
		return fmt.Errorf("vulkan: text label count %d exceeds limit %d", len(labels), vkMaximumTextLabels)
	}
	for index, label := range labels {
		if err := platform.ValidateTextLabel(index, label); err != nil {
			return err
		}
	}
	oldLen := len(textState.labels)
	if cap(textState.match) < len(labels) {
		textState.match = make([]int, len(labels))
	}
	match := textState.match[:len(labels)]
	for i := range match {
		match[i] = -1
	}
	if cap(textState.used) < oldLen {
		textState.used = make([]bool, oldLen)
		textState.next = make([]int, oldLen)
	}
	used := textState.used[:oldLen]
	clear(used)
	shifted := false
	misses := false
	for i, next := range labels {
		if i < oldLen && !textState.labels[i].contentChanged(next) {
			match[i] = i
			used[i] = true
		} else {
			misses = true
		}
	}
	if misses && oldLen > 0 {
		if textState.candidates == nil {
			textState.candidates = make(map[vulkanTextureKey]int, oldLen)
		}
		// Map values are index+1, so zero means no candidate. The linked
		// lists retain separate textures for duplicate labels.
		for j := oldLen - 1; j >= 0; j-- {
			if !used[j] {
				key := textureKey(textState.labels[j].label)
				textState.next[j] = textState.candidates[key]
				textState.candidates[key] = j + 1
			}
		}
		failed := -1
		for i, next := range labels {
			if match[i] >= 0 {
				continue
			}
			// The candidate lists only shrink. Repeated clipped rows need
			// just one failed scan, but a narrower row may still fit.
			if failed >= 0 && labels[failed].Width == next.Width && !textureContentChanged(labels[failed], next) {
				continue
			}
			key := textureKey(next)
			previous := -1
			for candidate := textState.candidates[key]; candidate > 0; {
				j := candidate - 1
				if !textState.labels[j].contentChanged(next) {
					match[i], used[j], shifted = j, true, true
					if previous < 0 {
						textState.candidates[key] = textState.next[j]
					} else {
						textState.next[previous] = textState.next[j]
					}
					break
				}
				previous, candidate = j, textState.next[j]
			}
			if match[i] < 0 {
				failed = i
			}
		}
		clear(textState.candidates)
	}
	for j := 0; j < oldLen; j++ {
		if !used[j] {
			textState.labels[j].closeImage(renderer)
		}
	}
	n := max(oldLen, len(labels))
	if len(labels) > cap(textState.labels) {
		// Inactive slots still own descriptors allocated from this pool.
		slots := textState.labels[:cap(textState.labels)]
		textState.labels = append(slots, make([]vulkanLabelTexture, len(labels)-len(slots))...)
	} else {
		textState.labels = textState.labels[:n]
	}
	if shifted {
		if cap(textState.reordered) < n {
			textState.reordered = make([]vulkanLabelTexture, n)
		}
		reordered := textState.reordered[:n]
		free := 0
		for i := range reordered {
			if i < len(labels) && match[i] >= 0 {
				reordered[i] = textState.labels[match[i]]
			} else {
				for free < oldLen && used[free] {
					free++
				}
				reordered[i] = textState.labels[free]
				free++
			}
		}
		copy(textState.labels[:n], reordered)
		clear(reordered)
	}
	for i := len(labels); i < n; i++ {
		textState.labels[i] = vulkanLabelTexture{set: textState.labels[i].set}
	}
	textState.labels = textState.labels[:len(labels)]
	for index, label := range labels {
		textState.labels[index].update(label, match[index] >= 0)
	}
	textState.order = groupTextLayers(textState.labels, textState.order)
	return nil
}

// needsUpload reports whether the label is rasterized again at scale for a scene viewport
// device pixels wide: it has no texture there, its image's texture no longer suits the size
// it is drawn at, or it is a wide line whose texture no longer holds the part of it that can
// be seen.
func (label *vulkanLabelTexture) needsUpload(scale float32, viewport int) bool {
	l := label.label
	if l.Value == "" && len(l.Bitmap) == 0 || l.Width <= 0 || l.Height <= 0 {
		return false
	}
	if label.scale != scale || label.view == 0 && !label.dropped || (l.HasQuad && label.lcd) {
		return true
	}
	if len(l.Bitmap) > 0 {
		if label.view == 0 {
			return platform.LabelTextureFits(platform.BitmapTextureExtent(l, scale))
		}
		return bitmapTextureStale(label, scale)
	}
	if !label.wide {
		return false
	}
	skip, width, _, _, ok := label.window(scale, viewport)
	return ok != (label.view != 0) || ok && (skip != label.skip || width != label.width)
}

// window is the part of a text label's texture that is rasterized at scale for a scene
// viewport device pixels wide: the device columns from skip to skip+width of the label,
// height high. A label one texture holds is rasterized whole, at the width
// labelRasterWidth reserves; a wider one from the window of it that can be seen, which
// keeps the texture it has while that still holds them; wide is set for such a line. ok
// is false when it is not drawn: none of a wide line can be seen, or no texture holds
// the label.
func (label *vulkanLabelTexture) window(scale float32, viewport int) (skip, width, height int, wide, ok bool) {
	scale = platform.LabelRasterScale(&label.label, scale)
	height = int(math.Ceil(float64(label.label.Height * scale)))
	full := LabelRasterWidth(label.label, scale, height)
	haveSkip, haveWidth := 0, 0
	if label.view != 0 && label.scale == scale {
		haveSkip, haveWidth = label.skip, label.width
	}
	skip, width, wide, ok = platform.WideTextLabelWindow(label.label, scale, full, height, viewport, haveSkip, haveWidth)
	return skip, width, height, wide, ok && platform.LabelTextureFits(width, height)
}

// drop leaves the label without a texture at scale, for one it cannot have: a label no
// texture holds is not drawn, and does not stop the window drawing the others.
func (label *vulkanLabelTexture) drop(renderer *Renderer, scale float32, wide bool) {
	label.closeImage(renderer)
	label.scale, label.wide, label.dropped = scale, wide, true
}

// textViewport is the device width of the scene in a target width by height: the width a
// line wider than a texture holds is windowed to.
func (renderer *Renderer) textViewport(width, height uint32) int {
	if renderer.frame.active() {
		_, _, content := renderer.frame.content(width, height)
		return int(content.Width)
	}
	return int(width)
}

// upload rasterizes and uploads every label that needsUpload at scale, for a scene
// viewport device pixels wide.
func (textState *vulkanText) upload(renderer *Renderer, scale float32, viewport int) error {
	if textState.services == nil || renderer.uploadCommand == 0 {
		return nil
	}
	dirty := false
	for index := range textState.labels {
		if textState.labels[index].needsUpload(scale, viewport) {
			dirty = true
			break
		}
	}
	if !dirty {
		return nil
	}
	textState.generation++
	// The last upload's copies are done before its chunks, its command buffer
	// and the images below are reused or replaced.
	if err := textState.staging.begin(renderer); err != nil {
		return err
	}
	begin := vkCommandBufferBeginInfo{SType: vkStructureCommandBeginInfo, Flags: vkCommandOneTimeSubmit}
	if err := vkCheck(renderer.api.beginCommandBuffer(renderer.uploadCommand, &begin), "begin text upload"); err != nil {
		return err
	}
	for index := range textState.labels {
		label := &textState.labels[index]
		if !label.needsUpload(scale, viewport) {
			continue
		}
		var pixels []byte
		lcd, wide := false, false
		var spans []ColorSpan
		skip, width, height := 0, 0, 0
		if len(label.label.Bitmap) > 0 {
			width, height = label.label.BitmapWidth, label.label.BitmapHeight
			shown, high := platform.BitmapTextureExtent(label.label, scale)
			if !platform.LabelTextureFits(shown, high) {
				label.drop(renderer, scale, false)
				continue
			}
			if shown < width || high < height {
				// A bitmap drawn smaller than it is stored is averaged down to the device
				// pixels it covers; sampling a few of its texels would alias.
				pixels = platform.ResampleBGRA(label.label.Bitmap, label.label.BitmapStride, width, height, shown, high)
				width, height = shown, high
			}
			if pixels == nil {
				pixels = platform.TightBitmap(label.label.Bitmap, width, height, label.label.BitmapStride)
			}
		} else {
			var ok bool
			skip, width, height, wide, ok = label.window(scale, viewport)
			if !ok {
				label.drop(renderer, scale, wide)
				continue
			}
			var err error
			// ClearType-style blending needs an opaque target: a window or an offscreen
			// image cleared opaque. Warped labels cannot use RGB subpixel layout.
			pixels, lcd, err = textState.services.Rasterize(label.label, platform.LabelRasterScale(&label.label, scale), skip, width, height, renderer.dualSource && textState.lcdPipeline != 0 && renderer.color.Alpha >= 1 && !label.label.HasQuad)
			if err != nil {
				return fmt.Errorf("vulkan: rasterize label %d: %w", index, err)
			}
			spans = textState.services.Spans()
		}
		if err := label.createImage(renderer, textState, renderer.uploadCommand, pixels, uint32(width), uint32(height)); err != nil {
			return fmt.Errorf("vulkan: upload label %d: %w", index, err)
		}
		label.scale, label.lcd = scale, lcd
		label.width, label.height, label.skip, label.wide = width, height, skip, wide
		label.spans = append(label.spans[:0], spans...) // after createImage, which clears the label
	}
	if err := vkCheck(renderer.api.endCommandBuffer(renderer.uploadCommand), "end text upload"); err != nil {
		return err
	}
	// The frame drawn after this reads the images through the barriers recorded
	// with the copies: nothing waits for the device here.
	return textState.staging.submit(renderer, renderer.uploadCommand)
}

// Reserve up to sixteen cells on a grid row, so a pixel-by-pixel window resize
// does not rasterize every row again. The reservation ends at the last run's
// possible overhang and never exceeds the rasterizer's existing size limits.
func LabelRasterWidth(label platform.TextLabel, scale float32, height int) int {
	width := int(math.Ceil(float64(label.Width * scale)))
	if len(label.Bitmap) > 0 {
		return width
	}
	needed, ok := NeededLabelWidth(label)
	if ok {
		if capped := int(math.Ceil(float64(needed * scale))); capped > 0 && capped < width {
			width = capped
		}
	}
	if len(label.Runs) > 0 && label.CellWidth > 0 && height > 0 && width > 0 && ok {
		step := float64(label.CellWidth) * 16
		reserved := min(math.Ceil(float64(label.Width)/step)*step, float64(needed))
		limit := platform.LabelTextureWidth(height)
		if width <= limit {
			width = max(width, int(min(math.Ceil(reserved*float64(scale)), float64(limit))))
		}
	}
	return width
}

func (label *vulkanLabelTexture) createImage(renderer *Renderer, textState *vulkanText, command uintptr, pixels []byte, width, height uint32) error {
	label.closeImage(renderer)
	renderer.textures++
	buffer, offset, err := textState.staging.stage(renderer, pixels)
	if err != nil {
		return err
	}
	failed := true
	defer func() {
		if failed {
			label.closeImage(renderer)
		}
	}()
	imageInfo := vkImageCreateInfo{
		SType: vkStructureTextImageCreateInfo, ImageType: vkImageType2D, Format: vkFormatBGRA8,
		Extent: vkExtent3D{Width: width, Height: height, Depth: 1}, MipLevels: 1, ArrayLayers: 1,
		Samples: vkSampleCountOne, Tiling: vkImageTilingOptimal,
		Usage: vkImageUsageTransferDestination | vkImageUsageSampled, SharingMode: vkSharingExclusive,
	}
	if err := vkCheck(renderer.api.createImage(renderer.device, &imageInfo, nil, &label.image), "create text image"); err != nil {
		return err
	}
	var requirements vkMemoryRequirements
	renderer.api.getImageMemoryRequirements(renderer.device, label.image, &requirements)
	memoryType, ok := renderer.memoryType(requirements.MemoryTypeBits, vkMemoryDeviceLocal)
	if !ok {
		return fmt.Errorf("Vulkan device has no device-local image memory")
	}
	memory, slice, err := textState.images.allocate(renderer, memoryType, requirements)
	if err != nil {
		return err
	}
	label.memory, label.slice, label.pool = memory, slice, &textState.images
	if err := vkCheck(renderer.api.bindImageMemory(renderer.device, label.image, label.memory, slice.offset), "bind text image memory"); err != nil {
		return err
	}
	barrier := vkImageMemoryBarrier{
		SType: vkStructureImageMemoryBarrier, OldLayout: vkImageLayoutUndefined, NewLayout: vkImageLayoutTransferDestination,
		SourceQueueFamily: vkQueueFamilyIgnored, DestinationQueueFamily: vkQueueFamilyIgnored, Image: label.image,
		Range: vkSubresourceRange{Aspect: vkImageAspectColor, LevelCount: 1, LayerCount: 1}, DestinationAccess: vkAccessTransferWrite,
	}
	renderer.api.cmdPipelineBarrier(command, vkPipelineStageTop, vkPipelineStageTransfer, 0, 0, nil, 0, nil, 1, &barrier)
	region := vkBufferImageCopy{BufferOffset: offset, ImageSubresource: vkImageSubresourceLayers{Aspect: vkImageAspectColor, LayerCount: 1}, ImageExtent: vkExtent3D{Width: width, Height: height, Depth: 1}}
	renderer.api.cmdCopyBufferToImage(command, buffer, label.image, vkImageLayoutTransferDestination, 1, &region)
	barrier.SourceAccess = vkAccessTransferWrite
	barrier.DestinationAccess = vkAccessShaderRead
	barrier.OldLayout = vkImageLayoutTransferDestination
	barrier.NewLayout = vkImageLayoutShaderReadOnly
	renderer.api.cmdPipelineBarrier(command, vkPipelineStageTransfer, vkPipelineStageFragment, 0, 0, nil, 0, nil, 1, &barrier)
	viewInfo := vkImageViewCreateInfo{SType: vkStructureImageViewCreateInfo, Image: label.image, ViewType: vkImageViewType2D, Format: vkFormatBGRA8, Range: vkSubresourceRange{Aspect: vkImageAspectColor, LevelCount: 1, LayerCount: 1}}
	if err := vkCheck(renderer.api.createImageView(renderer.device, &viewInfo, nil, &label.view), "create text image view"); err != nil {
		return err
	}
	if label.set == 0 {
		allocate := vkDescriptorSetAllocateInfo{SType: vkStructureDescriptorSetAllocateInfo, Pool: textState.descriptorPool, SetCount: 1, SetLayouts: &textState.descriptorLayout}
		if err := vkCheck(renderer.api.allocateDescriptorSets(renderer.device, &allocate, &label.set), "allocate text descriptor"); err != nil {
			return err
		}
	}
	imageDescriptor := vkDescriptorImageInfo{Sampler: textState.sampler, ImageView: label.view, ImageLayout: vkImageLayoutShaderReadOnly}
	write := vkWriteDescriptorSet{SType: vkStructureWriteDescriptorSet, DestinationSet: label.set, DescriptorCount: 1, DescriptorType: vkDescriptorCombinedImageSampler, ImageInfo: &imageDescriptor}
	renderer.api.updateDescriptorSets(renderer.device, 1, &write, 0, nil)
	failed = false
	return nil
}

func (textState *vulkanText) beginRecord(renderer *Renderer) error {
	textState.vertexCursor = 0
	if len(textState.labels) == 0 || renderer == nil || renderer.device == 0 || renderer.api == nil || renderer.api.createBuffer == nil {
		return nil
	}
	return textState.ensureVertexBuffer(renderer, len(textState.labels))
}

func (textState *vulkanText) ensureVertexBuffer(renderer *Renderer, labelCount int) error {
	if labelCount <= 0 {
		return nil
	}
	if labelCount <= textState.vertexCapacity && textState.vertexBuffer != 0 {
		return nil
	}
	capacity := max(64, textState.vertexCapacity*2, labelCount)
	if capacity > int(^uint32(0))/(vkLabelVertices*vkLabelVertexBytes) {
		return fmt.Errorf("vulkan: text vertex buffer exceeds device limit")
	}
	textState.closeVertexBuffer(renderer)
	size := uint64(capacity) * vkLabelVertices * vkLabelVertexBytes
	info := vkBufferCreateInfo{
		SType: vkStructureBufferCreateInfo, Size: size,
		Usage: vkBufferUsageVertex, SharingMode: vkSharingExclusive,
	}
	if err := vkCheck(renderer.api.createBuffer(renderer.device, &info, nil, &textState.vertexBuffer), "create text vertex buffer"); err != nil {
		return err
	}
	var requirements vkMemoryRequirements
	renderer.api.getBufferMemoryRequirements(renderer.device, textState.vertexBuffer, &requirements)
	memoryType, ok := renderer.memoryType(requirements.MemoryTypeBits, vkMemoryHostVisible|vkMemoryHostCoherent)
	if !ok {
		textState.closeVertexBuffer(renderer)
		return fmt.Errorf("vulkan: Vulkan device has no coherent host-visible memory for text vertices")
	}
	allocation := vkMemoryAllocateInfo{SType: vkStructureMemoryAllocateInfo, AllocationSize: requirements.Size, MemoryTypeIndex: memoryType}
	if err := vkCheck(renderer.api.allocateMemory(renderer.device, &allocation, nil, &textState.vertexMemory), "allocate text vertex memory"); err != nil {
		textState.closeVertexBuffer(renderer)
		return err
	}
	if err := vkCheck(renderer.api.bindBufferMemory(renderer.device, textState.vertexBuffer, textState.vertexMemory, 0), "bind text vertex memory"); err != nil {
		textState.closeVertexBuffer(renderer)
		return err
	}
	if err := vkCheck(renderer.api.mapMemory(renderer.device, textState.vertexMemory, 0, requirements.Size, 0, &textState.vertexMapped), "map text vertex memory"); err != nil {
		textState.closeVertexBuffer(renderer)
		return err
	}
	textState.vertexCapacity = capacity
	return nil
}

func (textState *vulkanText) closeVertexBuffer(renderer *Renderer) {
	if renderer != nil && renderer.api != nil && renderer.device != 0 {
		if textState.vertexMapped != nil {
			renderer.api.unmapMemory(renderer.device, textState.vertexMemory)
		}
		if textState.vertexBuffer != 0 {
			renderer.api.destroyBuffer(renderer.device, textState.vertexBuffer, nil)
		}
		if textState.vertexMemory != 0 {
			renderer.api.freeMemory(renderer.device, textState.vertexMemory, nil)
		}
	}
	textState.vertexBuffer, textState.vertexMemory, textState.vertexMapped = 0, 0, nil
	textState.vertexCapacity, textState.vertexCursor = 0, 0
}

func (textState *vulkanText) record(renderer *Renderer, command uintptr, extent vkExtent2D, index int) {
	if index < 0 || index >= len(textState.labels) {
		return
	}
	label := &textState.labels[index]
	if label.view == 0 || label.set == 0 || label.label.Value == "" && len(label.label.Bitmap) == 0 || label.label.Width <= 0 || label.label.Height <= 0 {
		return
	}
	if textState.vertexBuffer == 0 || textState.vertexMapped == nil || textState.vertexCursor >= textState.vertexCapacity {
		return
	}
	useLCD := !label.label.HasQuad && label.lcd && textState.lcdPipeline != 0
	pipeline := textState.pipeline
	if useLCD {
		pipeline = textState.lcdPipeline
	}
	scratch := &renderer.scratch
	renderer.api.cmdBindPipeline(command, vkPipelineBindPointGraphics, pipeline)
	// Like the scene, text is drawn in the content rectangle of the target.
	originX, originY := scratch.contentX, scratch.contentY
	scratch.viewport = vkViewport{X: float32(originX), Y: float32(originY), Width: float32(extent.Width), Height: float32(extent.Height), MaximumDepth: 1}
	scale := renderer.pixelScale()
	scissor, visible := labelScissor(label.label, scale, extent)
	if !visible {
		return
	}
	scissor.Offset[0] += originX
	scissor.Offset[1] += originY
	scratch.scissor = scissor
	renderer.api.cmdSetViewport(command, 0, 1, &scratch.viewport)
	renderer.api.cmdSetScissor(command, 0, 1, &scratch.scissor)
	quad := label.quad(scale)
	slot := textState.vertexCursor
	textState.vertexCursor++
	vertices := (*[vkLabelVertices]vulkanLabelVertex)(unsafe.Add(textState.vertexMapped, uintptr(slot*vkLabelVertices*vkLabelVertexBytes)))
	writeLabelVertices(vertices, label.label, quad)
	scratch.vertexBuffer = textState.vertexBuffer
	scratch.offset = uint64(slot * vkLabelVertices * vkLabelVertexBytes)
	renderer.api.cmdBindVertexBuffers(command, 0, 1, &scratch.vertexBuffer, &scratch.offset)
	scratch.textFrame = [8]float32{float32(extent.Width) / scale, float32(extent.Height) / scale, quad[0], quad[1], quad[2], quad[3]}
	renderer.api.cmdPushConstants(command, textState.pipelineLayout, vkShaderStageVertex, 0, uint32(unsafe.Sizeof(scratch.textFrame)), unsafe.Pointer(&scratch.textFrame[0]))
	radius := label.label.ImageRadius
	if label.label.HasQuad {
		radius = 0
	}
	scratch.mask = [4]float32{float32(label.label.Width), float32(label.label.Height), radius, label.label.ImageFade}
	renderer.api.cmdPushConstants(command, textState.pipelineLayout, vkShaderStageFragment, 48, uint32(unsafe.Sizeof(scratch.mask)), unsafe.Pointer(&scratch.mask[0]))
	renderer.api.cmdBindDescriptorSets(command, vkPipelineBindPointGraphics, textState.pipelineLayout, 0, 1, &label.set, 0, nil)
	if !useLCD {
		renderer.api.cmdDraw(command, vkLabelVertices, 1, 0, 0)
		return
	}
	scratch.tint = [4]float32{float32(label.label.Color.Red), float32(label.label.Color.Green), float32(label.label.Color.Blue), float32(label.label.Color.Alpha)}
	if len(label.spans) == 0 {
		renderer.api.cmdPushConstants(command, textState.pipelineLayout, vkShaderStageFragment, 32, uint32(unsafe.Sizeof(scratch.tint)), unsafe.Pointer(&scratch.tint[0]))
		renderer.api.cmdDraw(command, 6, 1, 0, 0)
		return
	}
	// A grid line has a color per run: its coverage is drawn once for each, cut to the
	// columns of the run.
	origin, _ := label.pixelOrigin(scale)
	origin += label.skip // the spans are the texture's columns
	for spanIndex := range label.spans {
		span := &label.spans[spanIndex]
		scratch.cut = scratch.scissor
		left := max(int64(scratch.cut.Offset[0]), int64(originX)+int64(origin+span.Left))
		right := min(int64(scratch.cut.Offset[0])+int64(scratch.cut.Extent.Width), int64(originX)+int64(origin+span.Right))
		if right <= left {
			continue
		}
		scratch.cut.Offset[0], scratch.cut.Extent.Width = int32(left), uint32(right-left)
		renderer.api.cmdSetScissor(command, 0, 1, &scratch.cut)
		renderer.api.cmdPushConstants(command, textState.pipelineLayout, vkShaderStageFragment, 32, uint32(unsafe.Sizeof(span.Color)), unsafe.Pointer(&span.Color[0]))
		renderer.api.cmdDraw(command, 6, 1, 0, 0)
	}
}

// quad is where the label's texture is drawn, in logical pixels: its top left and its size are
// whole device pixels, so every texel lands on one pixel and the sampler blends none with its
// neighbour. Text takes the texture's own size, at the columns of the label it holds; an
// image takes the device pixels its logical bounds cover.
func (label *vulkanLabelTexture) quad(scale float32) [4]float32 {
	l := label.label
	x, y := label.pixelOrigin(scale)
	x += label.skip
	width, height := label.width, label.height
	if len(l.Bitmap) > 0 {
		width, height = platform.DeviceExtent(l.X, l.Width, scale), platform.DeviceExtent(l.Y, l.Height, scale)
	}
	return [4]float32{float32(x) / scale, float32(y) / scale, float32(width) / scale, float32(height) / scale}
}

// pixelOrigin is the device pixel the label's texture starts at.
func (label *vulkanLabelTexture) pixelOrigin(scale float32) (x, y int) {
	l := label.label
	if len(l.Bitmap) > 0 {
		return platform.DevicePosition(l.X, 0, scale), platform.DevicePosition(l.Y, 0, scale)
	}
	return platform.DevicePosition(l.X, l.OriginX, scale), platform.DevicePosition(l.Y, l.OriginY, scale)
}

// labelScissor is the part of the target a label may paint: all of it, or the
// label's clip when a canvas clip cuts it partway. visible is false when that
// clip leaves no pixel. Every draw sets its own scissor, so a clipped label
// does not leak into the next.
func labelScissor(label platform.TextLabel, scale float32, extent vkExtent2D) (scissor vkRect2D, visible bool) {
	left, top := int64(0), int64(0)
	right, bottom := int64(extent.Width), int64(extent.Height)
	// The clip is in logical pixels; the label's glyphs are partial coverage at
	// its edge, so the scissor takes every device pixel the clip touches.
	if label.HasQuad {
		minX, maxX := label.Quad[0].X, label.Quad[0].X
		minY, maxY := label.Quad[0].Y, label.Quad[0].Y
		for i := 1; i < 4; i++ {
			minX = min(minX, label.Quad[i].X)
			maxX = max(maxX, label.Quad[i].X)
			minY = min(minY, label.Quad[i].Y)
			maxY = max(maxY, label.Quad[i].Y)
		}
		left = max(int64(math.Floor(float64(minX*scale))), left)
		top = max(int64(math.Floor(float64(minY*scale))), top)
		right = min(int64(math.Ceil(float64(maxX*scale))), right)
		bottom = min(int64(math.Ceil(float64(maxY*scale))), bottom)
	}
	if label.Clipped {
		left = max(int64(math.Floor(float64(label.Clip.X*scale))), left)
		top = max(int64(math.Floor(float64(label.Clip.Y*scale))), top)
		right = min(int64(math.Ceil(float64((label.Clip.X+label.Clip.Width)*scale))), right)
		bottom = min(int64(math.Ceil(float64((label.Clip.Y+label.Clip.Height)*scale))), bottom)
	}
	if !label.HasQuad && len(label.Runs) > 0 && len(label.Bitmap) == 0 {
		// Grid textures reserve columns beyond the visible row. Match the edge
		// of the exact-width texture, including its whole-pixel placement.
		x := int64(platform.DevicePosition(label.X, label.OriginX, scale))
		left = max(left, x)
		right = min(right, x+int64(math.Ceil(float64(label.Width*scale))))
	}
	if right <= left || bottom <= top {
		return vkRect2D{}, false
	}
	return vkRect2D{
		Offset: [2]int32{int32(left), int32(top)},
		Extent: vkExtent2D{Width: uint32(right - left), Height: uint32(bottom - top)},
	}, true
}

func (label *vulkanLabelTexture) closeImage(renderer *Renderer) {
	label.skip, label.wide, label.dropped = 0, false, false
	if renderer == nil || renderer.api == nil || renderer.device == 0 {
		label.image, label.memory, label.view, label.scale, label.lcd = 0, 0, 0, 0, false
		label.width, label.height, label.spans = 0, 0, label.spans[:0]
		label.slice, label.pool = imageSlice{}, nil
		return
	}
	if label.view != 0 {
		renderer.api.destroyImageView(renderer.device, label.view, nil)
	}
	if label.image != 0 {
		renderer.api.destroyImage(renderer.device, label.image, nil)
	}
	if label.pool != nil {
		label.pool.release(renderer, label.memory, label.slice)
	} else if label.memory != 0 {
		renderer.api.freeMemory(renderer.device, label.memory, nil)
	}
	label.image, label.memory, label.view, label.scale, label.lcd = 0, 0, 0, 0, false
	label.slice, label.pool = imageSlice{}, nil
	label.width, label.height, label.spans = 0, 0, label.spans[:0]
}

func (textState *vulkanText) destroyPipeline(renderer *Renderer) {
	if textState.pipeline != 0 {
		renderer.api.destroyPipeline(renderer.device, textState.pipeline, nil)
	}
	if textState.lcdPipeline != 0 {
		renderer.api.destroyPipeline(renderer.device, textState.lcdPipeline, nil)
	}
	if textState.pipelineLayout != 0 {
		renderer.api.destroyPipelineLayout(renderer.device, textState.pipelineLayout, nil)
	}
	textState.pipeline, textState.lcdPipeline, textState.pipelineLayout = 0, 0, 0
}

func (textState *vulkanText) close(renderer *Renderer) {
	textState.destroyPipeline(renderer)
	textState.closeVertexBuffer(renderer)
	textState.staging.close(renderer)
	for index := range textState.labels {
		textState.labels[index].closeImage(renderer)
	}
	textState.images.close(renderer)

	if renderer != nil && renderer.api != nil && renderer.device != 0 {
		if textState.descriptorPool != 0 {
			renderer.api.destroyDescriptorPool(renderer.device, textState.descriptorPool, nil)
		}
		if textState.sampler != 0 {
			renderer.api.destroySampler(renderer.device, textState.sampler, nil)
		}
		if textState.descriptorLayout != 0 {
			renderer.api.destroyDescriptorSetLayout(renderer.device, textState.descriptorLayout, nil)
		}
	}
	if textState.services != nil {
		textState.services.Close()
	}
	textState.services = nil
	textState.descriptorPool, textState.sampler, textState.descriptorLayout = 0, 0, 0
	textState.labels, textState.order = nil, nil
}

// release destroys the text objects that belong to the device and the text
// services, and keeps the labels' descriptions: each label is uploaded again
// the next time the textures are made.
func (textState *vulkanText) release(renderer *Renderer) {
	textState.destroyPipeline(renderer)
	textState.closeVertexBuffer(renderer)
	textState.staging.close(renderer)
	for index := range textState.labels {
		textState.labels[index].closeImage(renderer)
		// The sets went with the pool below.
		textState.labels[index].set = 0
	}
	clear(textState.labels[len(textState.labels):cap(textState.labels)])
	textState.images.close(renderer)

	if renderer.api != nil && renderer.device != 0 {
		if textState.descriptorPool != 0 {
			renderer.api.destroyDescriptorPool(renderer.device, textState.descriptorPool, nil)
		}
		if textState.sampler != 0 {
			renderer.api.destroySampler(renderer.device, textState.sampler, nil)
		}
		if textState.descriptorLayout != 0 {
			renderer.api.destroyDescriptorSetLayout(renderer.device, textState.descriptorLayout, nil)
		}
	}
	if textState.services != nil {
		textState.services.Close()
	}
	textState.services = nil
	textState.descriptorPool, textState.sampler, textState.descriptorLayout = 0, 0, 0
}
