<script lang="ts">
  import { onMount } from 'svelte'
  import Icon from './Icon.svelte'
  import { activityReason, clock, desktop, type Details, type Mark, type NetworkActivity, type NetworkActivityRow, type SiteAction } from './desktop'

  // What this boot of the machine did on the network. It is read when the user
  // opens it and on Refresh, never by itself.
  // The window keeps what was read, also while a form is in its place.
  let { ref, denied, busy, mark, open = $bindable(), read = $bindable(), again: reload, review }: {
    ref: string, denied: Details['denied'], busy: boolean, open: boolean, read?: NetworkActivity,
    mark?: Mark, // a rule was reviewed and applied here
    again: () => Promise<void>, // reads the refusals of an older Scuro
    review: (row: NetworkActivityRow, action: SiteAction) => void,
  } = $props()
  let alive = true
  let reading = $state(false)
  onMount(() => () => { alive = false })

  async function refresh() {
    if (reading) return
    reading = true
    const next = await desktop().NetworkActivity(ref).catch(() => ({ error: { kind: 'retry', message: 'Desktop could not read the network activity.' } }) as NetworkActivity)
    // The details already have the refusals when the list opens.
    if (alive && next.missing && read) await reload()
    if (!alive) return
    read = next
    reading = false
  }
  // The list is open while the user tries again in a terminal, so it is read
  // again when they come back. There is no timer.
  function returned() {
    if (open && read && !busy) void refresh()
  }
  // What the record says since the reviewed rule. It never claims that a
  // download worked, and a gap in the record is not an answer.
  const evidence = $derived.by(() => {
    if (!mark || !read || read.error || read.missing) return
    if (mark.action === 'block') return read === mark.read ? { tone: 'ok', text: 'Site blocked', more: 'Scuro refuses new connections to it.' } : undefined
    const unknown = { tone: 'warning', text: 'Result unknown', more: 'The record does not cover the time since the review. Check your program.' }
    if (read === mark.read) return { tone: 'ok', text: 'Rule in force', more: 'Try again in the machine. The list is read again when you come back.' }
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
      const row = rows.get(key) ?? { site: '', dest: d.dest, result: d.reason || 'Refused', note: '', tone: 'warning', request: false, count: 0, last: 0, seq: 0, read: false, full: false, block: false }
      rows.set(key, { ...row, count: row.count + 1, last: Math.max(row.last, d.at) })
    }
    return [...rows.values()].sort((a, b) => b.last - a.last)
  })
  const rows = $derived(read?.missing ? older : read?.rows ?? [])
  const groups = $derived([
    { name: 'Refused or Failed', rows: rows.filter(r => r.tone !== 'ok') },
    { name: 'Opened', rows: rows.filter(r => r.tone === 'ok') },
  ].filter(g => g.rows.length))
</script>

<svelte:window onfocus={returned} />

<details class="network" bind:open ontoggle={event => { if (event.currentTarget.open && !read) void refresh() }}>
  <summary>Network Activity {#if read && !read.error}<small>{groups.map(g => g.rows.length + ' ' + g.name.toLowerCase()).join(', ')}</small>{/if}</summary>
  <div aria-busy={reading}>
  {#if !read}
    <p class="empty" role="status">Reading the network activity…</p>
  {:else}
    <div class="lead">
      {#if read.error}<div class="empty" role="alert"><strong>Network activity unavailable</strong><p>{read.error.message}</p></div>
      {:else if read.missing}<p class="empty">{read.missing} {rows.length ? 'These are the recent refusals.' : 'There are no recent refusals.'}</p>
      {:else}<p class="empty">Connections to sites outside since {clock(read.since)}. An open connection does not confirm that a download or a login worked.</p>{/if}
      <button aria-label="Refresh Network Activity" aria-disabled={reading} onclick={refresh}><Icon name="Refresh" size={14}/>{reading ? 'Reading…' : 'Refresh'}</button>
    </div>
    {#if evidence}<p class="since" role="status"><span class={['state', evidence.tone]}>{evidence.text}</span> {evidence.more}</p>{/if}
    <div class="list">
    {#each groups as g (g.name)}
      <h4>{g.name}</h4>
      <ul>
        {#each g.rows as r}
          <li>
            <div><span class={['state', r.tone]}><strong>{r.dest}</strong></span>
              {#if r.tone !== 'ok'}<small>{activityReason(r)}{#if r.note}. {r.note}{/if}</small>{:else if r.note}<small>{r.note}</small>{/if}</div>
            <div class="seen"><span>{r.count.toLocaleString()} {r.count === 1 ? 'time' : 'times'}</span><small>{r.count === 1 ? '' : 'Last '}{clock(r.last)}</small></div>
            <div class="do">
              {#if r.read || r.full}<button class="allow" disabled={busy} aria-label={'Allow ' + r.dest} onclick={() => review(r, r.read ? 'read' : 'full')}>Allow</button>
              {:else if r.block}<button class="block" disabled={busy} aria-label={'Block ' + r.dest} onclick={() => review(r, 'block')}>Block</button>{/if}
            </div>
          </li>
        {/each}
      </ul>
    {/each}
    {#if !read.error && !read.missing}
      {#if !rows.length}<p class="empty">No connections yet.</p>{/if}
      {#if read.events?.length}
        <p class="empty">Scuro also refused these without a destination: {read.events.map(e => `${e.text.toLowerCase()} (${e.count.toLocaleString()})`).join(', ')}.</p>
      {/if}
      {#if read.dropped}<p class="empty">The list was full, so Scuro removed {read.dropped === 1 ? '1 old row' : read.dropped.toLocaleString() + ' old rows'}.</p>{/if}
    {/if}
    </div>
  {/if}
  </div>
</details>
