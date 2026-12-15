// Pure provider/model resolution helpers for the WebUI composer.

export function defaultModelForProvider(providerID, catalog) {
  if (!providerID) return '';
  const filtered = (catalog?.models || []).filter((m) => m.provider === providerID);
  if (filtered.length === 0) return '';
  const defaultModel = catalog?.defaultModel;
  if (defaultModel && filtered.some((m) => m.id === defaultModel)) return defaultModel;
  return filtered[0]?.id || '';
}

export function resolveSelectedProvider(currentModel, catalog, options) {
  if (options.length === 0) return '';
  const fromModel = (catalog?.models || []).find((m) => m.id === currentModel);
  if (fromModel?.provider && options.some((o) => o.value === fromModel.provider)) {
    return fromModel.provider;
  }
  // Fall back to the server's active provider, then to the first option.
  const fallback = catalog?.defaultProvider;
  if (fallback && options.some((o) => o.value === fallback)) {
    return fallback;
  }
  return options[0]?.value || '';
}

export function resolveEffectiveProvider(selectedProvider, currentModel, catalog, options) {
  if (selectedProvider && options.some((o) => o.value === selectedProvider)) {
    if ((catalog?.models || []).some((m) => m.id === currentModel && m.provider === selectedProvider)) {
      return selectedProvider;
    }
  }
  return resolveSelectedProvider(currentModel, catalog, options);
}
