<script lang="ts">
  import Icon from './Icon.svelte'
  import Controls from './Controls.svelte'
  import Allocation from './Allocation.svelte'
  import ActivityCard from './ActivityCard.svelte'
  import MachineTable from './MachineTable.svelte'
  import Projects from './Projects.svelte'
  import type { Anchor } from './Menu.svelte'
  import { byAttention, endName, matchesMachine, listed, routeKey, stateTone, summary, type ActivityRow, type ActivityView, type Route, type ControlAction, type Machine, type Overview, type Navigate, type Project } from './desktop'
  import { normalizeHomeOrder, type CollapsibleSection, type HideableHomeSection, type HomeSection, type SectionFlags } from './preferences'
  import { shown, spoken } from './keys'

  let { data, navigate, inspect, menu, openRoute, limit, openProject, create, newProject, retry, chooseHost, busy, control, activity, updating, loading, openActivity, collapsed, hidden, order, toggleSection }: {
    activity: ActivityView, updating: boolean, loading: boolean, openActivity: (row: ActivityRow) => void,
    busy: boolean, control: (action: ControlAction) => void,
    limit: number, openRoute: (r: Route) => void, menu: (m: Machine, at: Anchor, row: HTMLElement) => void,
    data: Overview, navigate: Navigate, inspect: (m: Machine) => void, openProject: (p: Project) => void, create: () => void, newProject: () => void, retry: () => void, chooseHost?: () => void,
    collapsed: SectionFlags<CollapsibleSection>, hidden: SectionFlags<HideableHomeSection>, order: readonly HomeSection[], toggleSection: (id: CollapsibleSection) => void,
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
  const machinesCollapsed = $derived(Boolean(collapsed.machines))
  const routesCollapsed = $derived(Boolean(collapsed.routes))
  const anyHidden = $derived(Boolean(hidden.projects || hidden.routes || hidden.activity))
  type NarrowSection = 'routes' | 'activity'
  type HomeSlot = { kind: 'single', id: HomeSection } | { kind: 'pair', items: readonly [NarrowSection, NarrowSection] }
  const isNarrow = (id: HomeSection): id is NarrowSection => id === 'routes' || id === 'activity'
  const slots = $derived.by((): HomeSlot[] => {
    const shown = normalizeHomeOrder(order).filter(id => id === 'machines' || !hidden[id])
    const out: HomeSlot[] = []
    for (let i = 0; i < shown.length; i++) {
      const first = shown[i], second = shown[i + 1]
      if (isNarrow(first) && second && isNarrow(second)) {
        out.push({ kind: 'pair', items: [first, second] })
        i++
      } else {
        out.push({ kind: 'single', id: first })
      }
    }
    return out
  })
  function toggleMachines() {
    if (!machinesCollapsed) query = ''
    toggleSection('machines')
  }
</script>

<div class="title">
  <h1>Home</h1>
  {#if !data.machineError}
    <div class="totals" role="group" aria-label="Machine counts">
      <span><b>{machines.length}</b> {machines.length === 1 ? 'machine' : 'machines'}</span>
      {#each groups as group}
        <span class={group.count ? group.state : ''}><b>{group.count}</b> {group.state}</span>
      {/each}
    </div>
  {/if}
  {#if data.version}<button class="primary" title={`New Machine (${shown('N')})`} aria-keyshortcuts={spoken('N')} onclick={create}><Icon name="Add" size={16}/>New Machine</button>{/if}
</div>
<!-- Scuro reads the controls by themselves, so they stay when the machine list fails. -->
<Controls {data} part="banner" {busy} {loading} ask={control} {retry} />
{#if !data.doctor && data.machineError && data.machineError === data.hostError}
  <div class="notice"><h2>Scuro unavailable</h2><p>{data.machineError}</p>
    <div class="actions">
      <button onclick={retry}>Retry</button>
      {#if chooseHost}<button onclick={chooseHost}>Change Host</button>{/if}
    </div>
  </div>
{:else}
{#snippet renderSection(id: HomeSection)}
  {#if id === 'machines'}
    {#if data.machineError}
      <div class="notice error" role="alert"><strong>Machine list unavailable</strong><p>{data.machineError}</p></div>
    {:else}
      <section class={['panel', 'fleet', { collapsed: machinesCollapsed }]}>
        <div class="panel-heading">
          <h2 data-section="machines">Machines</h2>
          {#if machines.length}
            <small class="value">{query.trim() ? visible.length : Math.min(limit, machines.length)} of {machines.length}</small>
            {#if !machinesCollapsed}
              <div class="search"><Icon name="Search" size={15}/><input type="search" placeholder="Search by name or image" aria-label="Search Machines" bind:value={query}></div>
            {/if}
          {/if}
          <button class="text-button" onclick={() => navigate('Machines')}>View All Machines <Icon name="Arrow" size={14}/></button>
          <button type="button" class="section-toggle" aria-expanded={!machinesCollapsed} aria-controls="home-machines-body"
            aria-label={(machinesCollapsed ? 'Expand ' : 'Collapse ') + 'Machines'} title={(machinesCollapsed ? 'Expand ' : 'Collapse ') + 'Machines'} onclick={toggleMachines}>
            <Icon name={machinesCollapsed ? 'Next' : 'Down'} size={14}/>
          </button>
        </div>
        <div id="home-machines-body" hidden={machinesCollapsed}>
          {#if machines.length}
            <MachineTable rows={visible} {inspect} {menu} limit={query.trim() ? undefined : limit} overview/>
          {:else}
            <div class="empty"><strong>No machines on this host</strong>
              {#if data.doctor?.ok}
                <p>Create a Debian machine with the Scuro defaults. You can review it before anything is saved.</p>
              {:else}
                <button class="text-button" onclick={() => navigate('Host')}>Review Host Checks <Icon name="Arrow"/></button>
              {/if}
            </div>
          {/if}
        </div>
        {#if machines.length}
          <div class="strip"><Allocation {data} /><Controls {data} part="quick" {busy} {loading} ask={control} {retry} /></div>
        {/if}
      </section>
    {/if}
  {:else if id === 'projects'}
    <Projects {data} open={openProject} create={newProject} collapsed={Boolean(collapsed.projects)} toggle={() => toggleSection('projects')} />
  {:else if id === 'routes'}
    {#if routes}
      <section class={['panel', { collapsed: routesCollapsed }]}>
        <div class="panel-heading">
          <h2 data-section="routes">Connections</h2>
          <small class="value">{listed(data, 'Routes') ? connections.length + ' of ' + routes.length : 'Incomplete list'}</small>
          <button class="text-button" onclick={() => navigate('Network', 'Routes')}>View All Routes <Icon name="Arrow" size={14}/></button>
          <button type="button" class="section-toggle" aria-expanded={!routesCollapsed} aria-controls="home-routes-body"
            aria-label={(routesCollapsed ? 'Expand ' : 'Collapse ') + 'Connections'} title={(routesCollapsed ? 'Expand ' : 'Collapse ') + 'Connections'} onclick={() => toggleSection('routes')}>
            <Icon name={routesCollapsed ? 'Next' : 'Down'} size={14}/>
          </button>
        </div>
        <div id="home-routes-body" hidden={routesCollapsed}>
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
        </div>
      </section>
    {:else if data.inventory}
      <section class="panel">
        <div class="panel-heading"><h2>Connections</h2></div>
        <div class="notice warning"><strong>Routes unavailable</strong><p>{summary(data, 'Routes')?.problem || 'Scuro did not return this list.'}</p></div>
      </section>
    {/if}
  {:else}
    <ActivityCard view={activity} {updating} {navigate} open={openActivity} {retry} collapsed={Boolean(collapsed.activity)} toggle={() => toggleSection('activity')} />
  {/if}
{/snippet}

  <div class="stack overview">
    {#each slots as slot (slot.kind === 'pair' ? slot.items.join('-') : slot.id)}
      {#if slot.kind === 'pair'}
        <!-- Side by side only where both fit. -->
        <div class="both"><div class="pair">
          {#each slot.items as id (id)}{@render renderSection(id)}{/each}
        </div></div>
      {:else}
        {@render renderSection(slot.id)}
      {/if}
    {/each}
    {#if anyHidden}
      <p class="home-customize">Some Home panels are hidden. <button class="text-button" onclick={() => navigate('Settings', 'Home Panels')}>Customize Home</button></p>
    {/if}
  </div>
{/if}
