<script lang="ts">
  import Icon from './Icon.svelte'
  import MachineTable from './MachineTable.svelte'
  import Allocation from './Allocation.svelte'
  import Controls from './Controls.svelte'
  import { byProject } from './finder'
  import type { Anchor } from './Menu.svelte'
  import { matchesMachine, type ControlAction, type Machine, type Overview, type Navigate } from './desktop'
  import { shown, spoken } from './keys'
  let { data, navigate, inspect, menu, openProject, create, busy, loading, control, retry, grouped = $bindable() }: {
    busy: boolean, loading: boolean, control: (action: ControlAction) => void, retry: () => void,
    data: Overview, navigate: Navigate, inspect: (m: Machine) => void, menu: (m: Machine, at: Anchor, row: HTMLElement) => void,
    openProject: (ref: string) => void, create: () => void, grouped: boolean
  } = $props()
  let query = $state('')
  let filter = $state('all')
  const machines = $derived(data.machines ?? [])
  const visible = $derived(machines.filter(m =>
    (filter === 'all' || m.state === filter) &&
    matchesMachine(m, query)
  ))
  const groups = $derived(grouped && data.projects ? byProject(visible, data) : undefined)
</script>

<div class="title">
  <h1>Machines</h1>
  {#if data.version}<button class="primary" title={`New Machine (${shown('N')})`} aria-keyshortcuts={spoken('N')} onclick={create}><Icon name="Add" size={16}/>New Machine</button>{/if}
</div>
<Controls {data} part="banner" {busy} {loading} ask={control} {retry} />
{#if data.machineError}
  <div class="notice"><h2>Machine list unavailable</h2><p>{data.machineError}</p>
    <button class="text-button" onclick={() => navigate('Host')}>Review Host Checks <Icon name="Arrow"/></button>
  </div>
{:else if !machines.length}
  <div class="notice"><h2>No machines on this host</h2>
    {#if data.doctor?.ok}
      <p>Select <strong>New Machine</strong> to create a Debian machine.</p>
    {:else}
      <button class="text-button" onclick={() => navigate('Host')}>Review Host Checks <Icon name="Arrow"/></button>
    {/if}
  </div>
{:else}
  <div class="panel strip"><Allocation {data} /><Controls {data} part="quick" {busy} {loading} ask={control} {retry} /></div>
  <div class="filters">
    <div class="search"><Icon name="Search"/><input type="search" placeholder="Search by name or image" aria-label="Search Machines" bind:value={query}></div>
    <select aria-label="Filter by State" bind:value={filter}>
      <option value="all">All States</option>
      <option value="running">Running</option>
      <option value="paused">Paused</option>
      <option value="stopped">Stopped</option>
      {#if machines.some(m => m.state === 'unknown')}<option value="unknown">Unknown</option>{/if}
    </select>
    <select aria-label="Group Machines" bind:value={grouped} disabled={!data.projects} title={data.projects ? undefined : 'Projects unavailable'}>
      <option value={false}>No Groups</option>
      <option value={true}>Group by Project</option>
    </select>
    <small class="value">{visible.length} of {machines.length}</small>
  </div>
  <div class="panel"><MachineTable rows={visible} {groups} {inspect} {menu} {openProject}/></div>
  <p class="footnote">CPUs and memory are configured limits. CPU Use and Guest RAM show the latest guest report. A dash means no value was reported.</p>
{/if}
