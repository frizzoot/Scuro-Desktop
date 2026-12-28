<script lang="ts">
  import Icon from './Icon.svelte'
  import { activityName, activityReason, activityState, clock, machineName, plural, type ActivityRow, type ActivityView, type Navigate } from './desktop'

  // The latest blocked and failed sites of all machines on Home, only for information. A row
  // opens its machine, which reads its own list.
  let { view, updating, navigate, open, retry }: {
    view: ActivityView, updating: boolean, navigate: Navigate, open: (row: ActivityRow) => void, retry: () => void,
  } = $props()
  const bad = $derived(view.rows.filter(r => r.tone !== 'ok'))
  const counts = $derived(['Blocked', 'Failed', 'Allowed'].map(name => [view.rows.filter(r => activityState(r) === name).length, name] as const).filter(([n]) => n))
</script>

{#if view.state !== 'none' && view.state !== 'unsupported'}
  <section class="panel outside" aria-busy={updating}>
    <div class="panel-heading">
      <h2 data-section="activity">Network Activity</h2>
      <small class="value" role="status">
        {#if view.state === 'reading'}Reading activity…
        {:else if view.state === 'failed'}Unavailable
        {:else}
          {counts.map(([n, name]) => n.toLocaleString() + ' ' + name).join(' · ') || 'No recorded activity'}
          {#if updating}· Updating…{/if}
        {/if}
      </small>
      {#if view.state === 'ok' && view.problems.length}<small class="warning">{plural(view.problems.length, 'machine')} unreadable</small>{/if}
      <button class="text-button" onclick={() => navigate('Network', 'Network Activity')}>View Network Activity <Icon name="Arrow" size={14}/></button>
    </div>
    {#if view.state === 'failed'}
      <div class="empty"><p>{view.text}</p><button class="text-button" aria-disabled={updating} onclick={() => { if (!updating) retry() }}>Refresh</button></div>
    {/if}
    {#each bad.slice(0, 3) as r (r.key)}
      <button class="outside-row" data-focus={'activity ' + r.key} aria-disabled={updating} aria-label={activityName(r)} onclick={() => { if (!updating) open(r) }}>
        <span class={['state', r.tone]}><b>{r.dest}</b></span><span>{machineName(r.machine)}</span><small>{activityReason(r)}</small><small>{clock(r.last)}</small>
        <Icon name="Next" size={14}/>
      </button>
    {/each}
  </section>
{/if}
