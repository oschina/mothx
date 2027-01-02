package desktop

import (
	"encoding/base64"
	"encoding/json"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/kit"
)

// This file owns the pre-session configuration surface. A selection in a draft
// shell stays local until session/new, then flushes through the canonical
// session/set_config_option contract. It never creates a session as a side
// effect of browsing a menu.

var draftConfigOrder = []string{
	"provider",
	"model",
	"mode",
	"thinking_level",
	"expert",
	"browser",
	"web_search",
	"subagent",
	"endless",
}

// qualifiedModelChoice projects one provider catalog model into the canonical
// provider-qualified value the ACP session config option contract uses. Model
// IDs are opaque and may themselves contain slashes (aggregator gateways
// expose upstream models as "vendor/model"), so a raw ID must never reach
// session/set_config_option: the Runtime reads its first segment as a provider
// qualifier, which silently switches the session to another provider (or keeps
// the previous model when that switch fails).
func qualifiedModelChoice(provider, modelID string) string {
	provider = strings.TrimSpace(provider)
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return ""
	}
	if provider == "" {
		return modelID
	}
	return provider + "/" + modelID
}

func (a *nativeApp) cloneDraftConfig() map[string]string {
	if len(a.draftConfig) == 0 {
		return nil
	}
	out := make(map[string]string, len(a.draftConfig))
	for id, value := range a.draftConfig {
		out[id] = value
	}
	return out
}

func (a *nativeApp) configOptionByID(id string) *configOption {
	for i := range a.configOptions {
		if a.configOptions[i].ID == id {
			return &a.configOptions[i]
		}
	}
	return nil
}

func (a *nativeApp) applyDraftConfigOption(configID, value string) {
	if a.draftConfig == nil {
		a.draftConfig = make(map[string]string)
	}
	configID = strings.TrimSpace(configID)
	if configID == "" {
		return
	}
	a.draftConfig[configID] = value
	if option := a.configOptionByID(configID); option != nil {
		option.CurrentValue = value
	}
	switch configID {
	case "provider":
		// The old provider's model identity is not valid for the new one.
		delete(a.draftConfig, "model")
		a.refreshDraftProviderModels(value)
	case "mode":
		a.mode = value
	}
	a.syncModelState()
}

// refreshDraftProviderModels projects the provider catalog for a draft shell.
// It joins on the provider projection only; no local model registry is built.
func (a *nativeApp) refreshDraftProviderModels(provider string) {
	provider = strings.TrimSpace(provider)
	if provider == "" || a.currentSession != "" || !a.featureEnabled("manageProviders") {
		return
	}
	client := a.client()
	if client == nil {
		return
	}
	startReloadSeq := atomic.LoadInt64(&a.reloadSeq)
	go func() {
		raw, err := client.Call("mothx/manage/providers/list", map[string]any{})
		a.dispatch(func() {
			if startReloadSeq != atomic.LoadInt64(&a.reloadSeq) || a.currentSession != "" {
				return
			}
			if a.configOptionByID("provider") == nil || a.configOptionByID("provider").CurrentValue != provider {
				return
			}
			if err != nil {
				a.status = "读取供应商模型失败：" + err.Error()
				return
			}
			var catalog providerCatalogView
			if err := json.Unmarshal(raw, &catalog); err != nil {
				a.status = "供应商模型响应无效：" + err.Error()
				return
			}
			choices := make([]configChoice, 0, len(catalog.Models))
			rawValues := make(map[string]string, len(catalog.Models))
			for _, model := range catalog.Models {
				if !strings.EqualFold(model.Provider, provider) || strings.TrimSpace(model.ID) == "" {
					continue
				}
				name := model.Name
				if name == "" {
					name = model.ID
				}
				value := qualifiedModelChoice(provider, model.ID)
				choices = append(choices, configChoice{Value: value, Name: name})
				rawValues[strings.TrimSpace(model.ID)] = value
			}
			option := a.configOptionByID("model")
			if option == nil {
				return
			}
			option.Options = choices
			selected := option.CurrentValue
			if len(choices) == 0 {
				selected = ""
			} else {
				found := false
				for _, choice := range choices {
					if choice.Value == selected {
						found = true
						break
					}
				}
				if !found {
					// A raw model ID (legacy in-memory selection) still names a
					// model of this provider; keep it instead of resetting to the
					// provider's first model.
					if qualified, ok := rawValues[strings.TrimSpace(selected)]; ok {
						selected = qualified
						found = true
					}
				}
				if !found {
					selected = choices[0].Value
				}
			}
			option.CurrentValue = selected
			if a.draftConfig == nil {
				a.draftConfig = make(map[string]string)
			}
			if selected != "" {
				a.draftConfig["model"] = selected
			} else {
				delete(a.draftConfig, "model")
			}
			a.syncModelState()
		})
	}()
}

