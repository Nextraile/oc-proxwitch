<script lang="ts">
  import { onMount } from 'svelte';
  import BurnTable from '../lib/components/BurnTable.svelte';
  import Diagnostics from '../lib/components/Diagnostics.svelte';
  import RotationList from '../lib/components/RotationList.svelte';
  import StatusCard from '../lib/components/StatusCard.svelte';
  import Usage from '../lib/components/Usage.svelte';
  import { defaultEventStream } from '../lib/sse/events';
  import { burnedIPs } from '../lib/stores/burn';
  import { diagnostics } from '../lib/stores/diagnostics';
  import { rotations } from '../lib/stores/rotations';
  import { status } from '../lib/stores/status';
  import { usage } from '../lib/stores/usage';

  let backendIssue = $derived(
    Boolean(
      $status.error || $burnedIPs.error || $rotations.error || $diagnostics.error || $usage.error,
    ),
  );

  async function refreshAll(): Promise<void> {
    await Promise.all([
      status.refresh(),
      burnedIPs.refresh(),
      rotations.refresh(),
      diagnostics.refresh(),
      usage.refresh(),
    ]);
  }

  onMount(() => {
    void refreshAll();
    return defaultEventStream.connect({
      onReconnect: () => {
        void refreshAll();
      },
    });
  });
</script>

<div class="dashboard">
  <header class="dashboard-header">
    <p class="eyebrow">Local gateway</p>
    <h1>IP Rotator</h1>
    <p class="subtitle">Active egress IP, burn list, and rotation history in one place.</p>
  </header>

  {#if backendIssue}
    <p class="banner" role="alert">
      Backend unavailable. Check the API connection; retrying will happen automatically.
    </p>
  {/if}

  <main class="layout" aria-label="Dashboard">
    <StatusCard />
    <BurnTable />
    <RotationList />
    <Diagnostics />
    <Usage />
  </main>
</div>

<style>
  :global(*) {
    box-sizing: border-box;
  }

  :global(body) {
    margin: 0;
    background: #0f172a;
    color: #e2e8f0;
    font-family:
      system-ui,
      -apple-system,
      'Segoe UI',
      sans-serif;
    line-height: 1.5;
  }

  .dashboard {
    margin: 0 auto;
    max-width: 78rem;
    padding: 2rem 1.25rem 3rem;
  }

  .dashboard-header {
    margin-bottom: 1.5rem;
  }

  .eyebrow {
    color: #38bdf8;
    font-size: 0.75rem;
    font-weight: 600;
    letter-spacing: 0.12em;
    margin: 0 0 0.25rem;
    text-transform: uppercase;
  }

  h1 {
    font-size: clamp(1.5rem, 3vw, 2.25rem);
    line-height: 1.15;
    margin: 0;
  }

  .subtitle {
    color: #94a3b8;
    margin: 0.5rem 0 0;
  }

  .banner {
    background: #422006;
    border: 1px solid #a16207;
    border-radius: 0.5rem;
    color: #fde68a;
    margin: 0 0 1rem;
    padding: 0.75rem 1rem;
  }

  .layout {
    display: grid;
    gap: 1rem;
    grid-template-columns: minmax(0, 1fr);
  }

  @media (min-width: 768px) {
    .dashboard {
      padding: 2.5rem 2rem 3.5rem;
    }
  }
</style>
