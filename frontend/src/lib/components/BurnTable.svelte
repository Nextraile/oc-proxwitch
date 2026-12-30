<script lang="ts">
  import ActionBar from './ActionBar.svelte';
  import { formatDuration } from '../format';
  import { burnedIPs } from '../stores/burn';

  let items = $derived($burnedIPs.items);
  let loading = $derived($burnedIPs.loading);
  let error = $derived($burnedIPs.error);
  let hasItems = $derived(items.length > 0);
</script>

<section class="burn-table" aria-labelledby="burn-heading" aria-busy={loading}>
  <div class="header">
    <h2 id="burn-heading">Burned IPs</h2>
    <ActionBar
      onPurgeAll={() => burnedIPs.purgeAll()}
      purging={loading}
      purgeDisabled={!hasItems}
    />
  </div>

  {#if error}
    <p class="error" role="alert">{error}</p>
  {/if}

  {#if loading && !hasItems}
    <p role="status">Loading burned IPs…</p>
  {:else if !hasItems}
    <p class="empty">No burned IPs</p>
  {:else}
    <div class="table-wrap">
      <table>
        <caption> Burned IP entries and remaining TTL </caption>
        <thead>
          <tr>
            <th scope="col">IP address</th>
            <th scope="col">Reason</th>
            <th scope="col">TTL remaining</th>
            <th scope="col">Actions</th>
          </tr>
        </thead>
        <tbody>
          {#each items as item (item.ip)}
            <tr>
              <td>{item.ip}</td>
              <td>{item.reason}</td>
              <td aria-label={`TTL remaining for ${item.ip}`}>
                {formatDuration(item.remainingTtlSeconds)}
              </td>
              <td>
                <button
                  type="button"
                  class="danger"
                  aria-label={`Purge ${item.ip}`}
                  disabled={loading}
                  onclick={() => burnedIPs.purge(item.ip)}
                >
                  Purge
                </button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</section>

<style>
  .burn-table {
    border: 1px solid #334155;
    border-radius: 0.75rem;
    padding: 1rem;
  }

  .header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
    flex-wrap: wrap;
  }

  h2 {
    margin: 0;
    font-size: 1.125rem;
  }

  .table-wrap {
    margin-top: 1rem;
    overflow-x: auto;
  }

  table {
    width: 100%;
    border-collapse: collapse;
  }

  caption {
    color: #94a3b8;
    font-size: 0.75rem;
    margin-bottom: 0.5rem;
    text-align: left;
  }

  th,
  td {
    border-bottom: 1px solid #334155;
    padding: 0.5rem;
    text-align: left;
    vertical-align: middle;
  }

  th {
    color: #cbd5e1;
    font-size: 0.75rem;
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }

  button {
    border: 1px solid #991b1b;
    border-radius: 0.375rem;
    background: #7f1d1d;
    color: inherit;
    cursor: pointer;
    font: inherit;
    padding: 0.35rem 0.625rem;
  }

  button:hover:not(:disabled) {
    background: #991b1b;
  }

  button:focus-visible {
    outline: 2px solid #38bdf8;
    outline-offset: 2px;
  }

  button:disabled {
    cursor: not-allowed;
    opacity: 0.6;
  }

  .error {
    color: #fca5a5;
    margin: 0.75rem 0 0;
  }

  .empty {
    color: #94a3b8;
  }

  [role='status'] {
    margin: 0.75rem 0 0;
  }
</style>
