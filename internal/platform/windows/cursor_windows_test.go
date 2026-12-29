//go:build windows

package windows

import "testing"

// TestCursorShapesIncludeHidden asks for every named shape, including the
// transparent one a surface that draws its own pointer asks for.
func TestCursorShapesIncludeHidden(t *testing.T) {
	for _, shape := range [...]uint8{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, cursorHidden, 13} {
		handle, err := cursorHandle(shape)
		if err != nil {
			t.Fatalf("shape %d: %v", shape, err)
		}
		if handle == 0 {
			t.Fatalf("shape %d: no cursor handle", shape)
		}
	}
	if _, err := cursorHandle(cursorHidden + 1); err == nil {
		t.Fatal("accepted a cursor image without a picture")
	}
}

// The open- and closed-hand cursors this package draws itself are made once
// and shared, as the stock cursors are: asking twice must not grow a second one.
func TestHandCursorsAreMadeOnce(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fetch func() (uintptr, error)
		close func()
	}{
		{"grab", grabCursorHandle, closeGrabCursor},
		{"grabbing", grabbingCursorHandle, closeGrabbingCursor},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first, err := tc.fetch()
			if err != nil {
				t.Fatal(err)
			}
			second, err := tc.fetch()
			if err != nil {
				t.Fatal(err)
			}
			if first == 0 || first != second {
				t.Fatalf("%s cursor handles = %d then %d, want one shared handle", tc.name, first, second)
			}
			// Closing destroys the handle; a later call makes a fresh one.
			tc.close()
			third, err := tc.fetch()
			if err != nil {
				t.Fatal(err)
			}
			if third == 0 {
				t.Fatalf("no %s cursor after the cached one was closed", tc.name)
			}
			tc.close()
		})
	}
}
