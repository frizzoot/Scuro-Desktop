<script lang="ts">
  import Icon from './Icon.svelte'
  import { activityName, activityReason, activityState, clock, plural, type ActivityRow, type ActivityView, type Navigate } from './desktop'

  // The latest blocked and failed sites of all machines on Home, only for information. A row
  // opens its machine, which reads its own list.
  let { view, updating, navigate, open, retry, collapsed = false, toggle }: {
    view: ActivityView, updating: boolean, navigate: Navigate, open: (row: ActivityRow) => void, retry: () => void,
    collapsed?: boolean, toggle?: () => void,
  } = $props()
  const bad = $derived(view.rows.filter(r => r.tone !== 'ok'))
  const counts = $derived(['Blocked', 'Failed', 'Allowed'].map(name => [view.rows.filter(r => activityState(r) === name).length, name] as const).filter(([n]) => n))
</script>

{#if view.state !== 'none' && view.state !== 'unsupported'}
  <section class={['panel', 'outside', { collapsed: collapsed && view.state !== 'failed' }]} aria-busy={updating}>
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
      {#if toggle}
        <button type="button" class="section-toggle" aria-expanded={!collapsed} aria-controls="home-activity-body"
          aria-label={(collapsed ? 'Expand ' : 'Collapse ') + 'Network Activity'} title={(collapsed ? 'Expand ' : 'Collapse ') + 'Network Activity'} onclick={toggle}>
          <Icon name={collapsed ? 'Next' : 'Down'} size={14}/>
        </button>
      {/if}
    </div>
    {#if view.state === 'failed'}
      <div class="notice warning"><p>{view.text}</p><div class="actions"><button disabled={updating} onclick={() => { if (!updating) retry() }}>Retry</button></div></div>
    {/if}
    <div id="home-activity-body" hidden={collapsed}>
      {#each bad.slice(0, 3) as r (r.key)}
        <button class="outside-row" data-focus={'activity ' + r.key} aria-disabled={updating} aria-label={activityName(r)} onclick={() => { if (!updating) open(r) }}>
          <span class={['state', r.tone]}><b>{r.dest}</b></span><span>{r.name}</span><small>{activityReason(r)}</small><small>{clock(r.last)}</small>
          <Icon name="Next" size={14}/>
        </button>
      {/each}
    </div>
  </section>
{/if}
