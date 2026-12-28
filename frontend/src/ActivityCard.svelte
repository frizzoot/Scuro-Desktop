<script lang="ts">
  import Icon from './Icon.svelte'
  import { activityName, activityReason, clock, machineName, plural, type ActivityRow, type ActivityView, type Navigate } from './desktop'

  // The latest refusals of all machines on Home, only for information. A row
  // opens its machine, which reads its own list.
  let { view, updating, navigate, open, retry }: {
    view: ActivityView, updating: boolean, navigate: Navigate, open: (row: ActivityRow) => void, retry: () => void,
  } = $props()
  const bad = $derived(view.rows.filter(r => r.tone !== 'ok'))
  const good = $derived(view.rows.length - bad.length)
</script>

{#if view.state !== 'none' && view.state !== 'unsupported'}
  <section class="panel outside" aria-busy={updating}>
    <div class="panel-heading">
      <h2 data-section="activity">Network Activity</h2>
      <small class="value" role="status">
        {#if view.state === 'reading'}Reading activity…
        {:else if view.state === 'failed'}Unavailable
        {:else}
          {#if bad.length}{plural(bad.length, 'refused or failed row')} · {plural(good, 'opened row')}
          {:else if good}{plural(good, 'opened row')} · No refusals or failures shown
          {:else}No recorded activity to show{/if}
          {#if updating}· Updating…{/if}
        {/if}
      </small>
      {#if view.state === 'ok' && view.problems.length}<small class="warning">Incomplete · {plural(view.problems.length, 'machine')} unreadable</small>{/if}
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