// flushDraftConfig applies every pending selection in a stable order. The
// caller owns the session/create lifecycle; failures are reported without
// discarding the prompt, matching the shared Runtime's partial-config policy.
func (a *nativeApp) flushDraftConfig(client *acpClient, sessionID string, values map[string]string) string {
	if client == nil || sessionID == "" || len(values) == 0 {
		return ""
	}
	var failures []string
	for _, configID := range draftConfigOrder {
		value, ok := values[configID]
		if !ok {
			continue
		}
		raw, err := client.Call("session/set_config_option", map[string]any{
			"sessionId": sessionID,
			"configId":  configID,
			"value":     value,
		})
		if err != nil {
			failures = append(failures, configID+"："+err.Error())
			continue
		}
		var result sessionResult
		if json.Unmarshal(raw, &result) == nil && len(result.ConfigOptions) > 0 {
			options := result.ConfigOptions
			a.dispatch(func() {
				if a.currentSession == sessionID {
					a.configOptions = options
				}
			})
		}
	}
	if len(failures) > 0 {
		return "部分配置未应用：" + strings.Join(failures, "；")
	}
	return ""
}

func (a *nativeApp) modeChoices() []configChoice {
	if option := a.configOptionByID("mode"); option != nil && len(option.Options) > 0 {
		return option.Options
	}
	if len(a.availableModes) > 0 {
		out := make([]configChoice, 0, len(a.availableModes))
		for _, mode := range a.availableModes {
			name := mode.Name
			if name == "" {
				name = mode.ID
			}
			out = append(out, configChoice{Value: mode.ID, Name: name})
		}
		return out
	}
	return []configChoice{
		{Value: "agent", Name: "Agent"},
		{Value: "yolo", Name: "Yolo"},
		{Value: "os", Name: "OS"},
	}
}

func (a *nativeApp) currentModeValue() string {
	if a.mode != "" {
		return a.mode
	}
	if option := a.configOptionByID("mode"); option != nil && option.CurrentValue != "" {
		return option.CurrentValue
	}
	return "agent"
}

func (a *nativeApp) modeLabel() string {
	return a.modeValueLabel(a.currentModeValue())
}

func (a *nativeApp) modeValueLabel(value string) string {
	if value == "plan" {
		return "Plan"
	}
	for _, choice := range a.modeChoices() {
		if choice.Value == value {
			if choice.Name != "" {
				return choice.Name
			}
			return value
		}
	}
	return value
}

func (a *nativeApp) modelMenu(p palette) {
	label := a.modelDisplay()
	btn := ui.PopoverMenuButton(label, func(m *ui.Menu) {
		model := a.currentModelOption()
		provider := a.configOptionByID("provider")
		added := false
		if a.featureEnabled("manageProviders") {
			m.Item(T("搜索模型与供应商…")).ID("model:search").OnClick(func() {
				a.openModelPicker()

				a.repaint()
			})
			m.Separator()
		}
		if provider != nil && len(provider.Options) > 1 {
			providerName := provider.CurrentValue
			if providerName == "" {
				providerName = T("供应商")
			}
			m.Submenu(Tf("供应商：%s", providerName), func(sub *ui.Menu) {
				for _, choice := range a.visibleProviderChoices(*provider) {
					choice := choice
					sub.Item(choice.Name).ID("provider:" + choice.Value).
						Radio(choice.Value == provider.CurrentValue).OnClick(func() {
						a.setConfigOption("provider", choice.Value)

						a.repaint()
					})
				}
			})
			m.Separator()
			added = true
		}
		if model != nil && len(model.Options) > 0 {
			for _, opt := range model.Options {
				opt := opt
				m.Item(opt.Name).Checked(model.CurrentValue == opt.Value).OnClick(func() {
					a.setConfigOption("model", opt.Value)

					a.repaint()
				})
			}
			added = true
		}
		if thinking := a.currentThinkingOption(); thinking != nil && len(thinking.Options) > 0 {
			if added {
				m.Separator()
			}
			for _, opt := range thinking.Options {
				opt := opt
				m.Item(Tf("思考：%s", opt.Name)).Checked(thinking.CurrentValue == opt.Value).OnClick(func() {
					a.setConfigOption(thinking.ID, opt.Value)

					a.repaint()
				})
			}
			added = true
		}
		if !added {
			m.Item(T("使用默认模型")).Disabled(true)
		}
	}, composerMenuOptions()...).Key("model-menu").
		Style(composerButtonStyle(p)...).Disabled(a.running || a.creatingSession)
	btn.Tooltip(T("切换供应商、模型与思考级别"))
}

