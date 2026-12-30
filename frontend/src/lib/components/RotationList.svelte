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
              <dd>{item.id}</dd>
            </div>
            {#if item.activeIpBefore}
              <div>
                <dt>Previous IP</dt>
                <dd>{item.activeIpBefore}</dd>
              </div>
            {/if}
            {#if item.activeIpAfter}
              <div>
                <dt>New IP</dt>
                <dd>{item.activeIpAfter}</dd>
              </div>
            {/if}
            <div>
              <dt>Started</dt>
              <dd><time datetime={item.startedAt}>{item.startedAt}</time></dd>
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
    border: 1px solid #334155;
    border-radius: 0.75rem;
    padding: 1rem;
  }

  h2 {
    margin: 0;
    font-size: 1.125rem;
  }

  .items {
    display: grid;
    gap: 0.75rem;
    list-style: none;
    margin: 1rem 0 0;
    padding: 0;
  }

  li {
    border: 1px solid #334155;
    border-radius: 0.5rem;
    padding: 0.75rem;
  }

  .summary {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    align-items: center;
    font-size: 0.875rem;
  }

  .status {
    border: 1px solid #475569;
    border-radius: 999px;
    padding: 0.125rem 0.5rem;
    text-transform: capitalize;
  }

  dl {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(9rem, 1fr));
    gap: 0.5rem;
    margin: 0.75rem 0 0;
  }

  dt {
    color: #94a3b8;
    font-size: 0.7rem;
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }

  dd {
    margin: 0.125rem 0 0;
    overflow-wrap: anywhere;
    font-size: 0.875rem;
  }

  .error {
    color: #fca5a5;
    margin: 0.5rem 0 0;
  }

  .empty {
    color: #94a3b8;
  }

  [role='status'] {
    margin: 0.75rem 0 0;
  }
</style>
