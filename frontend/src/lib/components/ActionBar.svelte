<script lang="ts">
  type Action = () => void | Promise<void>;

  interface Props {
    onRotate?: Action;
    onPurgeAll?: Action;
    rotating?: boolean;
    purging?: boolean;
    rotateDisabled?: boolean;
    purgeDisabled?: boolean;
    rotateLabel?: string;
    purgeLabel?: string;
  }

  let {
    onRotate = undefined,
    onPurgeAll = undefined,
    rotating = false,
    purging = false,
    rotateDisabled = false,
    purgeDisabled = false,
    rotateLabel = 'Rotate now',
    purgeLabel = 'Purge all',
  }: Props = $props();

  async function invoke(action: Action | undefined): Promise<void> {
    if (!action) {
      return;
    }
    try {
      await action();
    } catch {
      // Callers/stores surface action errors through their own state.
    }
  }
</script>

<div class="action-bar" role="group" aria-label="Dashboard actions">
  {#if onRotate}
    <button
      type="button"
      disabled={rotating || rotateDisabled}
      aria-busy={rotating}
      onclick={() => void invoke(onRotate)}
    >
      {rotateLabel}
    </button>
  {/if}
  {#if onPurgeAll}
    <button
      type="button"
      class="danger"
      disabled={purging || purgeDisabled}
      aria-busy={purging}
      onclick={() => void invoke(onPurgeAll)}
    >
      {purgeLabel}
    </button>
  {/if}
</div>

<style>
  .action-bar {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    align-items: center;
  }

  button {
    min-height: 2.75rem;
    touch-action: manipulation;
    border: 1px solid var(--amber);
    border-radius: 0;
    background: var(--amber);
    color: var(--ink);
    cursor: pointer;
    font: inherit;
    font-weight: 600;
    padding: 0.55rem 1rem;
    transition:
      background-color 120ms ease,
      border-color 120ms ease,
      color 120ms ease,
      transform 120ms ease;
  }

  button:hover:not(:disabled) {
    background: color-mix(in srgb, var(--amber) 82%, var(--mist));
    border-color: color-mix(in srgb, var(--amber) 82%, var(--mist));
  }

  button:active:not(:disabled) {
    transform: translateY(1px);
  }

  button:focus-visible {
    outline: 2px solid var(--amber);
    outline-offset: 2px;
  }

  button:disabled {
    cursor: not-allowed;
    opacity: 0.55;
  }

  .danger {
    border-color: var(--coral);
    background: var(--coral);
    color: var(--ink);
  }

  .danger:hover:not(:disabled) {
    background: color-mix(in srgb, var(--coral) 82%, var(--mist));
    border-color: color-mix(in srgb, var(--coral) 82%, var(--mist));
  }
</style>