func composerButtonStyle(p palette) []s.Attr {
	return []s.Attr{s.FontSize(10.5), s.TextColor(p.T.TextMuted), s.Padding(4, 6), s.Radius(7)}
}

func (a *nativeApp) modeMenu(p palette) {
	btn := ui.PopoverMenuButton(a.modeLabel(), func(m *ui.Menu) {
		current := a.currentModeValue()
		for _, choice := range a.modeChoices() {
			choice := choice
			item := m.Item(choice.Name).ID("mode:" + choice.Value).Radio(choice.Value == current)
			item.OnClick(func() {
				a.setConfigOption("mode", choice.Value)

				a.repaint()
			})
		}
	}, composerMenuOptions()...).Key("mode-menu").
		Style(composerButtonStyle(p)...).Disabled(a.running || a.creatingSession)
	btn.Tooltip(T("切换 Agent / Plan / Yolo / OS 模式"))
}

func (a *nativeApp) expertMenu(p palette) {
	option := a.configOptionByID("expert")
	if option == nil || len(option.Options) == 0 {
		return
	}
	label := T("无主角团")
	for _, choice := range option.Options {
		if choice.Value == option.CurrentValue {
			label = localizedChoiceName(choice)
			break
		}
	}
	btn := ui.PopoverMenuButton(label, func(m *ui.Menu) {
		m.Style(s.MaxWidth(300))
		m.Item(T("无主角团")).ID("expert:none").Radio(option.CurrentValue == "").OnClick(func() {
			a.chooseSessionExpert("")

			a.repaint()
		})
		m.Separator()
		for _, choice := range option.Options {
			choice := choice
			item := m.Item(localizedChoiceName(choice)).ID("expert:" + choice.Value).Radio(choice.Value == option.CurrentValue)
			if description := localizedChoiceDescription(choice); description != "" {
				item.Subtitle(description)
			}
			item.OnClick(func() {
				a.chooseSessionExpert(choice.Value)

				a.repaint()
			})
		}
	}, composerMenuOptions()...).Key("expert-menu").
		Style(composerButtonStyle(p)...).Disabled(a.running || a.creatingSession)
	btn.Tooltip(T("选择当前会话的主角团"))
}

// chooseSessionExpert preserves Runtime-owned identity semantics: an initial
// bind and an unbind mutate the current idle session, while replacing one
// non-empty expert on an existing session must fork. This mirrors Desktop's
// chooseSessionExpert and never silently rewrites history.
func (a *nativeApp) chooseSessionExpert(value string) {
	option := a.configOptionByID("expert")
	if option == nil {
		return
	}
	if value == option.CurrentValue {
		return
	}
	if a.currentSession == "" || option.CurrentValue == "" || value == "" {
		a.setConfigOption("expert", value)
		return
	}
	session, ok := a.sessionByID(a.currentSession)
	if !ok {
		session = listedSession{SessionID: a.currentSession, Cwd: a.workspace}
	}
	a.forkSessionWithExpert(session, value)
}

func (a *nativeApp) forkSessionWithExpert(session listedSession, expertID string) {
	client := a.client()
	if client == nil {
		return
	}
	cwd := session.Cwd
	if cwd == "" {
		cwd = a.workspace
	}
	startReloadSeq := atomic.LoadInt64(&a.reloadSeq)
	go func() {
		raw, err := client.Call("session/fork", buildSessionForkRequest(session, expertID))
		a.dispatch(func() {
			if startReloadSeq != atomic.LoadInt64(&a.reloadSeq) {
				return
			}
			if err != nil {
				a.showErrorToast("Fork 失败：" + err.Error())
				a.status = "Fork 失败：" + err.Error()
				return
			}
			var result sessionResult
			if err := json.Unmarshal(raw, &result); err != nil || result.SessionID == "" {
				a.status = "Fork 响应无效"
				return
			}
			a.showToast("已带新 Expert 分叉会话")
			a.selectSession(listedSession{
				SessionID: result.SessionID,
				Cwd:       cwd,
			})
			go a.refreshSessions(client, cwd, a.featureSnapshot())
		})
	}()
}

