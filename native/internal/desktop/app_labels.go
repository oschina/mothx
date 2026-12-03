package desktop

import (
	"fmt"
	"strings"
	"time"
	"unicode"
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

// usageSpeedLabel projects the current output throughput next to the cache
// summary. It is hidden while idle or when the stream has been silent long
// enough that the last sample no longer describes the present.
func (a *nativeApp) usageSpeedLabel() string {
	if !a.running || a.genSpeed <= 0 || a.genSpeedAt.IsZero() {
		return ""
	}
	if time.Since(a.genSpeedAt) > 3*time.Second {
		return ""
	}
	return fmt.Sprintf("%.0f tok/s", a.genSpeed)
}

// resetGenSpeed starts a new throughput sample window for a run or turn.
func (a *nativeApp) resetGenSpeed() {
	a.genSpeed = 0
	a.genSpeedAt = time.Time{}
	a.genSpeedWindow = time.Time{}
	a.genSpeedTokens = 0
}

// noteOutputStream accumulates streamed output and refreshes the displayed
// throughput about once per second. The estimate is deliberately local to
// presentation: canonical usage still comes from usage_update.
func (a *nativeApp) noteOutputStream(text string) {
	if a.replayingHistory || text == "" {
		return
	}
	tokens := estimateOutputTokens(text)
	if tokens <= 0 {
		return
	}
	now := time.Now()
	if a.genSpeedWindow.IsZero() {
		a.genSpeedWindow = now
	}
	a.genSpeedTokens += tokens
	if elapsed := now.Sub(a.genSpeedWindow); elapsed >= time.Second {
		a.genSpeed = a.genSpeedTokens / elapsed.Seconds()
		a.genSpeedAt = now
		a.genSpeedWindow = now
		a.genSpeedTokens = 0
	}
}

// estimateOutputTokens approximates provider output tokens from streamed text:
// CJK runes are close to one token each, while other text averages roughly four
// characters per token. It is only a display estimate, never persisted usage.
func estimateOutputTokens(text string) float64 {
	var cjk, other int
	for _, r := range text {
		if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
			cjk++
			continue
		}
		other++
	}
	return float64(cjk) + float64(other)/4
}
