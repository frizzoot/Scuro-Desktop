<script lang="ts">
  import Icon from './Icon.svelte'
  import Connections from './Connections.svelte'
  import CopyText from './CopyText.svelte'
  import { activityName, activityReason, activityState, machineName, bytes, clock, diskState, endName, forwardState, imageState, listed, peerOf, resources, stateTone, summary, tabs, memory, routeKey, sentence, vaultState, visible, type ActivityRow, type ActivityView, type Overview, type Navigate } from './desktop'

  let { data, page, initial, navigate, turned, open, checkFile, addForward, clean, build, verifyVault, picking, activity, updating, loading, openActivity, retry }: {
    activity: ActivityView, updating: boolean, loading: boolean, openActivity: (row: ActivityRow) => void, retry: () => void,
    data: Overview, page: 'Assets' | 'Network' | 'Access' | 'Host', initial: string, navigate: Navigate, turned: (tab: string) => void,
    open: (section: string, ref: string) => void, checkFile: () => void, addForward?: () => void, clean?: () => void, build?: () => void, verifyVault?: () => void, picking: boolean,
  } = $props()

  let active = $state('')
  let query = $state('')
  let status = $state('')
  let from = $state<{ ref: string, label: string }>() // the machine whose activity is shown
  let diagram = $state(false)
  const section = $derived(active || initial || tabs[page][0])
  const scope = $derived(summary(data, section === 'Machine Rules' ? 'Machines' : section))
  const watching = $derived(section === 'Network Activity')
  const table = $derived(filled(rowsFor(section, data)))
  const statuses = $derived.by(() => {
    const column = table.status
    const counts = new Map<string, number>()
    if (column !== undefined) {
      for (const row of table.rows ?? []) {
        const label = String(row[column] || 'Unknown')
        counts.set(label, (counts.get(label) ?? 0) + 1)
      }
    }
    return [...counts]
  })
  // A row keeps its reference when the search hides other rows.
  const rows = $derived.by(() => {
    const term = query.trim().toLowerCase()
    return table.rows?.map((cells, i) => ({ cells, ref: table.refs?.[i] })).filter(row =>
      (!from || lines.get(row.ref!)?.machine.ref === from.ref) &&
      (!status || (table.status !== undefined && (row.cells[table.status] || 'Unknown') === status)) &&
      (!term || [...row.cells, hostname(row)].join(' ').toLowerCase().includes(term)))
  })
  // A machine with a label also needs its hostname, because rules use it.
  const hostname = (row: { cells: (string | number)[], ref?: string }) =>
    watching ? lines.get(row.ref!)?.machine.name ?? ''
      : section === 'Machine Rules' && row.ref !== row.cells[0] ? row.ref ?? '' : ''
  // The rows of the network activity by their key, and the machines that have some.
  const lines = $derived(new Map(watching ? activity.rows.map(r => [r.key, r]) : []))
  const sources = $derived.by(() => {
    const counts = new Map<string, { ref: string, label: string, count: number }>()
    for (const { machine: m } of lines.values()) {
      const label = machineName(m) + (m.label && m.label !== m.name ? ' (' + m.name + ')' : '')
      counts.set(m.ref, { ref: m.ref, label, count: (counts.get(m.ref)?.count ?? 0) + 1 })
    }
    return [...counts.values()].sort((a, b) => a.label.localeCompare(b.label, undefined, { numeric: true }))
  })
  function reset() {
    query = status = ''
    from = undefined
  }
  // The diagram shows the rows of the table that match the search.
  const drawn = $derived.by(() => {
    if (section !== 'Routes' || !diagram) return []
    const keys = new Set(rows?.map(row => row.ref))
    return data.inventory?.routes?.filter(r => keys.has(routeKey(r))) ?? []
  })
  const incomplete = $derived(resources.some(r => r.name === section && !listed(data, r.name)))

  // The last column is for details that most rows do not have. Without any, it
  // is an empty column.
  function filled(t: Table): Table {
    const last = t.columns.length - 1
    if (!t.rows?.length || t.status === last || t.rows.some(row => row[last] !== '' && row[last] != null)) return t
    return { ...t, columns: t.columns.slice(0, last), rows: t.rows.map(row => row.slice(0, last)) }
  }

  // A column of numbers lines up at the right.
  const numbers = new Set(['Port', 'Guest Port', 'Connections', 'Release', 'Size', 'Capacity', 'Internet Rules', 'Routes', 'Count'])
  type Table = { columns: string[], rows?: (string | number)[][], status?: number, note?: string, refs?: string[] }
  function rowsFor(name: string, d: Overview): Table {
    const r = d.inventory
    switch (name) {
      case 'Routes': return {
        columns: ['From', 'To', 'Port', 'Status', 'Details'], status: 3,
        rows: r?.routes?.map(x => [x.from, x.to, x.port, x.status, x.note]),
        refs: r?.routes?.map(routeKey),
        note: 'Allowed means that both policies allow the connection and both machines are running. Scuro has not tested the connection. Select a route to see its details.',
      }
      case 'Network Activity': return {
        columns: ['Site', 'Machine', 'Result', 'Reason', 'Count', 'Last Seen'], status: 2,
        rows: activity.rows.map(x => [x.dest, x.name, activityState(x), x.tone === 'ok' ? '' : activityReason(x), x.count.toLocaleString(), clock(x.last)]),
        refs: activity.rows.map(x => x.key),
        note: 'The sites that the running and paused machines of this account tried to reach. Select a row to open its machine and to review a rule. The list of a machine is empty after each start.',
      }
      case 'Host Access': return {
        columns: ['Machine', 'Type', 'Target', 'Firewall', 'Covered By'], status: 3,
        rows: r?.host_access?.map(x => [x.vm, x.kind, x.target, x.open == null ? 'Unknown' : x.open ? 'Open' : 'Closed', x.covered_by?.join(', ') ?? '']),
      }
      case 'Forwards': return {
        columns: ['Machine', 'Guest Port', 'Host Listener', 'State'], status: 3,
        rows: r?.forwards?.map(x => [x.vm, x.port, x.listen, forwardState(x)]),
        refs: r?.forwards?.map(x => x.ref),
        note: 'Select a forward to stop it, or to check whether it needs a key. A forward requires a running machine whose policy allows this host to connect to a port other than 22.',
      }
      case 'Peers': return {
        columns: ['Host', 'Address', 'Connections', 'Paired'],
        rows: r?.peers?.map(x => [x.name, x.address || 'None', listed(d, 'Routes') ? r.routes!.filter(route => peerOf(route) === x.name).length : '—', x.paired ? new Date(x.paired * 1000).toLocaleDateString() : 'Unknown']),
        refs: r?.peers?.map(x => x.ref),
        note: r?.peers?.length ? 'A paired host is trusted until you remove it. Select a host to display its connections or to test whether it responds. Peers are experimental.'
          : 'Peers are other Scuro hosts whose machines can connect to machines here. They are experimental. Pair a host in a terminal with scuro peer.',
      }
      case 'Images': return {
        columns: ['Image', 'Tier', 'Release', 'Size', 'Status', 'Details'], status: 4,
        rows: r?.images?.map(x => [x.name, sentence(x.tier) + (x.programs ? ', ' + x.programs : ''), x.release || '—', x.stored_bytes ? bytes(x.stored_bytes) : '—', imageState(x), x.error]),
        refs: r?.images?.map(x => x.ref),
        note: 'Select an image to display its details or to delete it.',
      }
      case 'Guest Kernels': return {
        columns: ['Kind', 'Version', 'Release', 'Problem'],
        rows: r?.kernels?.map(x => [sentence(x.kind), x.version, x.release || '—', x.error]),
      }
      case 'Vaults': return {
        columns: ['Vault', 'Capacity', 'Mode', 'State', 'Details'], status: 3,
        rows: r?.vaults?.map(x => [x.name, memory(x.mib), sentence(x.mode), vaultState(x), x.error]),
        refs: r?.vaults?.map(x => x.ref),
        note: 'A vault is kept when its machine is removed. Select a vault to display its details or to delete it.',
      }
      case 'Disks': return {
        columns: ['Disk', 'Image', 'Size', 'State'], status: 3,
        rows: r?.disks?.map(x => [x.name, x.image, x.bytes ? bytes(x.bytes) : '—', diskState(x)]),
        refs: r?.disks?.map(x => x.ref),
        note: 'Select a disk to display its details or to delete it.',
      }
      case 'Machine Rules': return {
        columns: ['Machine', 'Internet Rules', 'Routes', 'Host Ports'],
        rows: d.machines?.map(m => [m.label || m.name, m.spec?.egress ?? '—', m.spec?.routes ?? '—', m.host_ports?.join(', ') || '—']),
        refs: d.machines?.map(m => m.name),
        note: 'Select a machine to display its rules. A dash means no value was reported.',
      }
      case 'Policies': return {
        columns: ['Policy', 'Validation', 'Details'], status: 1,
        rows: r?.policies?.map(x => [x.name, x.valid == null ? 'Unknown' : x.valid ? 'Valid' : 'Invalid', x.problems?.join(' · ') ?? '']),
        refs: r?.policies?.map(x => x.ref),
        note: 'Select a policy to review its rules and compare it with a machine.',
      }
      case 'GPUs': return {
        columns: ['Address', 'Device ID', 'Driver', 'State'],
        rows: r?.gpus?.map(x => [x.addr, x.id, x.driver, sentence(x.state)]),
        note: 'Machines can use only NVIDIA GPUs of the Turing generation (GTX 16, RTX 20) or newer. A machine without a GPU runs on any host.',
      }
      default: return { columns: [] }
    }
  }
