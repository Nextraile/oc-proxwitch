<script lang="ts">
  import { onMount } from 'svelte';
  import { formatTokensPerSecond } from '../format';
  import { usage } from '../stores/usage';

  onMount(() => {
    usage.start();
    return () => {
      usage.stop();
      usage.cancel();
    };
  });
</script>

<section class="usage" aria-labelledby="usage-heading" aria-busy={$usage.loading}>
  <div class="header">
    <h2 id="usage-heading">Usage</h2>
  </div>

  {#if $usage.error}
    <p class="error" role="alert">Usage unavailable: {$usage.error}</p>
  {/if}

  <dl>
    <div>
      <dt>Today total</dt>
      <dd>{$usage.today.totalTokens}</dd>
    </div>
    <div>
      <dt>Prompt tokens</dt>
      <dd>{$usage.today.promptTokens}</dd>
    </div>
    <div>
      <dt>Completion tokens</dt>
      <dd>{$usage.today.completionTokens}</dd>
    </div>
    <div>
      <dt>Requests today</dt>
      <dd>{$usage.today.requests}</dd>
    </div>
    <div>
      <dt>Recent window</dt>
      <dd>{$usage.recent.windowSeconds}s</dd>
    </div>
    <div>
      <dt>Recent tokens</dt>
      <dd>{$usage.recent.totalTokens}</dd>
    </div>
    <div>
      <dt>Recent requests</dt>
      <dd>{$usage.recent.requests}</dd>
    </div>
    <div>
      <dt>Throughput</dt>
      <dd>{formatTokensPerSecond($usage.recent.tokensPerSecond)} tok/s</dd>
    </div>
  </dl>

  <h3 id="usage-models-heading">By model</h3>
  {#if $usage.byModel.length === 0}
    <p class="empty">No token usage yet</p>
  {:else}
    <div class="table-wrap">
      <table aria-labelledby="usage-models-heading">
        <thead>
          <tr>
            <th scope="col">Model</th>
            <th scope="col">Prompt</th>
            <th scope="col">Completion</th>
            <th scope="col">Total</th>
            <th scope="col">Requests</th>
          </tr>
        </thead>
        <tbody>
          {#each $usage.byModel as model (model.model)}
            <tr>
              <th scope="row">{model.model}</th>
              <td>{model.promptTokens}</td>
              <td>{model.completionTokens}</td>
              <td>{model.totalTokens}</td>
              <td>{model.requests}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</section>

<style>
  .usage {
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

  h3 {
    margin: 1.25rem 0 0;
    font-size: 0.875rem;
    font-weight: 600;
  }

  dl {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(10rem, 1fr));
    gap: 0.75rem;
    margin: 1rem 0 0;
  }

  dt {
    color: #94a3b8;
    font-size: 0.75rem;
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }

  dd {
    margin: 0.25rem 0 0;
    overflow-wrap: anywhere;
  }

  .table-wrap {
    margin-top: 0.75rem;
    overflow-x: auto;
  }

  table {
    border-collapse: collapse;
    width: 100%;
  }

  th,
  td {
    border-bottom: 1px solid #1e293b;
    padding: 0.5rem 0.75rem 0.5rem 0;
    text-align: left;
    white-space: nowrap;
  }

  th {
    color: #94a3b8;
    font-size: 0.75rem;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }

  tbody th {
    color: inherit;
    font-size: 0.875rem;
    font-weight: 500;
    text-transform: none;
    letter-spacing: 0;
  }

  .empty {
    color: #94a3b8;
    margin: 0.75rem 0 0;
  }

  .error {
    color: #fca5a5;
    margin: 0.75rem 0 0;
  }
</style>
