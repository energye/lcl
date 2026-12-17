//go:build !linux

package launcher

import (
	"github.com/energye/lcl/wg/platform"
)

// openLinuxShell 非 linux 不可用（validHostForGOOS 已拦截显式请求）。
func openLinuxShell(host string) (platform.App, platform.Services, error) {
	return nil, nil, platform.ErrNoBackend
}