// composerMenuOptions keeps every composer popover above its button. The
// composer sits at the bottom edge of the window; a short menu (for example a
// single capability) would otherwise be placed below the anchor, behind the
// composer hint/status bar and effectively invisible. Every composer menu
// shares the floating-surface backdrop filter and popup motion.
func composerMenuOptions() []ui.PopoverMenuButtonOptions {
	return []ui.PopoverMenuButtonOptions{{
		Placement: ui.Placement{Side: ui.SideTop, Align: s.End, Offset: 4},
		Panel:     kit.PopupTransition(),
	}}
}

// localizedChoiceName and localizedChoiceDescription project the optional
// bilingual labels carried by runtime catalogs (currently the expert catalog)
// for the active UI locale. They fall back to the canonical fields so older
// runtimes and non-expert options keep rendering unchanged.
func localizedChoiceName(choice configChoice) string {
	name := ""
	if CurrentLocale() == "en" {
		name = strings.TrimSpace(choice.NameEn)
	} else {
		name = strings.TrimSpace(choice.NameZh)
	}
	if name == "" {
		name = strings.TrimSpace(choice.Name)
	}
	if name == "" {
		name = strings.TrimSpace(choice.Value)
	}
	return name
}

func localizedChoiceDescription(choice configChoice) string {
	description := ""
	if CurrentLocale() == "en" {
		description = strings.TrimSpace(choice.DescriptionEn)
	} else {
		description = strings.TrimSpace(choice.DescriptionZh)
	}
	if description == "" {
		description = strings.TrimSpace(choice.Description)
	}
	return description
}

func (a *nativeApp) capabilitiesMenu(p palette) {
	type capability struct {
		id   string
		name string
	}
	var available []capability
	for _, candidate := range []capability{
		{id: "browser", name: "浏览器"},
		{id: "web_search", name: "Web 搜索"},
		{id: "subagent", name: "子代理"},
	} {
		if option := a.configOptionByID(candidate.id); option != nil {
			available = append(available, candidate)
		}
	}
	if len(available) == 0 {
		return
	}
	btn := ui.PopoverMenuButton(T("能力"), func(m *ui.Menu) {
		for _, candidate := range available {
			option := a.configOptionByID(candidate.id)
			on := option != nil && option.CurrentValue == "true"
			name := T(candidate.name)
			if option != nil && option.Name != "" {
				name = T(option.Name)
			}
			m.Item(name).ID("capability:" + candidate.id).Checked(on).OnClick(func() {
				next := "true"
				if on {
					next = "false"
				}
				a.setConfigOption(candidate.id, next)

				a.repaint()
			})
		}
	}, composerMenuOptions()...).Key("capabilities-menu").
		Style(composerButtonStyle(p)...).Disabled(a.running || a.creatingSession)
	btn.Tooltip(T("切换浏览器、Web 搜索与子代理能力"))
}

// attachmentMenu keeps file intake and slash-command insertion in one compact
// menu instead of adding another toolbar button.
func (a *nativeApp) attachmentMenu(p palette) {
	btn := ui.PopoverMenuButton("+", func(m *ui.Menu) {
		m.Style(s.MaxWidth(340))
		m.Item(T("附加文件…")).ID("attach:files").OnClick(func() {
			a.attachFiles()

			a.repaint()
		})
		m.Item(T("粘贴剪贴板图片")).ID("attach:clipboard").OnClick(func() {
			a.attachClipboardImage()

			a.repaint()
		})
		if len(a.commands) == 0 {
			return
		}
		m.Separator()
		for _, command := range a.commands {
			command := command
			// available_commands_update carries canonical names with a leading
			// slash; normalize once so the menu never renders "//name".
			name := strings.TrimPrefix(strings.TrimSpace(command.Name), "/")
			if name == "" {
				continue
			}
			item := m.Item("/" + name).ID("command:" + name)
			if command.Description != "" {
				item.Subtitle(command.Description)
			}
			item.OnClick(func() {
				a.insertComposerText("/" + name + " ")

				a.repaint()
			})
		}
	}, composerMenuOptions()...).Key("composer-add").
		Style(s.FontSize(13), s.TextColor(p.T.TextMuted), s.Padding(4, 7), s.Radius(7)).Disabled(a.running || a.creatingSession)
	btn.Tooltip(T("附加文件或插入技能命令"))
}

