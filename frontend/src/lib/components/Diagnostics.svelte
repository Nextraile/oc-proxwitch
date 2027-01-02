<script lang="ts">
  import { formatDuration } from '../format';
  import { diagnostics } from '../stores/diagnostics';
</script>

<section class="diagnostics" aria-labelledby="diagnostics-heading" aria-busy={$diagnostics.loading}>
  <div class="header">
    <h2 id="diagnostics-heading">Diagnostics</h2>
  </div>

  {#if $diagnostics.directEgress}
    <p class="direct-egress-alert" role="alert">
      Direct egress detected. Traffic is leaving without the proxy lease.
    </p>
  {/if}

  {#if $diagnostics.error}
    <p class="error" role="alert">Diagnostics unavailable: {$diagnostics.error}</p>
  {/if}

  <dl>
    <div class="annunciator">
      <dt>Host IP</dt>
      <dd class="data" translate="no">{$diagnostics.hostIp || 'unknown'}</dd>
    </div>
    <div
      class={{
        annunciator: true,
        ok: $diagnostics.egressStatus === 'ok',
        degraded: $diagnostics.egressStatus === 'degraded',
      }}
    >
      <dt>Egress IP</dt>
      <dd class="data" translate="no">{$diagnostics.egressIp ?? 'No active egress IP'}</dd>
    </div>
    <div class="annunciator">
      <dt>Egress source</dt>
      <dd>{$diagnostics.egressSource}</dd>
    </div>
    <div class="annunciator">
      <dt>Lease age</dt>
      <dd class="data">{formatDuration($diagnostics.leaseAgeSeconds)}</dd>
    </div>
    <div class={{ annunciator: true, active: $diagnostics.tunnel }}>
      <dt>Tunnel</dt>
      <dd>{$diagnostics.tunnel ? 'Active' : 'Inactive'}</dd>
    </div>
    <div
      class={{
        annunciator: true,
        ok: $diagnostics.readiness === 'ok',
        degraded: $diagnostics.readiness === 'degraded',
      }}
    >
      <dt>Readiness</dt>
      <dd>{$diagnostics.readiness}</dd>
    </div>
    <div class={{ annunciator: true, searching: $diagnostics.searching }}>
      <dt>Rotation state</dt>
      <dd>{$diagnostics.searching ? 'Searching' : 'Idle'}</dd>
    </div>
  </dl>
</section>

<style>
  .diagnostics {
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

  dl {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(10rem, 1fr));
    gap: 0.85rem 1rem;
    margin: 1rem 0 0;
  }

  .annunciator {
    position: relative;
    min-width: 0;
    padding-left: 1rem;
  }

  .annunciator::before {
    content: '';
    position: absolute;
    top: 0.35rem;
    left: 0;
    width: 0.5rem;
    height: 0.5rem;
    background: var(--haze);
    opacity: 0.45;
  }

  .annunciator.ok::before {
    background: var(--mist);
    opacity: 1;
  }

  .annunciator.degraded::before {
    background: var(--coral);
    opacity: 1;
  }

  .annunciator.active::before,
  .annunciator.searching::before {
    background: var(--amber);
    opacity: 1;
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

  .data {
    font-family: var(--font-data);
    font-variant-numeric: tabular-nums;
  }

  .direct-egress-alert {
    background: color-mix(in srgb, var(--coral) 22%, var(--panel));
    border: 1px solid var(--coral);
    border-left: 6px solid var(--coral);
    border-radius: 0;
    color: var(--mist);
    margin: 0.75rem 0 0;
    padding: 0.75rem 1rem;
  }

  .error {
    color: var(--coral);
    margin: 0.75rem 0 0;
  }
</style>
