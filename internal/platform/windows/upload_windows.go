package windows

import (
	"fmt"
	"unsafe"
)

const (
	dynamicUsage   = 2 // D3D11_USAGE_DYNAMIC
	cpuWriteAccess = 0x10000
	writeDiscard   = 4 // D3D11_MAP_WRITE_DISCARD
)

// uploadInstances updates only the changed range of the structured GPU buffer.
// On some Intel drivers the first UpdateSubresource reserves a 64 MiB upload
// arena, even for a small range. A dynamic copy source lets the driver rename
// storage still in use while keeping the destination and its other rows intact.
func (renderer *renderer) uploadInstances(first, count int) error {
	n := count * rectangleInstanceBytes
	// growInstanceBuffer has already checked the device's byte limit.
	if n > renderer.uploadCapacity {
		description := bufferDesc{Bytes: uint32(n), Usage: dynamicUsage, Bind: 1, CPU: cpuWriteAccess}
		var upload uintptr
		if err := hresult(comCall3(renderer.device, 3, uintptr(unsafe.Pointer(&description)), 0, uintptr(unsafe.Pointer(&upload)))); err != nil {
			return fmt.Errorf("create scene upload buffer: %w", err)
		}
		release(&renderer.upload)
		renderer.upload, renderer.uploadCapacity = upload, n
	}
	mapped := &renderer.drawScratch.mapped
	if err := hresult(comCall5(renderer.context, 14, renderer.upload, 0, writeDiscard, 0, uintptr(unsafe.Pointer(mapped)))); err != nil {
		return fmt.Errorf("map scene upload buffer: %w", err)
	}
	copy(unsafe.Slice((*rectangleInstance)(mapped.Data), count), renderer.instances[first:first+count])
	comCall2(renderer.context, 15, renderer.upload, 0)
	// CopySubresourceRegion addresses buffers in bytes. The source begins at
	// zero after every discard, even for a patch in the middle of the scene.
	region := &renderer.drawScratch.copyBox
	*region = box{Right: uint32(n), Bottom: 1, Back: 1}
	comCall8(renderer.context, 46, renderer.buffer, 0, uintptr(first*rectangleInstanceBytes), 0, 0, renderer.upload, 0, uintptr(unsafe.Pointer(region)))
	return nil
}

// writeFrame replaces all shader constants for the next draw.
func (renderer *renderer) writeFrame(frame *frameConstants) error {
	mapped := &renderer.drawScratch.mapped
	if err := hresult(comCall5(renderer.context, 14, renderer.constants, 0, writeDiscard, 0, uintptr(unsafe.Pointer(mapped)))); err != nil {
		return fmt.Errorf("map frame constants: %w", err)
	}
	*(*frameConstants)(mapped.Data) = *frame
	comCall2(renderer.context, 15, renderer.constants, 0)
	return nil
}

// writeLabel updates a same-size mutable text or bitmap texture. D3D may pad
// each mapped row, whereas the rasterizer supplies tightly packed BGRA.
func (renderer *renderer) writeLabel(texture uintptr, pixels []byte, width, height int) error {
	mapped := &renderer.drawScratch.mapped
	if err := hresult(comCall5(renderer.context, 14, texture, 0, writeDiscard, 0, uintptr(unsafe.Pointer(mapped)))); err != nil {
		return fmt.Errorf("map label texture: %w", err)
	}
	widthBytes, pitch := width*4, int(mapped.Pitch)
	if pitch == widthBytes {
		copy(unsafe.Slice((*byte)(mapped.Data), widthBytes*height), pixels)
	} else {
		for y := 0; y < height; y++ {
			row := unsafe.Slice((*byte)(unsafe.Add(mapped.Data, y*pitch)), widthBytes)
			copy(row, pixels[y*widthBytes:(y+1)*widthBytes])
		}
	}
	comCall2(renderer.context, 15, texture, 0)
	return nil
}
