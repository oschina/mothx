// Pure approval-request view helpers shared by the approval center and the
// chat pane.

import { buildToolCallView } from './session-view.js';

export function approvalToolView(approval, tr = (key) => key) {
  const tool = approval?.tool || {};
  return buildToolCallView(tool.name || '', tool.args || tool.details || {}, '', tr);
}

export function approvalBashCommand(approval) {
  const args = approval?.tool?.args || {};
  return approval?.tool?.details?.command || args.command || args.cmd || '';
}

export function approvalBashWorkDir(approval) {
  return approval?.tool?.details?.workDir || approval?.context?.workDir || '';
}
