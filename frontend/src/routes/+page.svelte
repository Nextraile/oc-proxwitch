<script lang="ts">
  import { onMount } from 'svelte';
  import BurnTable from '../lib/components/BurnTable.svelte';
  import Diagnostics from '../lib/components/Diagnostics.svelte';
  import RotationList from '../lib/components/RotationList.svelte';
  import StatusCard from '../lib/components/StatusCard.svelte';
  import Usage from '../lib/components/Usage.svelte';
  import { burnedIPs } from '../lib/stores/burn';
  import { diagnostics } from '../lib/stores/diagnostics';
  import { rotations } from '../lib/stores/rotations';
  import { status } from '../lib/stores/status';
  import { dashboardSync, syncState } from '../lib/stores/sync';
  import { usage } from '../lib/stores/usage';

  let backendIssue = $derived(
    Boolean(
      $status.error || $burnedIPs.error || $rotations.error || $diagnostics.error || $usage.error,
    ),
  );

  let connectionLabel = $derived(
    $syncState.paused
      ? 'Paused'
      : $syncState.connection === 'open'
        ? $syncState.stale
          ? 'Connection stale'
          : 'Live'
        : $syncState.connection === 'connecting'
          ? 'Connecting…'
          : $syncState.connection === 'reconnecting'
            ? 'Reconnecting…'
            : $syncState.connection === 'closed'
              ? 'Offline'
              : 'Idle',
  );

  onMount(() => dashboardSync.start());
</script>

<a class="skip-link" href="#dashboard-main">Skip to dashboard</a>

<div class="dashboard">
  <header class="dashboard-header">
    <div class="title-block">
      <p class="context-label">Local gateway</p>
      <h1>IP Rotator</h1>
      <p class="subtitle">Active egress IP, burn list, and rotation history in one place.</p>
    </div>
    <p
      class={{
        'connection-badge': true,
        paused: $syncState.paused,
        stale: $syncState.stale,
      }}
      aria-live="polite"
      data-state={$syncState.connection}
      title={$syncState.streamError ?? undefined}
    >
      <span class="connection-marker" aria-hidden="true"></span>
      {connectionLabel}
    </p>
  </header>

  {#if backendIssue}
    <p class="banner" role="alert">
      Backend unavailable. Check the API connection; retrying will happen automatically.
    </p>
  {/if}

  {#if $syncState.streamError}
    <p class="banner stream-error" role="alert">
      Live updates interrupted: {$syncState.streamError}. Polling continues.
    </p>
  {/if}

  <main id="dashboard-main" class="layout" aria-label="Dashboard" tabindex="-1">
    <StatusCard />
    <BurnTable />
    <div class="split-zone">
      <RotationList />
      <Diagnostics />
    </div>
    <Usage />
  </main>
</div>

<style>
  :global(:root) {
    color-scheme: dark;
    --ink: #081a20;
    --panel: #102a31;
    --mist: #eaf3ee;
    --haze: #9ab4ae;
    --amber: #ffb454;
    --coral: #ff6b5e;
    --line: color-mix(in srgb, var(--haze) 26%, transparent);
    --line-strong: color-mix(in srgb, var(--haze) 48%, transparent);
    --field-deep: color-mix(in srgb, var(--panel) 78%, var(--ink));
    --font-ui: 'Bahnschrift', 'DIN Alternate', 'Segoe UI', system-ui, sans-serif;
    --font-data: 'Cascadia Mono', 'IBM Plex Mono', ui-monospace, Consolas, monospace;
  }

  :global(*) {
    box-sizing: border-box;
  }

  :global(body) {
    margin: 0;
    background: var(--ink);
    color: var(--mist);
    font-family: var(--font-ui);
    line-height: 1.5;
  }

  :global(button) {
    font: inherit;
    touch-action: manipulation;
  }

  :global(a:focus-visible),
  :global(button:focus-visible),
  :global([tabindex]:focus-visible) {
    outline: 2px solid var(--amber);
    outline-offset: 2px;
  }

  .skip-link {
    position: absolute;
    top: 0.75rem;
    left: 1rem;
    z-index: 10;
    padding: 0.55rem 0.85rem;
    background: var(--amber);
    color: var(--ink);
    font-weight: 600;
    text-decoration: none;
    transform: translateY(-200%);
    transition: transform 120ms ease;
  }

  .skip-link:hover {
    background: color-mix(in srgb, var(--amber) 82%, var(--mist));
  }

  .skip-link:focus-visible {
    transform: translateY(0);
  }

  .dashboard {
    margin: 0 auto;
    max-width: 96rem;
    padding: 1.25rem 1rem 3rem;
  }

  .dashboard-header {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    justify-content: space-between;
    gap: 1rem;
    margin-bottom: 1.5rem;
  }

  .title-block {
    min-width: 0;
  }

  .context-label {
    color: var(--haze);
    font-size: 0.8125rem;
    margin: 0 0 0.25rem;
  }

  h1 {
    font-size: clamp(1.85rem, 4vw, 2.9rem);
    font-weight: 700;
    line-height: 1.05;
    margin: 0;
    text-wrap: balance;
  }

  .subtitle {
    color: var(--haze);
    margin: 0.5rem 0 0;
    max-width: 60ch;
  }

  .connection-badge {
    display: inline-flex;
    align-items: center;
    gap: 0.5rem;
    margin: 0;
    padding: 0.4rem 0.7rem;
    border: 1px solid var(--line-strong);
    background: var(--field-deep);
    color: var(--mist);
    font-family: var(--font-data);
    font-size: 0.75rem;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }

  .connection-marker {
    display: inline-block;
    width: 0.5rem;
    height: 0.5rem;
    background: var(--haze);
  }

  .connection-badge[data-state='open'] .connection-marker {
    background: var(--amber);
  }

  .connection-badge[data-state='closed'] .connection-marker,
  .connection-badge.stale .connection-marker {
    background: var(--coral);
  }

  .connection-badge.paused .connection-marker {
    background: var(--haze);
  }

  .banner {
    background: color-mix(in srgb, var(--coral) 16%, var(--panel));
    border: 1px solid var(--coral);
    border-left: 6px solid var(--coral);
    color: var(--mist);
    margin: 0 0 1rem;
    padding: 0.75rem 1rem;
  }

  .layout {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 1rem;
    min-width: 0;
    scroll-margin-top: 1rem;
  }

  .split-zone {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 1rem;
    min-width: 0;
    align-items: start;
  }

  @media (min-width: 768px) {
    .dashboard {
      padding: 2rem 1.75rem 3.5rem;
    }
  }

  @media (min-width: 900px) {
    .split-zone {
      grid-template-columns: minmax(0, 1.15fr) minmax(0, 0.85fr);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    :global(*),
    :global(*::before),
    :global(*::after) {
      animation: none !important;
      transition: none !important;
      scroll-behavior: auto !important;
    }
  }
</style>
