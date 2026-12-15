// Expert/team labels shared by ChatPane and the composer.

export function localizedExpertName(value, locale) {
  if (!value || typeof value !== 'object') return '';
  return locale === 'zh' ? (value.zh || value.en || '') : (value.en || value.zh || '');
}

export function teamExpertLabel(expert, locale) {
  const name = localizedExpertName(expert?.displayName, locale) || expert?.id || '';
  return expert?.id ? `${name} · ${expert.id}` : name;
}

export function buildTeamExpertOptions(teamExperts = [], tr = (key) => key, locale = 'en') {
  return [
    { value: '', label: tr('chat.expertTeam.none') },
    ...(teamExperts || []).map((expert) => ({
      value: expert.id,
      label: expert.invalid
        ? `${teamExpertLabel(expert, locale)} · ${tr('experts.invalid')}`
        : teamExpertLabel(expert, locale),
      disabled: Boolean(expert.invalid)
    }))
  ];
}
