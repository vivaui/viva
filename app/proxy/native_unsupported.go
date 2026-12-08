//go:build viva_host || ((!darwin || ios) && !windows && (!linux || android) && !(js && wasm))

package proxy

import (
	"context"
	"net/url"
)

func nativeSystemProxy(context.Context, *url.URL) (*url.URL, error) { return nil, ErrUnavailable }
