// Visibility and effective-value helpers for composer tool toggles.

export function isWebSearchAvailable(featureState = {}) {
  // /api/status is the effective runtime configuration. Capabilities only
  // describes what the server can support and remains available even when the
  // configured local web_search service is disabled.
  return featureState.webSearch === true;
}

export function isToolToggleVisible(item, featureState = {}) {
  if (item?.key === 'webSearch') return isWebSearchAvailable(featureState);
  if (item?.key === 'a2aMaster') return featureState.a2aMaster === true;
  return true;
}

export function filterHiddenSessionTools(tools = {}, featureState = {}) {
  return {
    ...tools,
    webSearch: isWebSearchAvailable(featureState) && tools.webSearch === true,
    a2aMaster: featureState.a2aMaster === true && tools.a2aMaster === true
  };
}
