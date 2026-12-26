<script lang="ts">
  import { onMount } from 'svelte'
  import Icon from './Icon.svelte'
  import { changes, desktop, powerEffect, type Machine } from './desktop'

  // The question before a stop or a restart from a list.
  let { m, action, copying, busy, confirm, close }: {
    m: Machine, action: 'stop' | 'restart', copying: boolean, busy: boolean, confirm: () => void, close: () => void,
  } = $props()
  const label = $derived(changes[action].label)
  let dialog: HTMLDialogElement
  let safe: HTMLButtonElement
  let differs = $state(false) // the saved policy
  onMount(() => {
    dialog.showModal()
    safe.focus()
    if (action === 'restart') desktop().MachineDetails(m.ref).then(d => { differs = d.next_start === 'different' }, () => { /* The question stays as it is. */ })
  })
</script>

<dialog bind:this={dialog} role="alertdialog" aria-labelledby="power-title" aria-describedby="power-text" onclose={close}>
  <div class="dialog-title">
    <h2 id="power-title">{label} {m.label || m.name}?</h2>
    <button aria-label="Close" onclick={() => dialog.close()}><Icon name="Close"/></button>
  </div>
  <div class="dialog-body">
    <p id="power-text">{powerEffect(m, action, copying, differs)}</p>
    <div class="actions">
      <button class="primary" data-action={action} disabled={busy} onclick={() => { dialog.close(); confirm() }}>{label}</button>
      <button bind:this={safe} onclick={() => dialog.close()}>Cancel</button>
    </div>
  </div>
</dialog>
