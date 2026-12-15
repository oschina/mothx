import assert from 'node:assert/strict';
import test from 'node:test';

import {
  attachmentDownloadURL,
  attachmentImageGallery,
  attachmentPreviewTarget
} from './chat-attachments.js';

test('provider-backed downloads require a session and supported capability', () => {
  const attachment = { providerRef: 'ref/1' };
  assert.equal(
    attachmentDownloadURL(attachment, 's 1', {}),
    '/api/attachments/ref%2F1?session_id=s%201'
  );
  assert.equal(attachmentDownloadURL(attachment, '', {}), '');
  assert.equal(attachmentDownloadURL({ providerRef: '' }, 's1', {}), '');
  assert.equal(attachmentDownloadURL(attachment, 's1', { attachmentDownload: false }), '');
  assert.equal(attachmentDownloadURL(attachment, 's1', { responses: { supportsAttachmentDownload: false } }), '');
});

test('image gallery and preview target filter unsafe or non-image entries', () => {
  const resolve = (attachment) => attachment.providerRef ? `/download/${attachment.providerRef}` : '';
  const attachments = [
    { kind: 'image', url: 'https://example.com/a.png', name: 'a' },
    { kind: 'file', mediaType: 'image/png', providerRef: 'r1', name: 'b' },
    { kind: 'image', url: 'http://insecure.example/b.png', name: 'bad' },
    { kind: 'file', mediaType: 'text/plain', name: 'text' }
  ];
  const gallery = attachmentImageGallery(attachments, resolve);
  assert.deepEqual(gallery, [
    { src: 'https://example.com/a.png', name: 'a' },
    { src: '/download/r1', name: 'b' }
  ]);
  const target = attachmentPreviewTarget(attachments[1], attachments, resolve);
  assert.equal(target.src, '/download/r1');
  assert.equal(target.index, 1);
  assert.equal(attachmentPreviewTarget(attachments[3], attachments, resolve), null);
});
