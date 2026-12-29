<script lang="ts">
  import { onMount, tick, untrack } from 'svelte'
  import Icon from './Icon.svelte'
  import { activityReason, activityState, clock, desktop, type Details, type Mark, type NetworkActivity, type NetworkActivityRow, type Seek, type SiteAction } from './desktop'

  // What this boot of the machine did on the network. It is read when the user
  // opens it, comes back to it or selects Refresh. There is no timer.
  // The window keeps what was read, also while a form is in its place.
  let { ref, denied, busy, mark, visible, read = $bindable(), filter = $bindable(), seek = $bindable(), again: reload, review }: {
    ref: string, denied: Details['denied'], busy: boolean, visible: boolean, read?: NetworkActivity,
    filter: string, // the group on screen, or empty for all
    seek?: Seek, // the row that gets the focus after the next read
    mark?: Mark, // a rule was reviewed and applied here
    again: () => Promise<boolean>, // reads the refusals of an older Scuro
    review: (row: NetworkActivityRow, action: SiteAction) => void,
  } = $props()
  let alive = true
  let reading = $state(false)
  let kept = $state(false) // the refusals of an older Scuro are from an earlier read
  let waited = false // the row is still to be found
  let gone = $state(false) // the row that a list asked for
  let box = $state<HTMLElement>()
  let button = $state<HTMLButtonElement>()
  onMount(() => () => { alive = false })

  async function refresh() {
    if (reading) return
    reading = true
    const next = await desktop().NetworkActivity(ref).catch(() => ({ error: { kind: 'retry', message: 'Desktop could not read the network activity.' } }) as NetworkActivity)
    // The details already have the refusals when the list opens.
    if (alive && next.missing && read) kept = !await reload()
    if (!alive) return
    // The focus stays on its row. If that is gone or offers something else, it
    // goes to Refresh, so that a key never starts a review of another site.
    const at = document.activeElement
    const held = at instanceof HTMLElement && at.closest('li') && box?.contains(at) ? at : undefined
    gone = false
    read = next
    reading = false
    if (!held || seek) return
    await tick()
    if (alive && document.activeElement !== held) (held.isConnected ? held : button)?.focus({ preventScroll: true })
  }
  $effect(() => { if (visible && !read) untrack(refresh) })
  // The list is open while the user tries again in a terminal, so it is read
  // again when they come back.
  function returned() {
    if (visible && read && !busy) void refresh()
  }
  const same = (r: NetworkActivityRow) => JSON.stringify([r.dest, r.request, r.result])
  $effect(() => {
    if (!visible || !read || !seek) return
    const to = seek
    // A failed read does not say if the row is there. Look again after the next one.
    if (read.error && !to.action) {
      waited = true
      return
    }
    seek = undefined
    const at = document.activeElement
    const elsewhere = waited && at !== document.body && !box?.contains(at) // the user moved on
    waited = false
    void tick().then(() => {
      const row = [...box?.querySelectorAll('li') ?? []].find(li => li.dataset.row === JSON.stringify([to.dest, to.request, to.result]))
      gone = !row && !to.action
      const target = row?.querySelector<HTMLElement>(`[data-site=${to.action}]`) ?? row ?? button
      if (!elsewhere) target?.focus({ preventScroll: true })
      row?.scrollIntoView({ block: 'nearest' })
    })
  })
  // What the record says since the reviewed rule. It never claims that a
  // download worked, and a gap in the record is not an answer.
  const evidence = $derived.by(() => {
    if (!mark || !read || read.error || read.missing) return
    const later = mark.unsaved ? ' Applied now · Not saved for next start.' : ''
    if (mark.action === 'block') return read === mark.read ? { tone: 'ok', text: 'Site blocked', more: 'Scuro refuses new connections to it.' + later } : undefined
    const unknown = { tone: 'warning', text: 'Result unknown', more: 'The record does not cover the time since the review. Check your program.' }
    if (read === mark.read) return { tone: 'ok', text: 'Rule in force', more: 'Try again in the machine. The list is read again when you come back.' + later }
    if (!mark.epoch || read.epoch !== mark.epoch) return unknown
    const newer = read.rows?.filter(r => r.site === mark.site && r.seq > mark.seq) ?? []
    if (newer.some(r => r.tone === 'ok')) return { tone: 'ok', text: 'New connection observed', more: 'Check your program to see if it has what it needs.' }
    // An opened row can be among the removed ones, so a later failure proves nothing.
    if (read.dropped > mark.dropped) return unknown
    if (newer.length) return { tone: 'warning', text: 'No new connection since the review', more: 'The machine tried again. The list has the result.' }
    return { tone: 'warning', text: 'No new connection since the review', more: 'Try again in the machine, then select Refresh.' }
  })
  // An older Scuro has one entry for each refusal.
  const older = $derived.by(() => {
    const rows = new Map<string, NetworkActivityRow>()
    for (const d of denied ?? []) {
      const key = d.dest + ' ' + d.reason
      const row = rows.get(key) ?? { site: '', dest: d.dest, result: d.reason || 'Blocked', note: '', tone: 'warning', request: false, count: 0, last: 0, seq: 0, read: false, full: false, block: false }
      rows.set(key, { ...row, count: row.count + 1, last: Math.max(row.last, d.at) })
    }
    return [...rows.values()].sort((a, b) => b.last - a.last)
  })
  const rows = $derived(read?.missing ? older : read?.rows ?? [])
  const names = ['Blocked', 'Failed', 'Allowed']
  const groups = $derived(names.map(name => ({ name, rows: rows.filter(r => activityState(r) === name) })).filter(g => g.rows.length))
  const shown = $derived(filter ? groups.filter(g => g.name === filter) : groups)
  // A row has no reference in an older Scuro, and two can look the same.
  function keyed(list: NetworkActivityRow[]) {
    const seen = new Map<string, number>()
    return list.map(r => {
      const raw = same(r), n = seen.get(raw) ?? 0
      seen.set(raw, n + 1)
      return { r, to: offer(r), raw, key: raw + n }
    })
  }
  // An offer names the access that the review is about.
  const offer = (r: NetworkActivityRow): [SiteAction, string] | undefined =>
    r.read ? ['read', 'Allow Read-Only'] : r.full ? ['full', 'Allow Full Access'] : r.block ? ['block', 'Block'] : undefined
