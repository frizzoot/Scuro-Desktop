<script lang="ts">
  import { onMount, tick } from 'svelte'
  import Icon from './Icon.svelte'
  import { commandOf, icons, menuOf, waits, type Command } from './finder'
  import type { Machine } from './desktop'

  // The actions of one machine, at the pointer or below the control that opened
  // it. App puts the focus back on the row.
  let { m, at, busy, run, close }: {
    m: Machine, at: Anchor, busy: boolean, run: (c: Command) => void, close: () => void,
  } = $props()
  export interface Anchor { left: number, right: number, top: number, bottom: number, end: boolean }
  const groups = $derived(menuOf(m))
  let menu: HTMLElement
  let place = $state('visibility: hidden')
  const items = () => [...menu.querySelectorAll<HTMLElement>('[role=menuitem]')]

  onMount(() => {
    const { offsetWidth: w, offsetHeight: h } = menu
    const x = at.end ? at.right - w : at.left
    const y = at.bottom + h > innerHeight - 6 ? at.top - h : at.bottom
    place = `left: ${Math.max(6, Math.min(x, innerWidth - w - 6))}px; top: ${Math.max(6, Math.min(y, innerHeight - h - 6))}px`
    void tick().then(() => items()[0]?.focus({ preventScroll: true }))
  })
  function key(event: KeyboardEvent) {
    const list = items(), now = list.indexOf(document.activeElement as HTMLElement)
    const next = { ArrowDown: now + 1, ArrowUp: now - 1 + list.length, Home: 0, End: list.length - 1 }[event.key]
    if (next !== undefined) list[next % list.length].focus()
    else if (event.key === 'Escape' || event.key === 'Tab') close()
    else if (event.key.length === 1 && event.key !== ' ' && !event.ctrlKey && !event.altKey && !event.metaKey) {
      const after = [...list.slice(now + 1), ...list.slice(0, now + 1)]
      after.find(el => el.textContent!.trim().toLowerCase().startsWith(event.key.toLowerCase()))?.focus()
    } else if (event.key !== 'ContextMenu') return
    event.preventDefault()
  }
  // A click outside only closes the menu. A right-click also opens the one there.
  function other(event: MouseEvent) {
    event.preventDefault()
    const { clientX, clientY } = event
    close()
    void tick().then(() => document.elementFromPoint(clientX, clientY)
      ?.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, button: 2, clientX, clientY })))
  }
</script>

<svelte:window onresize={close} onblur={close} />
<!-- svelte-ignore a11y_click_events_have_key_events -->
<div class="menu-back" role="presentation" onclick={close} oncontextmenu={other}></div>
<div class="menu" role="menu" tabindex="-1" aria-label={'Actions for ' + (m.label || m.name)} style={place} bind:this={menu} onkeydown={key} oncontextmenu={e => e.preventDefault()}>
  {#each groups as group, i}
    {#if i}<hr>{/if}
    {#each group as c (c)}
      {const off = $derived(busy && waits(c))}
      <button role="menuitem" tabindex="-1" data-action={c} aria-disabled={off} title={off ? 'Wait for the change that is running' : undefined} onclick={() => { if (!off) run(c) }}><Icon name={icons[c]} size={15}/>{commandOf(c, m)}</button>
    {/each}
  {/each}
</div>