</script>

<div class="title">
  <h1 data-section={watching ? 'rows' : undefined}>{page}</h1>
  {#if watching}<button aria-disabled={updating} onclick={() => { if (!updating) retry() }}><Icon name="Refresh" size={16}/>{updating ? 'Reading…' : 'Refresh'}</button>{/if}
  {#if section === 'Policies' && data.version}<button disabled={picking} onclick={checkFile}><Icon name="Policies" size={16}/>Check Policy File</button>{/if}
  {#if section === 'Images' && build}<button class="primary" onclick={build}><Icon name="Add" size={16}/>Build Image</button>{/if}
  {#if section === 'Images' && clean}<button data-action="remove" onclick={clean}><Icon name="Remove" size={16}/>Delete Unusable Images</button>{/if}
  {#if section === 'Vaults' && verifyVault}<button data-focus="verify vault" onclick={verifyVault}>Verify Backup</button>{/if}
  {#if section === 'Forwards' && rows}<button aria-disabled={!addForward} title={addForward ? undefined : 'No running machine opens a port other than 22 to this host.'} onclick={() => addForward?.()}><Icon name="Forwards" size={16}/>Add Forward</button>{/if}
</div>
<div class="tabs">
  {#each tabs[page] as tab (tab)}
    <button aria-pressed={section === tab} onclick={() => {
      if (page === 'Host') navigate('Host', tab)
      else { active = tab; reset(); turned(tab) }
    }}>{resources.find(r => r.name === tab)?.label ?? tab}</button>
  {/each}
</div>

{#if watching && activity.state !== 'ok'}
  {#if activity.state === 'reading'}<p class="empty" role="status" aria-busy="true">Reading activity…</p>
  {:else}<div class="notice"><h2>{activity.state === 'none' ? 'No running or paused machines of this account' : 'Network Activity unavailable'}</h2>
    <p>{activity.text || 'Scuro records network activity while a machine runs.'}</p></div>{/if}
{:else if !rows}
  <div class="notice"><h2>{section} unavailable</h2><p>{scope?.problem || data.inventoryError || data.machineError || 'Scuro did not return this list.'}</p></div>
{:else}
  {#if incomplete}
    <div class="notice warning">Incomplete list. {scope?.problem || 'Scuro could not confirm the total.'}</div>
  {/if}
  {#if watching && activity.problems.length}
    <div class="notice warning">Incomplete list. {#each activity.problems as p}<p>{p.name}: {p.text}</p>{/each}</div>
  {/if}
  <div class="filters">
    <div class="search"><Icon name="Search"/><input type="search" placeholder={'Search ' + section.replace(/\b[A-Z][a-z]+/g, word => word.toLowerCase())} aria-label={'Search ' + section} bind:value={query}></div>
    {#if statuses.length || status}
      <select aria-label="Filter by Status" bind:value={status}>
        <option value="">All Statuses</option>
        {#each statuses as [label, count]}<option value={label}>{label} ({count})</option>{/each}
        {#if status && !statuses.some(([name]) => name === status)}<option value={status}>{status} (0)</option>{/if}
      </select>
    {/if}
    {#if watching && (sources.length > 1 || from)}
      <select aria-label="Filter by Machine" bind:value={() => from?.ref ?? '', ref => { from = sources.find(s => s.ref === ref) }}>
        <option value="">All Machines</option>
        {#each sources as s (s.ref)}<option value={s.ref}>{s.label} ({s.count})</option>{/each}
        {#if from && !sources.some(s => s.ref === from!.ref)}<option value={from.ref}>{from.label} (0)</option>{/if}
      </select>
    {/if}
    {#if watching && (from || status || query)}<button onclick={reset}>Reset Filters</button>{/if}
    <small class="value">{rows.length} {incomplete ? 'shown' : 'of ' + table.rows?.length}</small>
    {#if visible(scope?.scope)}<small class="value">{visible(scope?.scope)}</small>{/if}
    {#if section === 'Routes' && table.rows?.length}<button aria-pressed={diagram} onclick={() => diagram = !diagram}><Icon name="Network" size={16}/>{diagram ? 'Hide Diagram' : 'Show Diagram'}</button>{/if}
  </div>
  {#if drawn.length}<Connections routes={drawn} open={key => open('Routes', key)} />{/if}
  <div class="panel table-scroll">
    <table class={{ watched: watching }}>
      <thead><tr>{#each table.columns as col}<th class={{ number: numbers.has(col) }}>{col}</th>{/each}{#if table.refs}<th><span class="sr">Open</span></th>{/if}</tr></thead>
      <tbody>
        {#each rows as row, i (watching ? row.ref : i)}
          <tr>
            {#each row.cells as value, index}
              <td class={{ number: numbers.has(table.columns[index]), fixed: index === table.status || (index > 0 && String(value).length <= (watching && index !== 3 ? 24 : 10)) }}>
                {#if index === table.status}
                  <span class={'state ' + stateTone(value)}>{value || 'Unknown'}</span>
                {:else if section === 'Routes' && index === 0}
                  <div class="route"><button class="name" data-focus={'rows ' + row.ref} onclick={() => open(section, row.ref!)}>{endName(String(value)) || '—'}<span class="sr"> to {row.cells[1]} on port {row.cells[2]}</span></button><Icon name="Arrow" size={16}/></div>
                {:else if row.ref && index === 0}
                  {#if watching}
                    <button class="name" data-focus={'rows ' + row.ref} aria-disabled={updating} aria-label={activityName(lines.get(row.ref)!)} onclick={() => { if (!updating) openActivity(lines.get(row.ref!)!) }}>{value}</button>
                  {:else}
                  <button class="name" data-focus={'rows ' + row.ref} onclick={() => open(section, row.ref!)}>{value || 'Unnamed'}</button>
                  {/if}
                  {#if hostname(row) && !watching}<small class="value">{hostname(row)}</small>{/if}
                {:else if section === 'Forwards' && index === 2 && value}
                  <CopyText text={String(value)} />
                {:else}
                  {value === '' ? '—' : value}
                {/if}
              </td>
            {/each}
            {#if table.refs}<td class="more"><Icon name="Next" size={14}/></td>{/if}
          </tr>
        {:else}
          <tr><td colspan={table.columns.length + (table.refs ? 1 : 0)}>
            {watching && !activity.rows.length ? 'No recorded activity to show.' : status || from ? 'No entries match these filters.' : query ? 'No results match the search.' : incomplete ? 'No entries were returned.' : 'No entries in this view.'}
          </td></tr>
        {/each}
      </tbody>
    </table>
  </div>
  {#if table.note}<p class="footnote">{table.note}</p>{/if}
{/if}
