<script>
  import { t } from '../../lib/preferences.js';
  import { History, Plus } from '@lucide/svelte';

  export let onNewTask = () => {};
</script>

<div class="wb-empty">
  <div class="wb-empty-inner">
    <div class="wb-empty-art" aria-hidden="true">
      <svg class="wb-empty-trail" viewBox="0 0 360 220" fill="none">
        <path d="M46 170C78 138 96 92 138 82c32-8 52 18 76 22 28 5 54-18 78-52" stroke="var(--primary)" stroke-width="1.2" stroke-dasharray="3 7" opacity=".42" />
        <path d="M58 68c31 4 52 26 68 56 14 24 42 42 74 50" stroke="var(--primary)" stroke-width="1.1" stroke-dasharray="2 8" opacity=".22" />
        <circle cx="138" cy="82" r="3" fill="var(--primary)" opacity=".55" />
        <circle cx="214" cy="104" r="2.4" fill="var(--primary)" opacity=".4" />
        <circle cx="292" cy="52" r="2.8" fill="var(--primary)" opacity=".45" />
        <circle cx="106" cy="164" r="2" fill="var(--primary)" opacity=".3" />
      </svg>
      <span class="wb-empty-glow"></span>
      <span class="wb-empty-mark">
        <img src="/mothx-small.ico" alt="" />
      </span>
    </div>

    <div class="wb-empty-copy">
      <h2>{$t('workbench.empty.title') || 'Start something new'}</h2>
      <p>{$t('workbench.empty.hint') || 'Begin with an idea, a review, or a fix.'}</p>
    </div>

    <div class="wb-empty-actions">
      <button type="button" class="wb-empty-cta" onclick={onNewTask}>
        <Plus size={16} strokeWidth={2} aria-hidden="true" />
        <span>{$t('workbench.empty.newTask') || 'New task'}</span>
      </button>
      <a class="wb-empty-history" href="#/sessions">
        <History size={16} strokeWidth={1.8} aria-hidden="true" />
        <span>{$t('workbench.empty.history') || 'History'}</span>
      </a>
    </div>
  </div>
</div>

<style>
  .wb-empty {
    display: grid;
    place-items: center;
    place-content: safe center;
    height: 100%;
    min-height: 0;
    padding: 20px;
    overflow-y: auto;
    background: var(--bg);
  }
  .wb-empty-inner {
    display: grid;
    justify-items: center;
    gap: 8px;
    width: min(100%, 480px);
    text-align: center;
  }
  .wb-empty-art {
    position: relative;
    display: grid;
    place-items: center;
    width: min(100%, 336px);
    height: 152px;
    isolation: isolate;
  }
  .wb-empty-art::before {
    position: absolute;
    inset: 18px 8px 12px;
    z-index: -2;
    background-image: radial-gradient(circle at 1px 1px, color-mix(in srgb, var(--primary) 17%, transparent) 1px, transparent 0);
    background-size: 14px 14px;
    mask-image: radial-gradient(closest-side, #000 16%, transparent 76%);
    content: '';
  }
  .wb-empty-trail {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    z-index: -1;
  }
  .wb-empty-glow {
    position: absolute;
    width: 150px;
    height: 150px;
    border-radius: 50%;
    background: radial-gradient(circle, color-mix(in srgb, var(--primary) 13%, transparent), transparent 68%);
  }
  .wb-empty-mark {
    display: grid;
    place-items: center;
    width: 86px;
    height: 86px;
    border: 1px solid var(--moth-brand-line);
    border-radius: 50%;
    background: color-mix(in srgb, var(--bg) 86%, transparent);
    box-shadow: 0 10px 34px color-mix(in srgb, var(--primary) 12%, transparent), inset 0 0 0 5px color-mix(in srgb, var(--primary) 4%, transparent);
  }
  .wb-empty-mark img {
    display: block;
    width: 46px;
    height: 46px;
    object-fit: contain;
  }
  .wb-empty-copy {
    display: grid;
    justify-items: center;
    gap: 6px;
    max-width: 380px;
  }
  .wb-empty h2 {
    margin: 0;
    color: var(--text);
    font-size: clamp(21px, 2.4vw, 26px);
    font-weight: 680;
    letter-spacing: -.025em;
  }
  .wb-empty p {
    margin: 0;
    color: var(--text-secondary);
    font-size: 13.5px;
    line-height: 1.65;
    text-wrap: balance;
  }
  .wb-empty-actions {
    display: flex;
    align-items: center;
    justify-content: center;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: 6px;
  }
  .wb-empty-cta,
  .wb-empty-history {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 7px;
    min-height: 38px;
    padding: 0 18px;
    border-radius: 10px;
    font-size: 13px;
    font-weight: 600;
    line-height: 1;
    text-decoration: none;
    cursor: pointer;
    transition: background-color var(--moth-motion-fast) ease, border-color var(--moth-motion-fast) ease, color var(--moth-motion-fast) ease;
  }
  .wb-empty-cta {
    border: 1px solid var(--primary);
    background: var(--primary);
    color: var(--primary-contrast);
    box-shadow: 0 3px 12px color-mix(in srgb, var(--primary) 18%, transparent);
  }
  .wb-empty-cta:hover {
    border-color: var(--primary-hover);
    background: var(--primary-hover);
  }
  .wb-empty-history {
    border: 1px solid var(--moth-brand-line);
    background: color-mix(in srgb, var(--bg) 78%, transparent);
    color: var(--text);
  }
  .wb-empty-history:hover {
    border-color: var(--primary);
    background: var(--moth-brand-soft);
    color: var(--primary-hover);
  }
  .wb-empty-cta:focus-visible,
  .wb-empty-history:focus-visible {
    outline: 2px solid var(--primary);
    outline-offset: 2px;
  }
  @media (max-width: 520px) {
    .wb-empty {
      padding: 18px 16px;
    }
    .wb-empty-art {
      height: 120px;
    }
    .wb-empty-mark {
      width: 72px;
      height: 72px;
    }
    .wb-empty-mark img {
      width: 38px;
      height: 38px;
    }
    .wb-empty-copy {
      max-width: 300px;
    }
    .wb-empty-actions {
      width: 100%;
      flex-direction: column;
      align-items: stretch;
    }
    .wb-empty-cta,
    .wb-empty-history {
      width: 100%;
    }
  }
  @media (max-height: 560px) {
    .wb-empty-art {
      height: 104px;
    }
    .wb-empty-mark {
      width: 64px;
      height: 64px;
    }
    .wb-empty-mark img {
      width: 34px;
      height: 34px;
    }
    .wb-empty-glow {
      width: 112px;
      height: 112px;
    }
    .wb-empty-actions {
      margin-top: 2px;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .wb-empty-cta,
    .wb-empty-history {
      transition: none;
    }
  }
</style>
