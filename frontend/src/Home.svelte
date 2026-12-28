<script lang="ts">
  import Icon from './Icon.svelte'
  import Controls from './Controls.svelte'
  import Allocation from './Allocation.svelte'
  import ActivityCard from './ActivityCard.svelte'
  import MachineTable from './MachineTable.svelte'
  import Projects from './Projects.svelte'
  import type { Anchor } from './Menu.svelte'
  import { byAttention, endName, matchesMachine, listed, routeKey, stateTone, summary, type ActivityRow, type ActivityView, type Route, type ControlAction, type Machine, type Overview, type Navigate, type Project } from './desktop'

  let { data, navigate, inspect, menu, openRoute, limit, openProject, create, newProject, retry, chooseHost, busy, control, activity, updating, loading, openActivity }: {
    activity: ActivityView, updating: boolean, loading: boolean, openActivity: (row: ActivityRow) => void,
    busy: boolean, control: (action: ControlAction) => void,
    limit: number, openRoute: (r: Route) => void, menu: (m: Machine, at: Anchor, row: HTMLElement) => void,
    data: Overview, navigate: Navigate, inspect: (m: Machine) => void, openProject: (p: Project) => void, create: () => void, newProject: () => void, retry: () => void, chooseHost?: () => void
  } = $props()
  const machines = $derived(data.machines ?? [])
  let query = $state('')
  const visible = $derived(query.trim() ? machines.filter(m => matchesMachine(m, query)) : machines)
  const states = ['running', 'paused', 'stopped', 'unknown'] as const
  const groups = $derived(states.map(state => ({
    state, count: machines.filter(m => m.state === state).length
  })).filter(g => g.state !== 'unknown' || g.count))
  const routes = $derived(data.inventory?.routes)
  const connections = $derived(byAttention(routes ?? []).slice(0, 3))
</script>

<div class="title">
  <h1>Overview</h1>
  {#if !data.machineError}
    <div class="totals" role="group" aria-label="Machine counts">
      <span><b>{machines.length}</b> {machines.length === 1 ? 'machine' : 'machines'}</span>
      {#each groups as group}
        <span class={group.count ? group.state : ''}><b>{group.count}</b> {group.state}</span>
      {/each}
    </div>
  {/if}
  {#if data.version}<button class="primary" title="New Machine (Ctrl+N)" aria-keyshortcuts="Control+N" onclick={create}><Icon name="Add" size={16}/>New Machine</button>{/if}
</div>
<!-- Scuro reads the controls by themselves, so they stay when the machine list fails. -->
<Controls {data} part="banner" {busy} {loading} ask={control} {retry} />
{#if !data.doctor && data.machineError && data.machineError === data.hostError}
  <div class="notice"><h2>Scuro unavailable</h2><p>{data.machineError}</p>
    <div class="actions">
      <button onclick={retry}>Retry</button>
      {#if data.selectable && chooseHost}<button onclick={chooseHost}>Change Host</button>{/if}
    </div>
  </div>
{:else}
  <div class="stack overview">
    {#if data.machineError}
      <section class="panel"><div class="empty"><strong>Machine list unavailable</strong><p>{data.machineError}</p></div></section>
    {:else}
      <section class="panel fleet">
        <div class="panel-heading">
          <h2 data-section="machines">Machines</h2>
          {#if machines.length}
            <small class="value">{query.trim() ? visible.length : Math.min(limit, machines.length)} of {machines.length}</small>
            <div class="search"><Icon name="Search" size={15}/><input type="search" placeholder="Search by name or image" aria-label="Search Machines" bind:value={query}></div>
          {/if}
          <button class="text-button" onclick={() => navigate('Machines')}>View All Machines <Icon name="Arrow" size={14}/></button>
        </div>
        {#if machines.length}
          <MachineTable rows={visible} {inspect} {menu} limit={query.trim() ? undefined : limit} overview/>
          <div class="strip"><Allocation {data} /><Controls {data} part="quick" {busy} {loading} ask={control} {retry} /></div>
        {:else}
          <div class="empty"><strong>No machines on this host</strong>
            {#if data.doctor?.ok}
              <p>Create a Debian machine with the Scuro defaults. You can review it before anything is saved.</p>
            {:else}
              <button class="text-button" onclick={() => navigate('Host')}>Review Host Checks <Icon name="Arrow"/></button>
            {/if}
          </div>
        {/if}
      </section>
    {/if}
    <Projects {data} open={openProject} create={newProject} />
    <!-- Side by side only where both fit. -->
    <div class="both"><div class="pair">
    {#if routes}
      <section class="panel">
        <div class="panel-heading">
          <h2 data-section="routes">Connections</h2>
          <small class="value">{listed(data, 'Routes') ? connections.length + ' of ' + routes.length : 'Incomplete list'}</small>
          <button class="text-button" onclick={() => navigate('Network', 'Routes')}>View All Routes <Icon name="Arrow" size={14}/></button>
        </div>
        {#each connections as route}
          <button class="route-link" data-focus={'routes ' + routeKey(route)} onclick={() => openRoute(route)}>
            <span>{endName(route.from)}</span><Icon name="Arrow" size={14}/>
            <span>{endName(route.to)}<code>:{route.port}</code></span>
            <span class={'state ' + stateTone(route.status)}>{route.status || 'Unknown'}</span>
            <Icon name="Next" size={14}/>
          </button>
        {:else}
          <p class="empty">{listed(data, 'Routes') ? 'No routes on this host.' : 'No routes were returned.'}</p>
        {/each}
        {#if connections.length}<p class="route-note">Route status comes from Scuro. Connectivity has not been tested.</p>{/if}
      </section>
    {:else if data.inventory}
      <section class="panel">
        <div class="panel-heading"><h2>Connections</h2></div>
        <div class="empty"><strong>Routes unavailable</strong><p>{summary(data, 'Routes')?.problem || 'Scuro did not return this list.'}</p></div>
      </section>
    {/if}
    <ActivityCard view={activity} {updating} {navigate} open={openActivity} {retry} />
    </div></div>
  </div>
{/if}
