//go:build !windows && !linux

package defaults

import "github.com/energye/lcl/wg/platform"

// open 非 Windows/Linux 尚未落地默认壳（P3）。
func open() (platform.App, platform.Services, error) {
	return nil, nil, platform.ErrNoBackend
}
