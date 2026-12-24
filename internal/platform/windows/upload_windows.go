package windows

import (
	"errors"
	"fmt"
	"unsafe"
)

const (
	dynamicUsage   = 2 // D3D11_USAGE_DYNAMIC
	cpuWriteAccess = 0x10000
	writeDiscard   = 4 // D3D11_MAP_WRITE_DISCARD
)

var errLowMemoryUpload = errors.New("low-memory D3D11 upload failed")

func lowMemoryUploadError(err error) error {
	return fmt.Errorf("%w: %w", errLowMemoryUpload, err)
}

// The constants and mutable label textures must allow CPU writes only when
// their updates use Map(WRITE_DISCARD).
func (renderer *renderer) mutableResourceUsage() (usage, cpu uint32) {
	if renderer.lowMemoryUploads {
		return dynamicUsage, cpuWriteAccess
	}
	return 0, 0 // D3D11_USAGE_DEFAULT for UpdateSubresource
}

// disableLowMemoryUploads switches an existing device to UpdateSubresource for
// all resources whose descriptors depend on the upload policy. Releasing the
// optional upload storage first gives the replacement resources the most room
// to be created when the original failure was caused by memory pressure.
func (renderer *renderer) disableLowMemoryUploads() error {
	if !renderer.lowMemoryUploads {
		return nil
	}
	release(&renderer.upload)
	renderer.uploadCapacity = 0
	release(&renderer.clearView)
	release(&renderer.clearBuffer)
	release(&renderer.borderView)
	release(&renderer.borderBuffer)
	for index := range renderer.labels {
		if renderer.labels[index].picture == nil {
			renderer.labels[index].dropTexture()
		}
	}
	description := bufferDesc{Bytes: uint32(unsafe.Sizeof(frameConstants{})), Bind: 4}
	var constants uintptr
	if err := hresult(comCall3(renderer.device, 3, uintptr(unsafe.Pointer(&description)), 0, uintptr(unsafe.Pointer(&constants)))); err != nil {
		return fmt.Errorf("create default frame constants: %w", err)
	}
	renderer.lowMemoryUploads = false
	release(&renderer.constants)
	renderer.constants = constants
	return nil
}

// uploadInstances updates only the changed range of the structured GPU buffer.
// The optional copy source avoids a large driver-side allocation observed on
// Intel Iris Xe on the first UpdateSubresource, even for a small range.
func (renderer *renderer) uploadInstances(first, count int) error {
	n := count * rectangleInstanceBytes
	region := &renderer.drawScratch.copyBox
	if !renderer.lowMemoryUploads {
		left := uint32(first * rectangleInstanceBytes)
		*region = box{Left: left, Right: left + uint32(n), Bottom: 1, Back: 1}
		comCall6(renderer.context, 48, renderer.buffer, 0, uintptr(unsafe.Pointer(region)), uintptr(unsafe.Pointer(&renderer.instances[first])), 0, 0)
		return nil
	}
	// growInstanceBuffer has already checked the device's byte limit.
	if n > renderer.uploadCapacity {
		description := bufferDesc{Bytes: uint32(n), Usage: dynamicUsage, Bind: 1, CPU: cpuWriteAccess}
		var upload uintptr
		if err := hresult(comCall3(renderer.device, 3, uintptr(unsafe.Pointer(&description)), 0, uintptr(unsafe.Pointer(&upload)))); err != nil {
			return lowMemoryUploadError(fmt.Errorf("create scene upload buffer: %w", err))
		}
		release(&renderer.upload)
		renderer.upload, renderer.uploadCapacity = upload, n
	}
	mapped := &renderer.drawScratch.mapped
	if err := hresult(comCall5(renderer.context, 14, renderer.upload, 0, writeDiscard, 0, uintptr(unsafe.Pointer(mapped)))); err != nil {
		return lowMemoryUploadError(fmt.Errorf("map scene upload buffer: %w", err))
	}
	copy(unsafe.Slice((*rectangleInstance)(mapped.Data), count), renderer.instances[first:first+count])
	comCall2(renderer.context, 15, renderer.upload, 0)
	// CopySubresourceRegion addresses buffers in bytes. The source begins at
	// zero after every discard, even for a patch in the middle of the scene.
	*region = box{Right: uint32(n), Bottom: 1, Back: 1}
	comCall8(renderer.context, 46, renderer.buffer, 0, uintptr(first*rectangleInstanceBytes), 0, 0, renderer.upload, 0, uintptr(unsafe.Pointer(region)))
	return nil
}

// writeFrame replaces all shader constants for the next draw.
func (renderer *renderer) writeFrame(frame *frameConstants) error {
	if !renderer.lowMemoryUploads {
		comCall6(renderer.context, 48, renderer.constants, 0, 0, uintptr(unsafe.Pointer(frame)), 0, 0)
		return nil
	}
	mapped := &renderer.drawScratch.mapped
	if err := hresult(comCall5(renderer.context, 14, renderer.constants, 0, writeDiscard, 0, uintptr(unsafe.Pointer(mapped)))); err != nil {
		return lowMemoryUploadError(fmt.Errorf("map frame constants: %w", err))
	}
	*(*frameConstants)(mapped.Data) = *frame
	comCall2(renderer.context, 15, renderer.constants, 0)
	return nil
}

// writeLabel updates a same-size mutable text or bitmap texture. D3D may pad
// each mapped row, whereas the rasterizer supplies tightly packed BGRA.
func (renderer *renderer) writeLabel(texture uintptr, pixels []byte, width, height int) error {
	if !renderer.lowMemoryUploads {
		comCall6(renderer.context, 48, texture, 0, 0, uintptr(unsafe.Pointer(&pixels[0])), uintptr(width*4), 0)
		return nil
	}
	mapped := &renderer.drawScratch.mapped
	if err := hresult(comCall5(renderer.context, 14, texture, 0, writeDiscard, 0, uintptr(unsafe.Pointer(mapped)))); err != nil {
		return lowMemoryUploadError(fmt.Errorf("map label texture: %w", err))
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
