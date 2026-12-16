//go:build !windows

package defaults

import "github.com/energye/lcl/wg/platform"

// open 非 Windows 尚未落地默认壳（P2/P3）。
func open() (platform.App, platform.Services, error) {
	return nil, nil, platform.ErrNoBackend
}
