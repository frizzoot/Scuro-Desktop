<script lang="ts">
  import { onMount, tick } from 'svelte'
  import Icon from './Icon.svelte'
  import { desktop, type Closing, type Outcome } from './desktop'

  // The question before the window closes. It is above every other dialog.
  let { busy, stop }: {
    busy: boolean // a change runs, so no machine can be stopped
    stop: (m: Closing['machines'][number]) => Promise<Outcome | undefined>
  } = $props()
  interface WindowEvents { EventsOn(name: string, run: () => void): () => void }
  let dialog = $state<HTMLDialogElement>()
  let first = $state<HTMLButtonElement>()
  let ask = $state<Closing>()
  let working = $state('')
  let error = $state('')
  const many = $derived((ask?.machines.length ?? 0) > 1)
  const names = $derived.by(() => {
    const all = ask?.machines.map(m => m.label) ?? []
    if (all.length > 3) return all.length + ' machines'
    return all.length > 1 ? all.slice(0, -1).join(', ') + ' and ' + all.at(-1) : all[0]
  })

  async function question() {
    let next: Closing
    try {
      next = await desktop().Closing()
    } catch { return }
    // Without a question, the window closes by itself.
    if (ask || !(next.change || next.copying || next.vault_job || next.terminal || next.machines?.length)) return
    ask = next
    working = error = ''
    await tick()
    dialog?.showModal()
    first?.focus()
  }
  onMount(() => (window as Window & { runtime?: WindowEvents }).runtime?.EventsOn('closing', question))

  async function keep() {
    working = 'keep'
    error = await desktop().KeepMachines().catch(() => 'The machines could not be kept running.')
    working = ''
    if (!error && dialog?.open) void desktop().Leave()
  }
  // Cancel ends this after the machine that is stopping now.
  async function stopAll() {
    const mine = ask
    working = 'stop'
    error = ''
    for (const m of mine?.machines ?? []) {
      const outcome = await stop(m)
      if (ask !== mine || !dialog?.open) return // the close event can be later than this
      if (outcome?.status !== 'done') {
        error = outcome?.message || m.label + ' was not stopped.'
        working = ''
        return
      }
      mine!.machines = mine!.machines.filter(x => x.ref !== m.ref)
    }
    void desktop().Leave()
  }
</script>

{#if ask}
  <dialog class="closing" bind:this={dialog} role="alertdialog" aria-labelledby="close-title" aria-describedby="close-text" aria-busy={!!working} onclose={() => ask = undefined}>
    <div class="dialog-title">
      <h2 id="close-title">Close Scuro Desktop?</h2>
      <button aria-label="Cancel" onclick={() => dialog?.close()}><Icon name="Close"/></button>
    </div>
    <div class="dialog-body">
      <div id="close-text">
        {#if ask.change}<p>Scuro is still working on {ask.change}. The work continues without the window. Check the result the next time you open Desktop.</p>{/if}
        {#if ask.copying}<p>The copy with {ask.copying} is not finished. It stops when the window closes. Files that were already copied stay.</p>{/if}
        {#if ask.vault_job}<p>Closing Desktop requests cancellation of the {ask.vault_job}. A backup that Scuro already saved stays.</p>{/if}
        {#if ask.terminal}<p>The terminal of {ask.terminal} in Live View closes with the window, and the programs that run in it stop.</p>{/if}
        {#if ask.machines.length}
          <p>{names} {many ? 'are' : 'is'} running in {ask.distribution}.</p>
          <p><strong>Keep Running</strong> leaves {many ? 'them' : 'it'} in the background until you stop {many ? 'them' : 'it'} or Windows shuts down.</p>
          <p><strong>Stop and Close</strong> shuts {many ? 'them' : 'it'} down first. Programs end and scratch disks are discarded. Vaults stay.</p>
        {/if}
      </div>
      <!-- One line stays free, so that the buttons keep their place. -->
      {#if ask.machines.length || error}
        <div class="progress">
          <p role="status">{working === 'stop' ? 'Stopping. This can take 30 seconds for each machine.' : ''}</p>
          {#if error}<p class="error" role="alert">{error}</p>{/if}
        </div>
      {/if}
      <div class="actions">
        {#if ask.machines.length}
          {#if error}<button class="aside" data-action="stop" disabled={!!working} onclick={() => desktop().Leave()}>Close Anyway</button>{/if}
          <button class="primary" bind:this={first} disabled={!!working} onclick={keep}>Keep Running</button>
          <button data-action="stop" disabled={!!working || busy || !!ask.vault_job} onclick={stopAll}>Stop and Close</button>
          <button onclick={() => dialog?.close()}>Cancel</button>
        {:else}
          <button class="primary" data-action="stop" onclick={() => desktop().Leave()}>Close Anyway</button>
          <button bind:this={first} onclick={() => dialog?.close()}>Cancel</button>
        {/if}
      </div>
    </div>
  </dialog>
{/if}
