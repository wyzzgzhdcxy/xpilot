//go:build !windows

package app

import "errors"

// 非 Windows 平台没有 HKCU\Environment 这套用户环境变量模型，
// 明确报错，不误改当前进程或 shell 配置。
const envUnsupportedMsg = "当前平台不支持修改用户环境变量（该功能仅适用于 Windows）"

func readUserProxyEnv() (string, string, error) {
	return "", "", errors.New(envUnsupportedMsg)
}

func setUserProxyEnv(target string) error {
	return errors.New(envUnsupportedMsg)
}

func deleteUserProxyEnv() error {
	return errors.New(envUnsupportedMsg)
}
