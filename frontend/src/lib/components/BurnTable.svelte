<script lang="ts">
  import ActionBar from './ActionBar.svelte';
  import { formatDuration } from '../format';
  import { burnedIPs, type BurnItem } from '../stores/burn';

  let items = $derived($burnedIPs.items);
  let loading = $derived($burnedIPs.loading);
  let error = $derived($burnedIPs.error);
  let hasItems = $derived(items.length > 0);

  function ttlPercent(item: BurnItem): number {
    const burnedMs = Date.parse(item.burnedAt);
    const expiresMs = Date.parse(item.expiresAt);
    if (Number.isNaN(burnedMs) || Number.isNaN(expiresMs)) {
      return 0;
    }
    const totalSeconds = (expiresMs - burnedMs) / 1000;
    if (totalSeconds <= 0) {
      return 0;
    }
    const percent = Math.round((item.remainingTtlSeconds / totalSeconds) * 100);
    return Math.max(0, Math.min(100, percent));
  }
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
        <caption>Burned IP entries and remaining TTL</caption>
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
              <td class="data" translate="no">{item.ip}</td>
              <td>{item.reason}</td>
              <td aria-label={`TTL remaining for ${item.ip}`}>
                <div class="ttl-cell">
                  <span class="ttl-bar" aria-hidden="true">
                    <span class="ttl-fill" style:width={`${ttlPercent(item)}%`}></span>
                  </span>
                  <span class="data">{formatDuration(item.remainingTtlSeconds)}</span>
                </div>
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
    min-width: 0;
    border: 1px solid var(--line-strong);
    border-radius: 0;
    background: var(--panel);
    padding: 1.25rem;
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
    font-size: 1.05rem;
    font-weight: 600;
    text-wrap: balance;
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
    color: var(--haze);
    font-size: 0.8125rem;
    margin-bottom: 0.5rem;
    text-align: left;
  }

  th,
  td {
    border-bottom: 1px solid var(--line);
    padding: 0.65rem 0.75rem 0.65rem 0;
    text-align: left;
    vertical-align: middle;
    overflow-wrap: anywhere;
  }

  th {
    color: var(--haze);
    font-size: 0.8125rem;
    font-weight: 600;
  }

  .data {
    font-family: var(--font-data);
    font-variant-numeric: tabular-nums;
  }

  .ttl-cell {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-width: 8rem;
  }

  .ttl-bar {
    display: block;
    flex: 1 1 5rem;
    height: 0.45rem;
    border: 1px solid var(--line);
    background: color-mix(in srgb, var(--haze) 18%, var(--ink));
    overflow: hidden;
  }

  .ttl-fill {
    display: block;
    height: 100%;
    background: var(--amber);
  }

  button {
    min-height: 2.75rem;
    touch-action: manipulation;
    border: 1px solid var(--coral);
    border-radius: 0;
    background: var(--coral);
    color: var(--ink);
    cursor: pointer;
    font: inherit;
    font-weight: 600;
    padding: 0.45rem 0.75rem;
    transition:
      background-color 120ms ease,
      border-color 120ms ease,
      color 120ms ease,
      transform 120ms ease;
  }

  button:hover:not(:disabled) {
    background: color-mix(in srgb, var(--coral) 82%, var(--mist));
    border-color: color-mix(in srgb, var(--coral) 82%, var(--mist));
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

  .error {
    color: var(--coral);
    margin: 0.75rem 0 0;
  }

  .empty {
    color: var(--haze);
  }

  [role='status'] {
    color: var(--amber);
    margin: 0.75rem 0 0;
  }
</style>