// attachClipboardImage reads one PNG image from the system clipboard and
// embeds it as a resource. No temporary file is written. It reports whether the
// clipboard produced an image so a text paste can fall through unchanged.
func (a *nativeApp) attachClipboardImage() bool {
	data, err := mygo.Clipboard.Read(transfer.PNG)
	if err != nil {
		a.showErrorToast("读取剪贴板图片失败：" + err.Error())
		return false
	}
	payload, err := data.Read(transfer.PNG)
	if err != nil || len(payload) == 0 {
		return false
	}
	if len(payload) > nativeMaxEmbeddedAttachment {
		a.showErrorToast("剪贴板图片过大，未附加")
		return true
	}
	if embeddedAttachmentBytes(a.attachments)+int64(len(payload)) > nativeMaxEmbeddedAttachment {
		a.showErrorToast("内嵌附件总大小超出上限，未附加")
		return true
	}
	preview, _ := ui.DecodeImage(payload)
	name := "clipboard.png"
	a.attachments = append(a.attachments, attachment{
		Name:     name,
		MimeType: "image/png",
		Data:     base64.StdEncoding.EncodeToString(payload),
		Size:     int64(len(payload)),
		Embedded: true,
		Preview:  preview,
	})
	a.showToast("已粘贴剪贴板图片")
	return true
}

func (a *nativeApp) insertComposerText(text string) {
	if text == "" {
		return
	}
	if strings.HasSuffix(a.draft, text) {
		return
	}
	a.draft = text + a.draft
}

// refreshModelCatalog fetches the safe provider/model projection used by the
// searchable picker and composer capability badges. It is a projection of the
// shared Runtime registry, never a local model catalog.
func (a *nativeApp) refreshModelCatalog(client *acpClient, features map[string]bool) {
	if client == nil || !(features["manageProviders"] || a.featureEnabled("manageProviders")) {
		return
	}
	startReloadSeq := atomic.LoadInt64(&a.reloadSeq)
	raw, err := client.Call("mothx/manage/providers/list", map[string]any{})
	if err != nil {
		addDiagnostic("warn", "model catalog: "+err.Error())
		return
	}
	var catalog providerCatalogView
	if err := json.Unmarshal(raw, &catalog); err != nil {
		return
	}
	a.dispatch(func() {
		if startReloadSeq != atomic.LoadInt64(&a.reloadSeq) {
			return
		}
		a.applyProviderCatalog(catalog)
	})
}

// applyProviderCatalog keeps the safe provider/model projection shared by the
// composer and picker. Only configured providers may appear in session config
// menus, matching Desktop; an entirely unconfigured runtime still shows every
// provider so the menu never becomes empty.
func (a *nativeApp) applyProviderCatalog(catalog providerCatalogView) {
	a.modelCatalog = catalog.Models
	a.configuredProviders = make(map[string]bool, len(catalog.Providers))
	a.providerCatalogOrder = make([]string, 0, len(catalog.Providers))
	for _, provider := range catalog.Providers {
		name := strings.TrimSpace(provider.Name)
		if name == "" {
			continue
		}
		a.providerCatalogOrder = append(a.providerCatalogOrder, name)
		if provider.APIKeyConfigured {
			a.configuredProviders[name] = true
		}
	}
}

func (a *nativeApp) providerUsable(name string) bool {
	if len(a.configuredProviders) == 0 {
		return true
	}
	return a.configuredProviders[name]
}

func (a *nativeApp) visibleProviderChoices(option configOption) []configChoice {
	usable := make([]configChoice, 0, len(option.Options))
	for _, choice := range option.Options {
		if a.providerUsable(choice.Value) {
			usable = append(usable, choice)
		}
	}
	// Never hide every provider: a runtime that projects no usable key at all
	// must still leave a selectable menu.
	if len(usable) == 0 {
		return option.Options
	}
	if len(a.providerCatalogOrder) == 0 {
		return usable
	}
	rank := make(map[string]int, len(a.providerCatalogOrder))
	for index, name := range a.providerCatalogOrder {
		rank[name] = index
	}
	sort.SliceStable(usable, func(i, j int) bool {
		left, leftOK := rank[usable[i].Value]
		right, rightOK := rank[usable[j].Value]
		if leftOK && rightOK {
			return left < right
		}
		return leftOK && !rightOK
	})
	return usable
}

