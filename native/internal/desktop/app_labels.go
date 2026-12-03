package desktop

import (
	"fmt"
	"strings"
)

func (a *nativeApp) connectionLabel() string {
	switch a.conn {
	case connStarting:
		return T("连接中")
	case connReady:
		return T("已连接")
	case connFailed:
		return T("离线")
	default:
		return T("未连接")
	}
}

func (a *nativeApp) usageLabel() string {
	if a.usageUsed <= 0 {
		return ""
	}
	label := fmt.Sprintf("%d tokens", a.usageUsed)
	if a.usageSize > 0 {
		percent := int(float64(a.usageUsed) / float64(a.usageSize) * 100)
		label = fmt.Sprintf("%d / %d (%d%%)", a.usageUsed, a.usageSize, percent)
	}
	if a.usageCost > 0 {
		currency := a.usageCurrency
		if currency == "" {
			currency = "$"
		}
		if currency == "USD" || currency == "usd" {
			currency = "$"
		}
		label += fmt.Sprintf(" · %s%.4f", currency, a.usageCost)
	}
	return label
}

func (a *nativeApp) workspaceLabel() string {
	return a.workspaceName()
}

// usageCacheSummary projects the Runtime-owned prompt-cache usage as a short
// label plus its detail. The additive ACP capability gates it, and a zero-value
// projection stays hidden instead of rendering as “cache 0%”.
func (a *nativeApp) usageCacheSummary() (label, detail string) {
	cache := a.usageCache
	if cache == nil || !a.featureEnabled("usageCacheProjection") || cache.TotalInputTokens <= 0 {
		return "", ""
	}
	percent := int(float64(cache.CacheRead) / float64(cache.TotalInputTokens) * 100)
	if percent > 100 {
		percent = 100
	}
	if percent <= 0 {
		return "", ""
	}
	label = fmt.Sprintf("%s %d%%", T("缓存"), percent)
	detail = strings.NewReplacer(
		"{read}", fmt.Sprint(cache.CacheRead),
		"{write}", fmt.Sprint(cache.CacheWrite),
		"{total}", fmt.Sprint(cache.TotalInputTokens),
	).Replace(T("提示词缓存：命中 {read} · 写入 {write} · 输入总量 {total}"))
	return label, detail
}
