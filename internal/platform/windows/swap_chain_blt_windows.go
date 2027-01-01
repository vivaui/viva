package windows

import (
	"fmt"
	"unsafe"
)

var factory1IID = guid{0x770aae78, 0xf26f, 0x4dba, [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}

// Even with the Platform Update, Windows 7 and Server 2008 R2 lack DXGI flip
// presentation and DXGI_SCALING_NONE.
func (version windowsRelease) usesBltSwapChain() bool {
	return version.major == 6 && version.minor == 1
}

// bltSwapChainDesc matches DXGI_SWAP_CHAIN_DESC.
type bltSwapChainDesc struct {
	Width, Height, RefreshNumerator, RefreshDenominator uint32
	Format, ScanlineOrdering, Scaling                   uint32
	Samples, Quality, Usage, Buffers                    uint32
	Window                                              uintptr
	Windowed, SwapEffect, Flags                         uint32
}

func (renderer *renderer) createBltSwapChain() error {
	adapter, err := renderer.dxgiAdapter()
	if err != nil {
		return err
	}
	defer release(&adapter)

	// Use the factory that owns the device's adapter.
	var factory uintptr
	if err := hresult(comCall2(adapter, 6, uintptr(unsafe.Pointer(&factory1IID)), uintptr(unsafe.Pointer(&factory)))); err != nil { // IDXGIObject::GetParent
		return fmt.Errorf("get DXGI factory: %w", err)
	}
	defer release(&factory)

	desc := bltSwapChainDesc{
		RefreshDenominator: 1,
		Format:             87, Samples: 1, Usage: 0x20, Buffers: 1,
		Window: renderer.window, Windowed: 1,
		SwapEffect: 0, // DXGI_SWAP_EFFECT_DISCARD
	}
	if err := hresult(comCall3(factory, 10, renderer.device, uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(&renderer.swap)))); err != nil { // IDXGIFactory::CreateSwapChain
		return fmt.Errorf("create BitBlt swap chain: %w", err)
	}
	// Viva owns window mode changes, including Alt+Enter.
	const noWindowChanges = 1                                                               // DXGI_MWA_NO_WINDOW_CHANGES
	if err := hresult(comCall2(factory, 8, renderer.window, noWindowChanges)); err != nil { // IDXGIFactory::MakeWindowAssociation
		return fmt.Errorf("associate BitBlt swap chain with window: %w", err)
	}
	// The blt chain discards the back buffer at each Present and cannot carry
	// Present1 dirty rectangles. Redraw the entire scene when it changes.
	renderer.dirtyRectsDisabled = true
	return nil
}
