<script lang="ts">
  import { tick, untrack } from 'svelte'
  import { activityReason, clock, type NetworkActivityRow, type Seek } from './desktop'
  import { hold, newest, rowKey, type Keyed } from './live'

  // One list of Live View. While the pointer or the focus is in it, its rows keep
  // their places, and the new ones wait behind their number. So a new row never
  // moves a button away from the user.
  let { title, rows, empty, blocked = '', review, seek = $bindable() }: {
    title: string, rows: NetworkActivityRow[], empty: string,
    blocked?: string, // why no review can start now
    review: (row: NetworkActivityRow) => void,
    seek?: Seek, // the row that gets the focus after a review
  } = $props()
  const now = $derived(newest(rows))
  let pointer = $state(false)
  let focus = $state(false)
  let held = $state.raw<Keyed[]>()
  $effect.pre(() => {
    const rows = now
    if (!pointer && !focus) held = undefined
    else untrack(() => { if (!held?.length) held = rows }) // an empty list has nothing to keep
  })
  const shown = $derived(hold(held, now))
  let list = $state<HTMLElement>()
  let heading = $state<HTMLElement>()
  function show() {
    held = now
    if (list) list.scrollTop = 0
    list?.focus({ preventScroll: true })
  }
  $effect(() => {
    if (!seek) return
    const key = rowKey(seek)
    seek = undefined
    // The row can be gone. The keyboard still begins here.
    void tick().then(() => {
      const row = [...list?.querySelectorAll('li') ?? []].find(li => li.dataset.row === key)
      ;(row?.querySelector('button') ?? row ?? heading)?.focus({ preventScroll: true })
      row?.scrollIntoView({ block: 'nearest' })
    })
  })
</script>

<div class="rows" role="presentation" onpointerenter={() => pointer = true} onpointerleave={() => pointer = false} onfocusin={() => focus = true}
  onfocusout={e => { if (!e.currentTarget.contains(e.relatedTarget as Node | null)) focus = false }}>
  <div class="heading"><h4 bind:this={heading} tabindex="-1">{title}</h4>
    {#if shown.more}<button class="more-rows" title="Show the new rows" onclick={show}>{shown.more.toLocaleString()} New</button>{/if}</div>
  <!-- The list scrolls by itself, also with the keyboard. -->
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div class="list" role="region" aria-label={title} tabindex="0" bind:this={list}>
    <ul>
      {#each shown.rows as { key, row: r } (key)}
        <li data-row={rowKey(r)} tabindex="-1">
          <div><span class={['state', r.tone]}><strong>{r.dest}</strong></span>
            {#if r.tone !== 'ok'}<small>{activityReason(r)}{#if r.note}. {r.note}{/if}</small>{/if}</div>
          <div class="seen"><span>{r.count.toLocaleString()} {r.count === 1 ? 'time' : 'times'}</span><small>{r.count === 1 ? '' : 'Last '}{clock(r.last)}</small></div>
          <div class="do">
            {#if r.read}<button class="allow" data-site="read" disabled={!!blocked} title={blocked || undefined} aria-label={'Allow Read-Only ' + r.dest} onclick={() => review(r)}>Allow Read-Only</button>{/if}
          </div>
        </li>
      {/each}
    </ul>
    {#if !shown.rows.length}<p class="empty">{empty}</p>{/if}
  </div>
</div>
