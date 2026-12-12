package mutagen

import (
	"fmt"
	"sort"
)

// "接管"一个手动创建的会话时，bothside 会删除它，再按原样重建（见 docs/design.md 第 16.4 节）。
// bothside 只能还原名称、标签、同步模式、忽略规则和版本控制目录设置；
// 会话如果还用了其他设置，就不能接管，否则重建后行为会悄悄改变。

// 会话顶层允许出现的字段：状态信息，以及 bothside 能还原的设置。
var allowedSessionKeys = map[string]bool{
	"identifier": true, "version": true, "creationTime": true, "creatingVersion": true,
	"alpha": true, "beta": true, "name": true, "labels": true, "paused": true, "status": true,
	"lastError": true, "successfulCycles": true, "conflicts": true, "excludedConflicts": true,
	"mode": true,
}

// 端点上允许出现的字段：连接信息和状态信息。
var allowedEndpointKeys = map[string]bool{
	"protocol": true, "user": true, "host": true, "port": true, "path": true, "connected": true,
	"scanned": true, "directories": true, "files": true, "symbolicLinks": true, "totalFileSize": true,
	"scanProblems": true, "excludedScanProblems": true, "transitionProblems": true,
	"excludedTransitionProblems": true, "stagingProgress": true,
}

// 设置分组：只有内容为空（表示用默认值）时才允许。会话顶层的 ignore 组里允许 paths 和 vcs。
var settingGroups = []string{"ignore", "symlink", "watch", "permissions", "compression"}

// unsupportedSettings 返回会话中 bothside 无法原样重建的设置名称。
func unsupportedSettings(raw map[string]any) []string {
	var found []string
	found = append(found, checkObject("", raw, allowedSessionKeys, map[string]bool{"paths": true, "vcs": true})...)
	for _, side := range []string{"alpha", "beta"} {
		if ep, ok := raw[side].(map[string]any); ok {
			found = append(found, checkObject(side+".", ep, allowedEndpointKeys, nil)...)
		}
	}
	sort.Strings(found)
	return found
}

func checkObject(prefix string, obj map[string]any, allowed map[string]bool, allowedIgnore map[string]bool) []string {
	var found []string
	isGroup := map[string]bool{}
	for _, g := range settingGroups {
		isGroup[g] = true
		inner, _ := obj[g].(map[string]any)
		for k, v := range inner {
			if g == "ignore" && allowedIgnore[k] {
				continue
			}
			if !isEmpty(v) {
				found = append(found, fmt.Sprintf("%s%s.%s", prefix, g, k))
			}
		}
	}
	for k, v := range obj {
		if allowed[k] || isGroup[k] || isEmpty(v) {
			continue
		}
		found = append(found, prefix+k)
	}
	return found
}

func isEmpty(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	case map[string]any:
		return len(x) == 0
	case []any:
		return len(x) == 0
	default:
		return false
	}
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
