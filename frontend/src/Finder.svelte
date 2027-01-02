<script lang="ts">
  import { onMount, tick } from 'svelte'
  import Icon from './Icon.svelte'
  import { icons, search, type Entry } from './finder'
  import { commandKey } from './keys'

  // One field for everything that has a name. It searches the last read and asks
  // the host nothing.
  let { all, go, close }: { all: Entry[], go: (e: Entry) => void, close: () => void } = $props()
  let dialog: HTMLDialogElement
  let list = $state<HTMLElement>()
  let query = $state('')
  let at = $state(0)
  const limit = 50
  const found = $derived(search(all, query))
  const shown = $derived(found.slice(0, limit))
  const active = $derived(shown[Math.min(at, shown.length - 1)])
  const shortcuts = { create: 'Add', project: 'Add', file: 'Policies', refresh: 'Refresh', activity: 'Bell', host: 'Host', theme: 'Sun' } as const
  function icon({ goal }: Entry) {
    switch (goal.to) {
      case 'machine': return icons[goal.command]
      case 'project': return 'Project'
      case 'route': return 'Network'
      case 'screen': return goal.page
      default: return shortcuts[goal.name]
    }
  }
  const isKey = ({ goal }: Entry) => goal.to === 'shortcut' || goal.to === 'screen' && !goal.section
  let alive = true // the close event can come after the next Find is open
  onMount(() => {
    dialog.showModal()
    return () => { alive = false }
  })

  function run(e: Entry | undefined) {
    if (!e || e.waits) return
    dialog.close() // this puts the focus back first
    go(e)
  }
  function key(event: KeyboardEvent) {
    if (event.isComposing) return
    const step = { ArrowDown: 1, ArrowUp: -1, PageDown: 8, PageUp: -8 }[event.key]
    if (step) {
      const now = Math.min(at, shown.length - 1), last = shown.length - 1
      at = Math.abs(step) === 1 ? (now + step + shown.length) % (shown.length || 1) : Math.max(0, Math.min(last, now + step))
      void tick().then(() => list?.querySelector('[aria-selected=true]')?.scrollIntoView({ block: 'nearest' }))
    } else if (event.key === 'Enter') { if (!event.repeat) run(active) }
    else if (commandKey(event) && event.key.toLowerCase() === 'k') dialog.close()
    else return
    event.preventDefault()
  }
</script>

<dialog class="finder" bind:this={dialog} aria-label="Find" onclose={() => { if (alive) close() }} onclick={e => { if (e.target === dialog) dialog.close() }}>
  <div class="find">
    <Icon name="Search"/>
    <!-- svelte-ignore a11y_autofocus -->
    <input autofocus role="combobox" aria-label="Find" aria-expanded="true" aria-controls="found" aria-autocomplete="list" aria-activedescendant={active ? 'found-' + shown.indexOf(active) : undefined}
      placeholder="Find a machine, project, route, screen or action" autocomplete="off" spellcheck="false" maxlength="200" bind:value={query} oninput={() => { at = 0; list?.scrollTo(0, 0) }} onkeydown={key}>
    <kbd>Esc</kbd>
  </div>
  <ul id="found" role="listbox" aria-label="Results" bind:this={list}>
    {#each shown as e, i (e.id)}
      <!-- svelte-ignore a11y_click_events_have_key_events -->
      <li id={'found-' + i} role="option" aria-selected={e === active} aria-disabled={e.waits} data-action={e.goal.to === 'machine' ? e.goal.command : undefined}
        onpointermove={() => at = i} onclick={() => run(e)}>
        <Icon name={icon(e)} size={16}/>
        <span class="label">{e.label}</span>
        <span class="detail">{#if e.waits}Wait for the change that is running{:else if !isKey(e)}{e.detail}{:else if e.detail}<kbd>{e.detail}</kbd>{/if}</span>
        {#if e.tone}<span class={'state ' + e.tone}>{e.tone}</span>{/if}
        <small class="value">{e.kind}</small>
      </li>
    {/each}
  </ul>
  {#if !shown.length}<p class="empty" role="status">Nothing matches this search.</p>
  {:else if found.length > limit}<p class="empty">The first {limit} of {found.length} results. Type more to find others.</p>{/if}
</dialog>
