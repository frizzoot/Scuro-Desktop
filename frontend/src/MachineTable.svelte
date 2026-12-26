<script lang="ts">
  import { tick } from 'svelte'
  import Icon from './Icon.svelte'
  import { memory, projectTone, sentence, type Machine, type Project } from './desktop'
  import type { Anchor } from './Menu.svelte'
  import type { Group } from './finder'

  let { rows, groups, inspect, menu, openProject, limit, overview = false }: {
    rows: Machine[], groups?: Group[], inspect: (m: Machine) => void, menu: (m: Machine, at: Anchor, row: HTMLElement) => void,
    openProject?: (ref: string) => void, limit?: number, overview?: boolean
  } = $props()
  const columns = ['Name', 'State', 'Image', 'Guest Health', 'CPUs', 'Memory', 'CPU Use', 'Guest RAM'] as const
  type Column = typeof columns[number]
  const numbers = new Set<Column>(['CPUs', 'Memory', 'CPU Use', 'Guest RAM'])
  const short: Partial<Record<Column, string>> = { 'Guest Health': 'Health', 'CPU Use': 'CPU %', 'Guest RAM': 'RAM %' }
  let sortBy = $state<Column>()
  let direction = $state(1)
  function sort(column: Column) {
    direction = sortBy === column ? -direction : 1
    sortBy = column
  }

  // Reported guest usage and configured limits are independent.
  function ram(m: Machine) {
    const stats = m.stats
    if (stats && stats.mem_total_mib > 0 && stats.mem_used_mib >= 0) {
      return Math.round(100 * stats.mem_used_mib / stats.mem_total_mib)
    }
  }
  const cpu = (m: Machine) => m.stats && m.stats.cpu_percent >= 0 ? m.stats.cpu_percent : undefined
  function value(m: Machine, column: Column) {
    switch (column) {
      case 'Name': return m.label || m.name
      case 'State': return m.state
      case 'Image': return m.image || undefined
      case 'Guest Health': return m.health || undefined
      case 'CPUs': return m.spec?.vcpus
      case 'Memory': return m.spec?.memory_mib
      case 'CPU Use': return cpu(m)
      case 'Guest RAM': return ram(m)
    }
  }
  const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' })
  function compare(a: Machine, b: Machine) {
    if (!sortBy) return 0
    const x = value(a, sortBy), y = value(b, sortBy)
    if (x == null || y == null) return Number(x == null) - Number(y == null)
    return direction * collator.compare(String(x), String(y))
  }
  // A read can list a hostname more than once, so the key also has a number.
  function lines(list: Machine[]) {
    const seen = new Map<string, number>()
    return (sortBy ? [...list].sort(compare) : list).slice(0, limit).map(m => {
      const n = seen.get(m.name) ?? 0
      seen.set(m.name, n + 1)
      return { m, key: m.name + ' ' + n }
    })
  }
  const parts = $derived((groups ?? [{ key: '', label: '', status: '', rows }]).map(g => ({ ...g, lines: lines(g.rows) })))

  // The focus stays on its machine when a read or a sort moves the row.
  let box: HTMLElement
  $effect.pre(() => {
    void parts
    const held = document.activeElement
    if (!(held instanceof HTMLElement) || !box?.contains(held)) return
    void tick().then(() => {
      if (held.isConnected && document.activeElement === document.body) held.focus({ preventScroll: true })
    })
  })

  // The menu opens at the pointer. From the keyboard, it opens below the name.
  function context(event: MouseEvent, m: Machine) {
    event.preventDefault()
    const name = (event.currentTarget as HTMLElement).querySelector<HTMLElement>('.name')!
    const { clientX: x, clientY: y } = event
    menu(m, event.button === 2 ? { left: x, right: x, top: y, bottom: y, end: false } : below(name, false), name)
  }
  function below(el: HTMLElement, end: boolean): Anchor {
    const { left, right, top, bottom } = el.getBoundingClientRect()
    return { left, right, top: top - 2, bottom: bottom + 2, end }
  }
</script>

<div class="table-scroll" bind:this={box}>
  <table class="machines">
    <thead><tr>
      {#each columns as column}
        <th class={{ number: numbers.has(column) }} aria-sort={sortBy !== column ? 'none' : direction === 1 ? 'ascending' : 'descending'}>
          <button onclick={() => sort(column)} aria-label={column}>
            {#if short[column]}
              <span class="wide-label">{column}</span><span class="short-label">{short[column]}</span>
            {:else}{column}{/if}
            <Icon name="Ascending" size={10}/>
          </button>
        </th>
      {/each}
      <th><span class="sr">Details</span></th>
    </tr></thead>
    {#each parts as part (part.key)}
    <tbody>
      {#if groups}
        <tr class="group">
          <th scope="rowgroup">
            {#if part.key}<button class="name" data-focus={'projects ' + part.key} onclick={() => openProject?.(part.key)}>{part.label}</button>{:else}{part.label}{/if}
          </th>
          <td>{#if part.key}<span class={'state ' + projectTone(part.status as Project['status'])}>{part.status}</span>{/if}</td>
          <td colspan="6">{part.rows.length} {part.rows.length === 1 ? 'machine' : 'machines'}</td>
          <td class="more">{#if part.key}<div><Icon name="Next" size={14}/></div>{/if}</td>
        </tr>
      {/if}
      {#each part.lines as { m, key } (key)}
        {const usage = $derived(ram(m))}
        {const load = $derived(cpu(m))}
        <tr oncontextmenu={e => context(e, m)}>
          <td>
            <button class="name" data-focus={'machines ' + m.name + (part.key && ' ' + part.key)} onclick={() => inspect(m)}>{m.label || m.name}</button>
            {#if m.label && m.label !== m.name}<small class="value">{m.name}</small>{/if}
          </td>
          <td><span class={'state ' + m.state}>{m.state}</span></td>
          <td title={m.image || undefined}>{m.image || '—'}</td>
          <td class={{warning: m.health === 'no-reply'}}>{m.health === 'ok' ? 'OK' : m.health === 'no-reply' ? 'No reply' : sentence(m.health) || '—'}</td>
          <td class="number">{m.spec?.vcpus || '—'}</td>
          <td class="number">{memory(m.spec?.memory_mib)}</td>
          <td class="number">{load === undefined ? '—' : load + '%'}</td>
          <td class="number">
            {#if usage !== undefined}
              <div class="usage" title={m.stats!.mem_used_mib + ' of ' + m.stats!.mem_total_mib + ' MiB'}>
                <progress aria-label="Guest RAM used" max="100" value={usage}></progress>{usage}%
              </div>
            {:else}—{/if}
          </td>
          <td class="more"><div>
            <button class="row-menu" aria-label={'Actions for ' + (m.label || m.name)} title="Actions" aria-haspopup="menu"
              onclick={e => menu(m, below(e.currentTarget, true), e.currentTarget)}><Icon name="More" size={16}/></button>
            <Icon name="Next" size={14}/>
          </div></td>
        </tr>
      {:else}
        <tr><td colspan="9">{overview ? 'No machines match this search.' : 'No machines match the filters.'}</td></tr>
      {/each}
    </tbody>
    {:else}
    <tbody><tr><td colspan="9">No machines match the filters.</td></tr></tbody>
    {/each}
  </table>
</div>
