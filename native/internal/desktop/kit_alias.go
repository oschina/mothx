package desktop

import (
	"github.com/oschina/mothx/native/internal/kit"
)

// Palette and shared widgets are owned by the private internal/kit package.
// The shell aliases them so panel code reads like UI composition instead of
// package wiring.
type palette = kit.Palette

var (
	iconButton            = kit.IconButton
	badge                 = kit.Badge
	statusPill            = kit.StatusPill
	planStepMarker        = kit.PlanStepMarker
	planProgressBar       = kit.PlanProgressBar
	copyButton            = kit.CopyButton
	formatThoughtDuration = kit.FormatThoughtDuration
	thoughtPreview        = kit.ThoughtPreview
	humanCount            = kit.HumanCount
	humanBytes            = kit.HumanBytes
	relativeTime          = kit.RelativeTime
	truncateOneLine       = kit.TruncateOneLine
)

func (a *nativeApp) settingsCard(p palette, title, desc string, body func()) {
	kit.GroupCard(p, title, desc, body)
}

var (
	settingRow = kit.SettingRow
	groupRows  = kit.GroupRows
	pillButton = kit.PillButton
	darkButton = kit.DarkButton
)

func (a *nativeApp) settingsTextInput(p palette, key, label string, value *string) {
	kit.SettingsTextInput(p, key, label, value)
}

func (a *nativeApp) settingsTextInputWidth(p palette, key, label string, value *string, width float32) {
	kit.SettingsTextInputWidth(p, key, label, value, width)
}

func (a *nativeApp) settingsTokenInputWidth(p palette, key, label string, value *string, configured bool, configuredText, unsetText string, width float32) {
	kit.SettingsTokenInputWidth(p, key, label, value, configured, configuredText, unsetText, width)
}

func (a *nativeApp) settingsTextArea(p palette, key, label string, value *string, lines int) {
	kit.SettingsTextArea(p, key, label, value, lines)
}

func (a *nativeApp) settingsSelect(p palette, key, label string, options []string, value *string) {
	kit.SettingsSelect(p, key, label, options, value)
}

func (a *nativeApp) settingsTokenInput(p palette, key, label string, value *string, configured bool, configuredText, unsetText string) {
	kit.SettingsTokenInput(p, key, label, value, configured, configuredText, unsetText)
}

func (a *nativeApp) pageHeader(p palette, title, subtitle string) {
	kit.PageHeader(p, title, subtitle)
}

func (a *nativeApp) pageContent(maxWidth float32, children func()) {
	kit.PageContent(maxWidth, children)
}

func (a *nativeApp) pageStat(p palette, label, value, hint string) {
	kit.PageStat(p, label, value, hint)
}
