<script lang="ts">
  import { onMount } from 'svelte';
  import { formatDuration } from '../format';
  import { diagnostics } from '../stores/diagnostics';

  onMount(() => {
    diagnostics.start();
    return () => diagnostics.stop();
  });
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
    <div>
      <dt>Host IP</dt>
      <dd>{$diagnostics.hostIp || 'unknown'}</dd>
    </div>
    <div>
      <dt>Egress IP</dt>
      <dd>{$diagnostics.egressIp ?? 'No active egress IP'}</dd>
    </div>
    <div>
      <dt>Egress source</dt>
      <dd>{$diagnostics.egressSource}</dd>
    </div>
    <div>
      <dt>Lease age</dt>
      <dd>{formatDuration($diagnostics.leaseAgeSeconds)}</dd>
    </div>
    <div>
      <dt>Tunnel</dt>
      <dd>{$diagnostics.tunnel ? 'Active' : 'Inactive'}</dd>
    </div>
    <div>
      <dt>Readiness</dt>
      <dd>{$diagnostics.readiness}</dd>
    </div>
    <div>
      <dt>Rotation state</dt>
      <dd>{$diagnostics.searching ? 'Searching' : 'Idle'}</dd>
    </div>
  </dl>
</section>

<style>
  .diagnostics {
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

  .direct-egress-alert {
    background: #7f1d1d;
    border: 1px solid #b91c1c;
    border-radius: 0.5rem;
    color: #fecaca;
    margin: 0.75rem 0 0;
    padding: 0.75rem 1rem;
  }

  .error {
    color: #fca5a5;
    margin: 0.75rem 0 0;
  }
</style>