func (a *nativeApp) openModelPicker() {
	a.modelPickerOpen = true
	a.modelPickerQuery = ""
	a.modelPickerProvider = ""
	if len(a.modelCatalog) == 0 && a.client() != nil {
		a.modelPickerLoading = true
		a.modelPickerErr = ""
		client := a.client()
		startReloadSeq := atomic.LoadInt64(&a.reloadSeq)
		go func() {
			raw, err := client.Call("mothx/manage/providers/list", map[string]any{})
			a.dispatch(func() {
				if startReloadSeq != atomic.LoadInt64(&a.reloadSeq) {
					return
				}
				a.modelPickerLoading = false
				if err != nil {
					a.modelPickerErr = "读取供应商模型失败：" + err.Error()
					return
				}
				var catalog providerCatalogView
				if err := json.Unmarshal(raw, &catalog); err != nil {
					a.modelPickerErr = "供应商模型响应无效：" + err.Error()
					return
				}
				a.applyProviderCatalog(catalog)
				a.modelPickerModels = catalog.Models
			})
		}()
	}
	a.modelPickerModels = a.modelCatalog
}

func (a *nativeApp) modelPickerProviders() []string {
	seen := map[string]bool{}
	var providers []string
	for _, model := range a.modelCatalog {
		if model.Provider == "" || seen[model.Provider] || !a.providerUsable(model.Provider) {
			continue
		}
		seen[model.Provider] = true
		providers = append(providers, model.Provider)
	}
	return providers
}

func (a *nativeApp) filteredPickerModels() []providerCatalogModel {
	query := strings.ToLower(strings.TrimSpace(a.modelPickerQuery))
	out := make([]providerCatalogModel, 0, len(a.modelPickerModels))
	for _, model := range a.modelPickerModels {
		if !a.providerUsable(model.Provider) {
			continue
		}
		if a.modelPickerProvider != "" && !strings.EqualFold(model.Provider, a.modelPickerProvider) {
			continue
		}
		if query != "" {
			haystack := strings.ToLower(model.ID + " " + model.Name + " " + model.Provider)
			if !strings.Contains(haystack, query) {
				continue
			}
		}
		out = append(out, model)
	}
	return out
}

func modelCapabilityBadgeList(model *providerCatalogModel) []string {
	if model == nil {
		return nil
	}
	var badges []string
	if model.Reasoning {
		badges = append(badges, "reasoning")
	}
	for _, input := range model.Input {
		input = strings.ToLower(strings.TrimSpace(input))
		switch input {
		case "text", "image", "audio", "video":
			badges = append(badges, input)
		}
	}
	return badges
}

func (a *nativeApp) selectModelFromPicker(provider, model string) {
	a.modelPickerOpen = false
	provider = strings.TrimSpace(provider)
	model = strings.TrimSpace(model)
	if model == "" {
		return
	}
	if a.currentSession == "" {
		if provider != "" {
			a.applyDraftConfigOption("provider", provider)
		}
		targetProvider := provider
		if targetProvider == "" {
			if option := a.configOptionByID("provider"); option != nil {
				targetProvider = option.CurrentValue
			}
		}
		a.applyDraftConfigOption("model", qualifiedModelChoice(targetProvider, model))
		return
	}
	client := a.client()
	sessionID := a.currentSession
	if client == nil {
		return
	}
	currentProvider := ""
	if option := a.configOptionByID("provider"); option != nil {
		currentProvider = option.CurrentValue
	}
	targetProvider := provider
	if targetProvider == "" {
		targetProvider = currentProvider
	}
	if provider == "" || provider == currentProvider {
		a.setConfigOption("model", qualifiedModelChoice(targetProvider, model))
		return
	}
	go func() {
		_, err := client.Call("session/set_config_option", map[string]any{
			"sessionId": sessionID,
			"configId":  "provider",
			"value":     provider,
		})
		if err != nil {
			a.dispatch(func() { a.showErrorToast("切换失败：" + err.Error()) })
			return
		}
		raw, err := client.Call("session/set_config_option", map[string]any{
			"sessionId": sessionID,
			"configId":  "model",
			"value":     qualifiedModelChoice(provider, model),
		})
		if err != nil {
			a.dispatch(func() { a.showErrorToast("切换失败：" + err.Error()) })
			return
		}
		var result sessionResult
		if json.Unmarshal(raw, &result) == nil && len(result.ConfigOptions) > 0 {
			a.dispatch(func() {
				if a.currentSession != sessionID {
					return
				}
				a.configOptions = result.ConfigOptions
				a.syncModelState()
			})
		}
	}()
}

