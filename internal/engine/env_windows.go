package engine

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"github.com/imloama/urevault/internal/models"
	"golang.org/x/sys/windows/registry"
)

const (
	hwndBroadcast   = 0xFFFF
	wmSettingChange = 0x001A
	smtoAbortIfHung = 0x0002
)

var (
	user32                  = syscall.NewLazyDLL("user32.dll")
	procSendMessageTimeoutW = user32.NewProc("SendMessageTimeoutW")
)

func MergePathValues(existing, incoming, oldProfile, newProfile string) string {
	seen := map[string]bool{}
	var merged []string
	add := func(raw string) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return
		}
		key := strings.ToLower(trimmed)
		if seen[key] {
			return
		}
		seen[key] = true
		merged = append(merged, trimmed)
	}
	for _, p := range strings.Split(existing, ";") {
		add(p)
	}
	for _, p := range strings.Split(incoming, ";") {
		add(remapProfilePrefix(p, oldProfile, newProfile))
	}
	return strings.Join(merged, ";")
}

func remapProfilePrefix(val, oldProfile, newProfile string) string {
	if oldProfile == "" || newProfile == "" {
		return val
	}
	oldClean := strings.TrimSuffix(oldProfile, `\`)
	newClean := strings.TrimSuffix(newProfile, `\`)
	if strings.EqualFold(oldClean, newClean) {
		return val
	}
	// Case-insensitive substring replace for profile prefix
	lowerVal := strings.ToLower(val)
	lowerOld := strings.ToLower(oldClean)
	var b strings.Builder
	idx := 0
	for {
		pos := strings.Index(lowerVal[idx:], lowerOld)
		if pos < 0 {
			b.WriteString(val[idx:])
			break
		}
		b.WriteString(val[idx : idx+pos])
		b.WriteString(newClean)
		idx += pos + len(oldClean)
	}
	return b.String()
}

func RestoreUserEnvVars(vars []models.EnvVarEntry, oldProfile, newProfile string) (int, []string) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return 0, []string{fmt.Sprintf("打开用户环境变量注册表失败: %v", err)}
	}
	defer k.Close()

	var applied int
	var warnings []string
	for _, v := range vars {
		if !strings.EqualFold(v.Scope, "User") {
			warnings = append(warnings, fmt.Sprintf("跳过系统级环境变量 %s（需要管理员手动设置）", v.Name))
			continue
		}
		val := remapProfilePrefix(v.Value, oldProfile, newProfile)
		if strings.EqualFold(v.Name, "Path") {
			existing, _, _ := k.GetStringValue("Path")
			val = MergePathValues(existing, v.Value, oldProfile, newProfile)
		}
		var setErr error
		if v.Kind == "REG_EXPAND_SZ" {
			setErr = k.SetExpandStringValue(v.Name, val)
		} else {
			setErr = k.SetStringValue(v.Name, val)
		}
		if setErr != nil {
			warnings = append(warnings, fmt.Sprintf("写入环境变量 %s 失败: %v", v.Name, setErr))
			continue
		}
		applied++
	}
	if applied > 0 {
		broadcastEnvChange()
	}
	return applied, warnings
}

func broadcastEnvChange() {
	envPtr, _ := syscall.UTF16PtrFromString("Environment")
	var result uintptr
	_, _, _ = procSendMessageTimeoutW.Call(
		hwndBroadcast,
		wmSettingChange,
		0,
		uintptr(unsafe.Pointer(envPtr)),
		smtoAbortIfHung,
		5000,
		uintptr(unsafe.Pointer(&result)),
	)
}
