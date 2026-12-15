// Attachment URL/gallery helpers for the chat transcript and lightbox.

import { safeAttachmentURL, validProviderRef } from './attachments.js';
import { supportsAttachmentDownload } from './session-view.js';

export function attachmentDownloadURL(attachment, sessionID, capabilities) {
  if (!attachment || !validProviderRef(attachment.providerRef) || !sessionID) return '';
  if (!supportsAttachmentDownload(capabilities)) return '';
  return `/api/attachments/${encodeURIComponent(attachment.providerRef)}?session_id=${encodeURIComponent(sessionID)}`;
}

// Collect the image preview entries of an assistant message's attachments so
// previewing one attachment can navigate through all of its images.
export function attachmentImageGallery(attachments = [], resolveDownloadURL = () => '') {
  const gallery = [];
  for (const attachment of attachments) {
    let src = '';
    if (attachment?.kind === 'image' && safeAttachmentURL(attachment.url)) {
      src = safeAttachmentURL(attachment.url);
    } else if ((attachment?.mediaType || '').startsWith('image/') && resolveDownloadURL(attachment)) {
      src = resolveDownloadURL(attachment);
    }
    if (src) gallery.push({ src, name: attachment?.name || attachment?.kind || '' });
  }
  return gallery;
}

export function attachmentPreviewTarget(attachment, attachments = [], resolveDownloadURL = () => '') {
  const isImage = attachment?.kind === 'image' || (attachment?.mediaType || '').startsWith('image/');
  if (!isImage) return null;
  const gallery = attachmentImageGallery(attachments, resolveDownloadURL);
  const src = attachment?.kind === 'image' && safeAttachmentURL(attachment.url)
    ? safeAttachmentURL(attachment.url)
    : resolveDownloadURL(attachment);
  return {
    gallery,
    src,
    index: Math.max(0, gallery.findIndex((item) => item.src === src))
  };
}
