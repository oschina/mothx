package desktop

import (
	"github.com/oschina/mothx/native/internal/feature/channels"
)

type channelsWechatView = channels.WechatView
type channelsFeishuView = channels.FeishuView
type channelsQQView = channels.QQView
type channelsConfigView = channels.ConfigView
type channelsPanelState = channels.State
type channelsRuntimeStatus = channels.RuntimeStatus
type channelsRuntimeChannel = channels.RuntimeChannel
type channelsLoginView = channels.LoginView
type channelsLoginState = channels.LoginState
type deliveryFailureView = channels.DeliveryFailureView
type deliveryListResult = channels.DeliveryListResult

func buildChannelsArtifactRequest(artifact bool) map[string]any {
	return channels.BuildArtifactRequest(artifact)
}

func buildChannelsWechatRequest(panel *channels.State) (map[string]any, error) {
	return channels.BuildWechatRequest(panel)
}

func buildChannelsFeishuRequest(panel *channels.State) (map[string]any, error) {
	return channels.BuildFeishuRequest(panel)
}

func buildChannelsQQRequest(panel *channels.State) (map[string]any, error) {
	return channels.BuildQQRequest(panel)
}

func canRetryDelivery(failure channels.DeliveryFailureView) bool {
	return channels.CanRetryDelivery(failure)
}

func isDeliveryFailureTransient(failure channels.DeliveryFailureView) bool {
	return channels.IsDeliveryFailureTransient(failure)
}

func deliveryStatusLabel(status string) string { return channels.DeliveryStatusLabel(status) }
func deliverySummary(count int) string         { return channels.DeliverySummary(count) }
func deliveryTargetLabel(failure channels.DeliveryFailureView) string {
	return channels.DeliveryTargetLabel(failure)
}
func deliveryFailureMeta(failure channels.DeliveryFailureView) string {
	return channels.DeliveryFailureMeta(failure)
}
func (a *nativeApp) channelsCapable() bool {
	return a.channels.Capable(a)
}

func (a *nativeApp) channelsRuntimeCapable() bool {
	return a.channels.RuntimeCapable(a)
}

func (a *nativeApp) channelsPanelCurrent(seq, reloadSeq int64) bool {
	return a.channels.Current(a, seq, reloadSeq)
}

func (a *nativeApp) channelsRuntimeCurrent(seq, reloadSeq int64) bool {
	return a.channels.RuntimeCurrent(a, seq, reloadSeq)
}

func (a *nativeApp) channelsLoginCurrent(platform string, seq, reloadSeq int64) bool {
	return a.channels.LoginCurrent(a, platform, seq, reloadSeq)
}

func (a *nativeApp) invalidateChannelsPanel() {
	a.channels.Invalidate()
}

func (a *nativeApp) startChannelsPanelLoad() {
	a.channels.StartLoad(a)
}

func (a *nativeApp) applyChannelsView(view *channels.ConfigView) {
	a.channels.ApplyView(view)
}

func (a *nativeApp) saveChannelsSection(section string) {
	a.channels.SaveSection(a, section)
}

func (a *nativeApp) startChannelsRuntimeLoad() {
	a.channels.StartRuntimeLoad(a)
}

func (a *nativeApp) runChannelsRuntimeAction(action string) {
	a.channels.RunRuntimeAction(a, action)
}

func (a *nativeApp) startChannelLogin(platform string) {
	a.channels.StartLogin(a, platform)
}

func (a *nativeApp) refreshChannelLogin(platform string) {
	a.channels.RefreshLogin(a, platform)
}

func (a *nativeApp) cancelChannelLogin(platform string) {
	a.channels.CancelLogin(a, platform)
}

func (a *nativeApp) runChannelLogin(platform, action string) {
	a.channels.RunLogin(a, platform, action)
}

func (a *nativeApp) startChannelDeliveriesLoad() {
	a.channels.StartDeliveriesLoad(a)
}

func (a *nativeApp) retryChannelDelivery(operationID string) {
	a.channels.RetryDelivery(a, operationID)
}

func (a *nativeApp) settingsChannelsPane(p palette) {
	a.channels.View(a, p)
}
