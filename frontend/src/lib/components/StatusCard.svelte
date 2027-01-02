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

  <ol class={{ 'route-rail': true, searching: $status.searching }} aria-label="Egress route">
    <li class="rail-stage">
      <span class="stage-label">Gateway</span>
      <span class="stage-value">Local</span>
    </li>
    <li class="rail-stage">
      <span class="stage-label">Egress source</span>
      <span class="stage-value" translate="no">{$status.egressSource}</span>
    </li>
    <li class="rail-stage rail-exit">
      <span class="stage-label">Active IP</span>
      <span class={{ 'exit-ip': true, 'empty-value': !activeIp }} translate="no">
        {activeIp ?? 'No active IP yet'}
      </span>
    </li>
    <li class="rail-stage">
      <span class="stage-label">Upstream</span>
      <span class="stage-value" translate="no">OpenCode</span>
    </li>
    {#if $status.searching}
      <span class="rail-pulse" aria-hidden="true"></span>
    {/if}
  </ol>

  <dl class="status-meta">
    <div>
      <dt>Uptime</dt>
      <dd class="data-value">{formatDuration($status.uptimeSeconds)}</dd>
    </div>
    <div>
      <dt>Rotation state</dt>
      <dd>{$status.searching ? 'Searching' : 'Idle'}</dd>
    </div>
  </dl>
</section>

<style>
  .status-card {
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

  .route-rail {
    position: relative;
    display: grid;
    grid-template-columns:
      minmax(0, 0.7fr) minmax(0, 0.8fr) minmax(0, 1.9fr)
      minmax(0, 0.7fr);
    gap: 0;
    margin: 1.25rem 0 0;
    padding: 1rem;
    list-style: none;
    background: var(--field-deep);
    border: 1px solid var(--line);
    overflow: hidden;
  }

  .route-rail.searching {
    border-color: color-mix(in srgb, var(--amber) 55%, var(--line));
  }

  .rail-stage {
    min-width: 0;
    padding: 0 0.85rem;
    border-left: 2px solid var(--line-strong);
  }

  .rail-stage:first-child {
    border-left: 0;
    padding-left: 0;
  }

  .stage-label {
    display: block;
    margin-bottom: 0.3rem;
    color: var(--haze);
    font-size: 0.8125rem;
    font-weight: 600;
  }

  .stage-value {
    display: block;
    color: var(--mist);
    font-size: 0.95rem;
    overflow-wrap: anywhere;
  }

  .rail-exit .stage-label {
    color: var(--amber);
  }

  .exit-ip {
    display: block;
    color: var(--amber);
    font-family: var(--font-data);
    font-size: clamp(1.35rem, 3vw, 2.25rem);
    font-variant-numeric: tabular-nums;
    font-weight: 700;
    line-height: 1.1;
    overflow-wrap: anywhere;
  }

  .exit-ip.empty-value {
    color: var(--haze);
    font-family: var(--font-ui);
    font-size: 1rem;
    font-weight: 500;
    line-height: 1.4;
  }

  .rail-pulse {
    position: absolute;
    bottom: 0;
    left: 0;
    width: 38%;
    height: 0;
    border-top: 3px dashed var(--amber);
    pointer-events: none;
    transform: translateX(-110%);
    animation: rail-sweep 1.6s linear infinite;
  }

  @keyframes rail-sweep {
    0% {
      transform: translateX(-110%);
      opacity: 0.25;
    }
    50% {
      opacity: 1;
    }
    100% {
      transform: translateX(280%);
      opacity: 0.25;
    }
  }

  .status-meta {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(10rem, 1fr));
    gap: 0.75rem 1rem;
    margin: 1rem 0 0;
  }

  .status-meta dt {
    color: var(--haze);
    font-size: 0.8125rem;
    font-weight: 600;
  }

  .status-meta dd {
    margin: 0.2rem 0 0;
    overflow-wrap: anywhere;
  }

  .data-value {
    font-family: var(--font-data);
    font-variant-numeric: tabular-nums;
  }

  .error {
    color: var(--coral);
    margin: 0.75rem 0 0;
  }

  [role='status'] {
    color: var(--amber);
    margin: 0.75rem 0 0;
  }

  @media (max-width: 720px) {
    .route-rail {
      grid-template-columns: minmax(0, 1fr);
      gap: 0.9rem;
    }

    .rail-stage,
    .rail-stage:first-child {
      border-left: 2px solid var(--line-strong);
      padding: 0 0 0 0.75rem;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .rail-pulse {
      animation: none;
      opacity: 0.75;
      transform: translateX(0);
    }
  }
</style>
