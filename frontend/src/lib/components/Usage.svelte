<script lang="ts">
  import { formatTokensPerSecond } from '../format';
  import { usage } from '../stores/usage';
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
              <th scope="row" translate="no">{model.model}</th>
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

  h3 {
    margin: 1.25rem 0 0;
    font-size: 0.95rem;
    font-weight: 600;
    text-wrap: balance;
  }

  dl {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(10rem, 1fr));
    gap: 0.75rem 1rem;
    margin: 1rem 0 0;
  }

  dt {
    color: var(--haze);
    font-size: 0.8125rem;
    font-weight: 600;
  }

  dd {
    margin: 0.25rem 0 0;
    overflow-wrap: anywhere;
  }

  dl dd {
    font-family: var(--font-data);
    font-variant-numeric: tabular-nums;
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
    border-bottom: 1px solid var(--line);
    padding: 0.55rem 0.75rem 0.55rem 0;
    text-align: left;
    white-space: nowrap;
  }

  th {
    color: var(--haze);
    font-size: 0.8125rem;
    font-weight: 600;
  }

  tbody th {
    color: inherit;
    font-family: var(--font-data);
    font-size: 0.875rem;
    font-weight: 500;
  }

  td {
    font-family: var(--font-data);
    font-variant-numeric: tabular-nums;
    font-size: 0.875rem;
  }

  .empty {
    color: var(--haze);
    margin: 0.75rem 0 0;
  }

  .error {
    color: var(--coral);
    margin: 0.75rem 0 0;
  }
</style>
