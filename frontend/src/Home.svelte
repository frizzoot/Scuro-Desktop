<script lang="ts">
  import Icon from './Icon.svelte'
  import Controls from './Controls.svelte'
  import MachineTable from './MachineTable.svelte'
  import Projects from './Projects.svelte'
  import type { Anchor } from './Menu.svelte'
  import { activityReason, allRows, byAttention, clock, endName, matchesMachine, memory, listed, routeKey, stateTone, summary, type AllActivity, type Route, type ControlAction, type Machine, type Overview, type Navigate, type Project } from './desktop'

  let { data, navigate, inspect, menu, openRoute, limit, openProject, create, newProject, retry, chooseHost, busy, control, network }: {
    network?: AllActivity,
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
  const active = $derived(machines.filter(m => m.state === 'running' || m.state === 'paused'))
  // A partial sum would understate the configured limits.
  function total(field: 'vcpus' | 'memory_mib') {
    if (machines.some(m => m.state === 'unknown') || active.some(m => !m.spec?.[field])) return undefined
    return active.reduce((sum, m) => sum + m.spec![field], 0)
  }
  // With a limit, Scuro's own sums count: they are what it compares.
  const limits = $derived(data.inventory?.limits)
  const cpus = $derived(limits?.vcpu_limit ? `${limits.vcpus_allocated} of ${limits.vcpu_limit}` : total('vcpus') ?? '—')
  const ram = $derived.by(() => {
    const size = (mib?: number) => mib === 0 ? '0 MiB' : memory(mib)
    return limits?.memory_mib_limit ? `${size(limits.memory_mib_allocated)} of ${size(limits.memory_mib_limit)}` : size(total('memory_mib'))
  })
  // Nothing to show for a host without machines and holds, if Scuro could look.
  const held = $derived.by(() => {
    const c = data.controls
    return c && (c.list?.length || c.problem || c.blocked || c.network || c.machines || c.releasing || c.host_network || c.host_machines) ? c : undefined
  })
  const routes = $derived(data.inventory?.routes)
  const seen = $derived(allRows(data, network))
  const refusals = $derived(seen.filter(r => r.tone !== 'ok'))
  const connections = $derived(byAttention(routes ?? []).slice(0, 3))
</script>

<!-- Scuro reads the controls by themselves, so they stay when the machine list fails. -->
{#snippet holds()}
  {#if held}<Controls controls={held} {busy} ask={control} />{/if}
{/snippet}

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
{#if !data.doctor && data.machineError && data.machineError === data.hostError}
  <div class="notice"><h2>Scuro unavailable</h2><p>{data.machineError}</p>
    <div class="actions">
      <button onclick={retry}>Retry</button>
      {#if data.selectable && chooseHost}<button onclick={chooseHost}>Change Host</button>{/if}
    </div>
  </div>
  {#if held}<section class="panel">{@render holds()}</section>{/if}
{:else}
  <div class="stack overview">
    {#if data.machineError}
      <section class="panel"><div class="empty"><strong>Machine list unavailable</strong><p>{data.machineError}</p></div>{@render holds()}</section>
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
          <div class="allocation">
            <Icon name="Chip" size={16}/>
            <span>Running and paused</span>
            <strong>{cpus} vCPUs</strong>
            <strong>{ram} RAM</strong>
            {#if limits?.vcpu_limit || limits?.memory_mib_limit}<small>The administrator of this host limits all machines together.</small>{/if}
          </div>
        {:else}
          <div class="empty"><strong>No machines on this host</strong>
            {#if data.doctor?.ok}
              <p>Create a Debian machine with the Scuro defaults. You can review it before anything is saved.</p>
            {:else}
              <button class="text-button" onclick={() => navigate('Host')}>Review Host Checks <Icon name="Arrow"/></button>
            {/if}
          </div>
        {/if}
        {@render holds()}
      </section>
    {/if}
    <Projects {data} open={openProject} create={newProject} />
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
    {#if network?.machines?.length && !network.missing}
      <section class="panel outside">
        <div class="panel-heading">
          <h2 data-section="activity">Network Activity</h2>
          <small class="value">{refusals.length} refused or failed, {seen.length - refusals.length} opened</small>
          <button class="text-button" onclick={() => navigate('Network', 'Network Activity')}>View Network Activity <Icon name="Arrow" size={14}/></button>
        </div>
        <ul>
          {#each refusals.slice(0, 3) as r}
            <li><span class={['state', r.tone]}><b>{r.dest}</b></span><span>{r.machine.label || r.machine.name}</span><small>{activityReason(r)}</small><small>{clock(r.last)}</small></li>
          {:else}
            <li class="none">{network.machines.some(m => m.problem) ? 'Scuro could not read every machine.' : 'Nothing was refused since the machines started.'}</li>
          {/each}
        </ul>
      </section>
    {/if}
  </div>
{/if}
