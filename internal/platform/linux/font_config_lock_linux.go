package linux

import "sync"

// fontConfigMu separates readers of the process-wide fontconfig configuration
// from writers. FcConfigAppFontAddFile and FcConfigAppFontClear mutate the
// current FcConfig, which every Pango font map in the process can read, so they
// cannot run while another goroutine enumerates families or shapes text.
// Font scans only read the configuration and may run together; registration is
// the writer. textEngine.mu only covers one engine, while font scans and
// gfx.FontRegistrar calls can reach this package through different engines.
var fontConfigMu sync.RWMutex
