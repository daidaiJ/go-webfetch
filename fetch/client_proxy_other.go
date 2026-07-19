//go:build !windows

package fetch

// readSystemProxy 非 Windows 平台无额外系统代理来源
func readSystemProxy() string {
	return ""
}
