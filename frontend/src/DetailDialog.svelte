<script lang="ts">
  import { onMount, tick, untrack, type Snippet } from 'svelte'
  import Icon from './Icon.svelte'
  import RemoteTag from './RemoteTag.svelte'
  import { depart, leaving } from './leaving.svelte'
  import { land, type Frame } from './navigation'

  // The window of one frame in the trail of details.
  let { frame, parent, note, title, kind = '', busy = false, closeLabel = 'Close', back, close, children }: {
    frame: Frame, parent?: Frame, note: string, title: string, kind?: string, busy?: boolean, closeLabel?: string,
    back: () => void, close: (id: number) => void, children: Snippet,
  } = $props()
  let dialog: HTMLDialogElement
  let heading: HTMLElement
  const at = untrack(() => frame)

  onMount(() => {
    dialog.showModal()
    if (!at.left) return
    void tick().then(() => {
      if (dialog?.isConnected) land(dialog, at.focus, at.scroll, heading)
    })
  })
  // Escape goes back one step. In a form or a review it closes the dialog, as
  // it does without a parent. The key is used here because a browser does not
  // let a page stop the cancel event several times in a row.
  function escape(event: KeyboardEvent) {
    if (event.key !== 'Escape' || event.defaultPrevented) return
    const goes = parent && !dialog.querySelector('[data-form], [role=alertdialog]')
    if (event.repeat || goes || leaving.ask) event.preventDefault()
    if (!event.repeat && (goes || leaving.ask)) depart(goes ? back : () => dialog.close())
  }
</script>

<dialog class={['inspector', kind]} data-frame bind:this={dialog} aria-labelledby="detail-title" aria-busy={busy} onkeydown={escape} onclose={() => close(at.id)}>
  <div class="dialog-title">
    {#if parent}<button class="back" aria-label={'Back to ' + parent.label} title={'Back to ' + parent.label} onclick={() => depart(back)}><Icon name="Back" size={16}/><span>{parent.label}</span></button>{/if}
    <h2 id="detail-title" bind:this={heading}>{title}</h2>
    <RemoteTag/>
    <button aria-label={closeLabel} onclick={() => depart(() => dialog.close())}><Icon name="Close"/></button>
  </div>
  {#if note}<div class="notice warning" role="alert">{note}</div>{/if}
  {@render children()}
</dialog>
