<script lang="ts">
  import { rotations } from '../stores/rotations';

  let items = $derived($rotations.items);
  let loading = $derived($rotations.loading);
  let error = $derived($rotations.error);
  let hasItems = $derived(items.length > 0);
</script>

<section class="rotation-list" aria-labelledby="rotations-heading" aria-busy={loading}>
  <h2 id="rotations-heading">Recent rotations</h2>

  {#if error}
    <p class="error" role="alert">{error}</p>
  {/if}

  {#if loading && !hasItems}
    <p role="status">Loading rotations…</p>
  {:else if !hasItems}
    <p class="empty">No rotations yet</p>
  {:else}
    <ol class="items">
      {#each items as item (item.id)}
        <li>
          <div class="summary">
            <span class="status" data-status={item.status}>{item.status}</span>
            <span>{item.trigger}</span>
            <span>attempts: {item.attempts}</span>
          </div>
          <dl>
            <div>
              <dt>ID</dt>
              <dd class="data" translate="no">{item.id}</dd>
            </div>
            {#if item.activeIpBefore}
              <div>
                <dt>Previous IP</dt>
                <dd class="data" translate="no">{item.activeIpBefore}</dd>
              </div>
            {/if}
            {#if item.activeIpAfter}
              <div>
                <dt>New IP</dt>
                <dd class="data" translate="no">{item.activeIpAfter}</dd>
              </div>
            {/if}
            <div>
              <dt>Started</dt>
              <dd class="data" translate="no">
                <time datetime={item.startedAt}>{item.startedAt}</time>
              </dd>
            </div>
            {#if item.note}
              <div>
                <dt>Note</dt>
                <dd>{item.note}</dd>
              </div>
            {/if}
          </dl>
          {#if item.error}
            <p class="error" role="alert">{item.error.message}</p>
          {/if}
        </li>
      {/each}
    </ol>
  {/if}
</section>

<style>
  .rotation-list {
    min-width: 0;
    border: 1px solid var(--line-strong);
    border-radius: 0;
    background: var(--panel);
    padding: 1.25rem;
  }

  h2 {
    margin: 0;
    font-size: 1.05rem;
    font-weight: 600;
    text-wrap: balance;
  }

  .items {
    display: grid;
    gap: 0.75rem;
    list-style: none;
    margin: 1rem 0 0;
    padding: 0 0 0 1.25rem;
    border-left: 2px solid var(--line-strong);
  }

  li {
    position: relative;
    border: 1px solid var(--line);
    border-radius: 0;
    background: var(--field-deep);
    padding: 0.85rem;
  }

  li::before {
    content: '';
    position: absolute;
    top: 1.05rem;
    left: calc(-1.25rem - 5px);
    width: 0.5rem;
    height: 0.5rem;
    background: var(--amber);
  }

  .summary {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    align-items: center;
    font-size: 0.875rem;
  }

  .status {
    border: 1px solid var(--line-strong);
    border-radius: 0;
    color: var(--mist);
    font-family: var(--font-data);
    font-size: 0.75rem;
    padding: 0.15rem 0.45rem;
  }

  .status[data-status='searching'] {
    border-color: var(--amber);
    color: var(--amber);
  }

  .status[data-status='failed'] {
    border-color: var(--coral);
    color: var(--coral);
  }

  .status[data-status='succeeded'] {
    border-color: color-mix(in srgb, var(--mist) 50%, transparent);
  }

  dl {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(9rem, 1fr));
    gap: 0.5rem;
    margin: 0.75rem 0 0;
  }

  dt {
    color: var(--haze);
    font-size: 0.8125rem;
    font-weight: 600;
  }

  dd {
    margin: 0.125rem 0 0;
    overflow-wrap: anywhere;
    font-size: 0.875rem;
  }

  .data {
    font-family: var(--font-data);
    font-variant-numeric: tabular-nums;
  }

  .error {
    color: var(--coral);
    margin: 0.5rem 0 0;
  }

  .empty {
    color: var(--haze);
  }

  [role='status'] {
    color: var(--amber);
    margin: 0.75rem 0 0;
  }
</style>
