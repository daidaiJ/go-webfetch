//go:build windows

package fetch

import (
	"fmt"

	"golang.org/x/sys/windows/registry"
)

// readSystemProxy 从 Windows 注册表读取 IE 代理设置
func readSystemProxy() string {
	key, err := registry.OpenKey(
		registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Internet Settings`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return ""
	}
	defer key.Close()

	// 检查代理是否启用
	proxyEnable, _, err := key.GetIntegerValue("ProxyEnable")
	if err != nil || proxyEnable == 0 {
		return ""
	}

	// 读取代理地址
	proxyServer, _, err := key.GetStringValue("ProxyServer")
	if err != nil || proxyServer == "" {
		return ""
	}

	// 确保有 scheme 前缀
	if !hasScheme(proxyServer) {
		proxyServer = "http://" + proxyServer
	}

	return proxyServer
}

func hasScheme(s string) bool {
	// 快速检查是否以 scheme:// 开头
	for i := 0; i < len(s) && i < 10; i++ {
		if s[i] == ':' && i+2 < len(s) && s[i+1] == '/' && s[i+2] == '/' {
			return true
		}
	}
	return false
}

// 消除未使用的 import 警告
var _ = fmt.Sprintf
