// Slash-command catalog for the ChatPane trigger menu. Builders take an
// explicit translate function instead of reading the language store inside a
// component function, so a reactive caller reads `$t` directly and rebuilds
// the list immediately when the language changes.
export function slashCommandItems(t) {
  return [
    { value: '/clear', insert: '/clear', description: t('chat.command.clear') },
    { value: '/mode [agent|yolo|os]', insert: '/mode ', description: t('chat.command.mode') },
    { value: '/plan <task>', insert: '/plan ', description: t('chat.command.plan') },
    { value: '/model [model_id]', insert: '/model ', description: t('chat.command.model') },
    { value: '/defaultModel <provider> <model> [project|global]', insert: '/defaultModel ', description: t('chat.command.defaultModel') },
    { value: '/models', insert: '/models', description: t('chat.command.models') },
    { value: '/sessions [ls|clear|del <id>]', insert: '/sessions ', description: t('chat.command.sessions') },
    { value: '/status', insert: '/status', description: t('chat.command.status') },
    { value: '/compact', insert: '/compact', description: t('chat.command.compact') },
    { value: '/endless [on|off|status]', insert: '/endless', description: t('chat.command.endless') },
    { value: '/subagent [on|off|status]', insert: '/subagent ', description: t('chat.command.subagent') },
    { value: '/alloweditpath [add <glob>|remove <glob>|clear]', insert: '/alloweditpath ', description: t('chat.command.allowEditPath') },
    { value: '/allowautoedit [on|off] [global]', insert: '/allowautoedit ', description: t('chat.command.allowAutoEdit') },
    { value: '/workflows [list|show <id>|cancel <id>]', insert: '/workflows ', description: t('chat.command.workflows') },
    { value: '/skill <name>', insert: '/skill ', description: t('chat.command.skill') },
    { value: '/skills', insert: '/skills', description: t('chat.command.skills') },
    { value: '/rule [force]', insert: '/rule ', description: t('chat.command.rule') },
    { value: '/esm [objective|edit|pause|resume|clear|guide]', insert: '/esm ', description: t('chat.command.esm') },
    { value: '/help', insert: '/help', description: t('chat.command.help') }
  ];
}

export function esmCommandItems(t) {
  return [
    { value: '/esm <objective>', insert: '/esm ', description: t('chat.command.esm') },
    { value: '/esm edit <objective>', insert: '/esm edit ', description: t('chat.command.esmEdit') },
    { value: '/esm pause', insert: '/esm pause', description: t('chat.command.esmPause') },
    { value: '/esm resume', insert: '/esm resume', description: t('chat.command.esmResume') },
    { value: '/esm clear', insert: '/esm clear', description: t('chat.command.esmClear') },
    { value: '/esm guide <text>', insert: '/esm guide ', description: t('chat.command.esmGuide') }
  ];
}

// buildCommandTriggerItems returns the trigger-menu projection. Labels drop
// the leading slash while values/inserts keep the exact command text.
export function buildCommandTriggerItems(t) {
  return [...slashCommandItems(t), ...esmCommandItems(t)].map((item) => ({
    value: item.value,
    label: item.value.replace(/^\//, ''),
    insert: item.insert,
    description: item.description
  }));
}