func (a *nativeApp) modelPickerDialog(p palette) {
	if !a.modelPickerOpen {
		return
	}
	kit.Dialog("model-picker", &a.modelPickerOpen, func() { a.modelPickerOpen = false }, func(backdrop, dialog ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.55)))
		dialog.Style(s.Width(640), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(86)), s.Padding(14), s.Radius(14), s.Background(p.T.Background), s.BorderWidth(1), s.BorderColor(p.T.Border), s.Gap(10))
		dialog.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(iconCpu).Style(s.FontSize(15), s.TextColor(p.T.Accent))
				ui.Text(T("选择模型")).Style(s.FontSize(13), s.FontWeight(650), s.Grow(1))
				ui.Button(T("关闭")).Key("model-picker-close").OnClick(func() {
					a.modelPickerOpen = false

					a.repaint()
				})
			})
			querySignal := ui.NewSignal(a.modelPickerQuery)
			ui.TextInput(querySignal).OnChange(func() { a.modelPickerQuery = querySignal.Peek() }).
				Placeholder(T("搜索模型或供应商…")).Key("model-picker-search").Style(s.FontSize(12), s.Height(34), s.Padding(0, 10), s.Background(p.T.Surface), s.Radius(8), s.BorderWidth(1), s.BorderColor(p.T.Border))
			ui.Row().Style(s.Wrap(true), s.Gap(5)).Children(func() {
				a.modelProviderChip(p, "", "全部")
				for _, provider := range a.modelPickerProviders() {
					a.modelProviderChip(p, provider, provider)
				}
			})
			if a.modelPickerLoading {
				ui.Text(T("正在读取供应商模型…")).Style(s.FontSize(11), s.TextColor(p.T.TextMuted))
				return
			}
			if a.modelPickerErr != "" {
				ui.Text(T(a.modelPickerErr)).Style(s.FontSize(11), s.TextColor(p.T.Danger))
			}
			ui.DynamicOn(querySignal.Get, func(_ string) {
				models := a.filteredPickerModels()
				if len(models) == 0 {
					ui.Text(T("没有匹配的模型")).Style(s.FontSize(11), s.TextColor(p.T.TextMuted))
					return
				}
				ui.ScrollView().Style(s.Grow(1), s.Height(420)).Children(func() {
					ui.Column().Style(s.Gap(2)).Children(func() {
						for _, model := range models {
							model := model
							name := model.Name
							if name == "" {
								name = model.ID
							}
							b := ui.ButtonBase().Key("model-pick:"+model.Provider+":"+model.ID).
								Style(s.Padding(7, 9), s.Radius(8), s.Align(s.Center), s.Gap(8))
							b.Style(s.Hover(s.Background(p.Hover)))
							b.Children(func() {
								ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
									ui.Text(name).Style(s.FontSize(11.5), s.TextColor(p.T.Text), s.SingleLine(true))
									ui.Text(model.ID+" · "+model.Provider).Style(s.FontSize(9), s.TextColor(p.T.TextMuted), s.SingleLine(true))
								})
								for _, badge := range modelCapabilityBadgeList(&model) {
									ui.Box().Style(s.Padding(0, 4), s.Radius(4), s.Background(p.Chip)).Children(func() {
										ui.Text(T(badge)).Style(s.FontSize(8), s.TextColor(p.T.TextMuted))
									})
								}
							})
							b.Label(name)
							b.OnClick(func() {
								a.selectModelFromPicker(model.Provider, model.ID)

								a.repaint()
							})
						}
					})
				})
			})

		})
	})
}

func (a *nativeApp) modelProviderChip(p palette, provider, label string) {
	active := a.modelPickerProvider == provider
	b := ui.ButtonBase().Key("model-provider:"+provider).Style(s.Height(26), s.Padding(0, 9), s.Radius(999), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1), s.BorderColor(p.T.Border))
	if active {
		b.Style(s.Background(p.Active), s.BorderWidth(1), s.BorderColor(p.T.Accent))
	} else {
		b.Style(s.Hover(s.Background(p.Hover)))
	}
	b.Children(func() {
		color := p.T.Text
		if active {
			color = p.T.Accent
		}
		ui.Text(T(label)).Style(s.FontSize(10), s.TextColor(color))
	})
	b.Label(T(label))
	b.OnClick(func() {
		a.modelPickerProvider = provider

		a.repaint()
	})
}