</script>

<svelte:window onfocus={returned} />

<div class="network" bind:this={box} aria-busy={reading}>
  {#if !read}
    <p class="empty" role="status">Reading activity…</p>
  {:else}
    <div class="lead">
      {#if read.error}<div class="empty" role="alert"><strong>Network activity unavailable</strong><p>{read.error.message}</p></div>
      {:else if read.missing}<p class="empty">{read.missing} {rows.length ? 'These sites were blocked recently.' : 'No site was blocked recently.'} Allowed and failed connections are not listed.
        {#if kept}<span class="warning">The last read failed, so this list is older.</span>{/if}</p>
      {:else}<p class="empty"><b>Since {clock(read.since)}{groups.length === 1 ? ' · ' + rows.length.toLocaleString() + ' ' + groups[0].name : ''}</b><br>An open connection does not confirm that a download or a login worked.</p>{/if}
      <button bind:this={button} aria-label="Refresh Network Activity" aria-disabled={reading} onclick={refresh}><Icon name="Refresh" size={14}/>{reading ? 'Reading…' : 'Refresh'}</button>
    </div>
    {#if evidence}<p class="since" role="status"><span class={['state', evidence.tone]}>{evidence.text}</span> {evidence.more}</p>{/if}
    {#if gone}<p class="since" role="status"><span class="state warning">Entry not found</span> The row that you selected is no longer in the list.</p>{/if}
    {#if !read.error && !read.missing}
      {#if read.events?.length}
        <p class="since">Scuro also blocked these without a destination: {read.events.map(e => `${e.text.toLowerCase()} (${e.count.toLocaleString()})`).join(', ')}.</p>
      {/if}
      {#if read.dropped}<p class="since">The list was full, so Scuro removed {read.dropped === 1 ? '1 old row' : read.dropped.toLocaleString() + ' old rows'}.</p>{/if}
    {/if}
    {#if groups.length > 1 || filter && !read.error}
      <div class="filters" role="group" aria-label="Rows">
        {#each ['', ...names.filter(name => name === filter || groups.some(g => g.name === name))] as name (name)}
          <button aria-pressed={filter === name} onclick={() => filter = name}>{name || 'All'} ({(name ? groups.find(g => g.name === name)?.rows ?? [] : rows).length})</button>
        {/each}
      </div>
    {/if}
    <!-- The list scrolls by itself, also with the keyboard. -->
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div class="list" role="region" aria-label="Connections" tabindex="0">
    {#each shown as g (g.name)}
      <h4>{g.name}</h4>
      <ul>
        {#each keyed(g.rows) as { r, to, raw, key } (key)}
          <li data-row={raw} tabindex="-1">
            <div><span class={['state', r.tone]}><strong>{r.dest}</strong></span>
              {#if r.tone !== 'ok'}<small>{activityReason(r)}{#if r.note}. {r.note}{/if}</small>{:else if r.note}<small>{r.note}</small>{/if}</div>
            <div class="seen"><span>{r.count.toLocaleString()} {r.count === 1 ? 'time' : 'times'}</span><small>{r.count === 1 ? '' : 'Last '}{clock(r.last)}</small></div>
            <div class="do">
              {#key to?.[0]}{#if to}<button class={to[0] === 'block' ? 'block' : 'allow'} data-site={to[0]} disabled={busy} aria-label={to[1] + ' ' + r.dest} onclick={() => review(r, to[0])}>{to[1]}</button>{/if}{/key}
            </div>
          </li>
        {/each}
      </ul>
    {/each}
    {#if !shown.length && !read.error && !read.missing}
      <p class="empty">{filter && rows.length ? 'No rows in this group now.' : 'No recorded activity to show.'}</p>
    {/if}
    </div>
  {/if}
</div>
