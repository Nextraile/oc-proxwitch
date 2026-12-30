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
    border: 1px solid #475569;
    border-radius: 0.375rem;
    background: #1e293b;
    color: inherit;
    cursor: pointer;
    font: inherit;
    padding: 0.5rem 0.875rem;
  }

  button:hover:not(:disabled) {
    background: #334155;
  }

  button:focus-visible {
    outline: 2px solid #38bdf8;
    outline-offset: 2px;
  }

  button:disabled {
    cursor: not-allowed;
    opacity: 0.6;
  }

  .danger {
    border-color: #991b1b;
    background: #7f1d1d;
  }

  .danger:hover:not(:disabled) {
    background: #991b1b;
  }
</style>
