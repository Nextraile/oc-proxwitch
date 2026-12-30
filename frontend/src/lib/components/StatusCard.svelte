<script lang="ts">
  import ActionBar from './ActionBar.svelte';
  import { formatDuration } from '../format';
  import { status } from '../stores/status';
  import { rotations } from '../stores/rotations';

  let activeIp = $derived($status.activeIp);
  let busy = $derived($status.loading || $rotations.loading || $status.searching);
  let error = $derived($status.error ?? $rotations.error);
  let rotationRequested = $derived($rotations.loading);
</script>

<section class="status-card" aria-labelledby="status-heading" aria-busy={$status.loading}>
  <div class="header">
    <h2 id="status-heading">Gateway status</h2>
    <ActionBar onRotate={() => rotations.rotateNow()} rotating={busy} />
  </div>

  {#if error}
    <p class="error" role="alert">{error}</p>
  {/if}

  {#if rotationRequested}
    <p role="status">Rotation requested…</p>
  {:else if $status.searching}
    <p role="status">Rotation in progress…</p>
  {/if}

  <dl>
    <div>
      <dt>Active IP</dt>
      <dd>{activeIp ?? 'No active IP yet'}</dd>
    </div>
    <div>
      <dt>Egress source</dt>
      <dd>{$status.egressSource}</dd>
    </div>
    <div>
      <dt>Uptime</dt>
      <dd>{formatDuration($status.uptimeSeconds)}</dd>
    </div>
    <div>
      <dt>Rotation state</dt>
      <dd>{$status.searching ? 'Searching' : 'Idle'}</dd>
    </div>
  </dl>
</section>

<style>
  .status-card {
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

  .error {
    color: #fca5a5;
    margin: 0.75rem 0 0;
  }

  [role='status'] {
    margin: 0.75rem 0 0;
  }
</style>