// refreshDraftProviderModelOptions projects the next-task provider/model menu
// from the ACP provider catalog while the draft has no directory yet:
// draft-config-options requires a cwd, but Desktop still offers provider and
// model choices before one is picked. Selection semantics stay in the
// Runtime; this only reshapes the catalog projection for the composer menu.
func (a *nativeApp) refreshDraftProviderModelOptions(client *acpClient, features map[string]bool) {
	if client == nil || !(features["manageProviders"] || a.featureEnabled("manageProviders")) {
		return
	}
	startReloadSeq := atomic.LoadInt64(&a.reloadSeq)
	go func() {
		raw, err := client.Call("mothx/manage/providers/list", map[string]any{})
		a.dispatch(func() {
			if err != nil || startReloadSeq != atomic.LoadInt64(&a.reloadSeq) || a.currentSession != "" {
				return
			}
			// This projection exists only for a draft without a directory. A
			// late response must not overwrite the directory-aware
			// draft-config-options projection (or the selection made from it).
			if strings.TrimSpace(a.workspace) != "" || strings.TrimSpace(a.draftCwd) != "" {
				return
			}
			var catalog providerCatalogView
			if json.Unmarshal(raw, &catalog) != nil {
				return
			}
			options, provider, model := projectDraftProviderModel(catalog, a.draftConfig, a.configOptions)
			if len(options) == 0 {
				return
			}
			a.configOptions = options
			if provider != "" {
				a.draftConfig["provider"] = provider
			}
			if model != "" {
				a.draftConfig["model"] = model
			}
			a.syncModelState()
		})
	}()
}

// projectDraftProviderModel mirrors Desktop's draft picker projection: only
// configured providers are offered (never hide every provider), the Runtime
// catalog order is kept, and the preferred provider/model come from the draft
// selection, the existing option, then the catalog defaults.
func projectDraftProviderModel(catalog providerCatalogView, draft map[string]string, existing []configOption) ([]configOption, string, string) {
	choices := make([]configChoice, 0, len(catalog.Providers))
	for _, provider := range catalog.Providers {
		name := strings.TrimSpace(provider.Name)
		if name != "" && provider.APIKeyConfigured {
			choices = append(choices, configChoice{Value: name, Name: name})
		}
	}
	if len(choices) == 0 {
		for _, provider := range catalog.Providers {
			if name := strings.TrimSpace(provider.Name); name != "" {
				choices = append(choices, configChoice{Value: name, Name: name})
			}
		}
	}
	if len(choices) == 0 {
		return nil, "", ""
	}
	var existingProvider, existingModel *configOption
	for i := range existing {
		switch existing[i].ID {
		case "provider":
			existingProvider = &existing[i]
		case "model":
			existingModel = &existing[i]
		}
	}
	preferred := draft["provider"]
	if preferred == "" && existingProvider != nil {
		preferred = existingProvider.CurrentValue
	}
	if preferred == "" {
		preferred = catalog.DefaultProvider
	}
	provider := choices[0].Value
	for _, choice := range choices {
		if choice.Value == preferred {
			provider = choice.Value
			break
		}
	}
	models := make([]configChoice, 0)
	rawValues := make(map[string]string)
	for _, model := range catalog.Models {
		if !strings.EqualFold(model.Provider, provider) || strings.TrimSpace(model.ID) == "" {
			continue
		}
		name := model.Name
		if name == "" {
			name = model.ID
		}
		value := qualifiedModelChoice(provider, model.ID)
		models = append(models, configChoice{Value: value, Name: name})
		rawValues[strings.TrimSpace(model.ID)] = value
	}
	preferredModel := draft["model"]
	if preferredModel == "" && existingModel != nil {
		preferredModel = existingModel.CurrentValue
	}
	if preferredModel == "" && provider == catalog.DefaultProvider {
		preferredModel = catalog.DefaultModel
	}
	// Normalize a raw model ID (the historical draft projection) to the
	// provider-qualified choice value; model IDs may contain slashes.
	preferredValue := ""
	if preferredModel != "" {
		for _, choice := range models {
			if choice.Value == preferredModel {
				preferredValue = choice.Value
				break
			}
		}
		if preferredValue == "" {
			preferredValue = rawValues[strings.TrimSpace(preferredModel)]
		}
	}
	model := ""
	if len(models) > 0 {
		model = models[0].Value
		if preferredValue != "" {
			model = preferredValue
		}
	}
	next := make([]configOption, 0, len(existing)+2)
	replacedProvider, replacedModel := false, false
	for _, option := range existing {
		switch option.ID {
		case "provider":
			option.CurrentValue = provider
			option.Options = choices
			replacedProvider = true
		case "model":
			option.CurrentValue = model
			option.Options = models
			replacedModel = true
		}
		next = append(next, option)
	}
	if !replacedProvider {
		next = append(next, configOption{Type: "select", ID: "provider", Name: "Provider", CurrentValue: provider, Options: choices})
	}
	if !replacedModel {
		next = append(next, configOption{Type: "select", ID: "model", Name: "Model", CurrentValue: model, Options: models})
	}
	return next, provider, model
}
