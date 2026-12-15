// Shared DOM action for rendered markdown code blocks: copy button and
// expand/collapse label sync. Used by the chat transcript and modal views.

export function codeBlockControls(node) {
  const handleClick = (event) => { void copyCodeBlock(event); };
  node.addEventListener('click', handleClick);
  node.addEventListener('toggle', updateCodeBlockToggle);
  return {
    destroy() {
      node.removeEventListener('click', handleClick);
      node.removeEventListener('toggle', updateCodeBlockToggle);
    }
  };
}

async function copyCodeBlock(event) {
  const button = event.target.closest('.code-copy');
  if (!button) return;
  event.preventDefault();
  event.stopPropagation();
  const code = button.closest('.code-block')?.querySelector('code')?.textContent || '';
  if (!code) return;
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(code);
    } else {
      const textarea = document.createElement('textarea');
      textarea.value = code;
      textarea.style.position = 'fixed';
      textarea.style.opacity = '0';
      document.body.appendChild(textarea);
      textarea.select();
      document.execCommand('copy');
      textarea.remove();
    }
    button.textContent = 'Copied';
    button.classList.add('copied');
    window.setTimeout(() => {
      button.textContent = 'Copy';
      button.classList.remove('copied');
    }, 1600);
  } catch {
    button.textContent = 'Failed';
    window.setTimeout(() => { button.textContent = 'Copy'; }, 1600);
  }
}

function updateCodeBlockToggle(event) {
  const block = event.target.closest('.code-block');
  if (!block) return;
  const toggle = block.querySelector('.code-block-toggle');
  if (toggle) toggle.textContent = block.open ? toggle.dataset.collapse : toggle.dataset.expand;
}
