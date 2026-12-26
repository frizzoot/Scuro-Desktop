<script lang="ts">
  import { onMount } from 'svelte'
  import Icon from './Icon.svelte'
  import { desktop, type Target } from './desktop'

  let { target, select, close }: { target?: Target | null, select: (name: string) => void, close: () => void } = $props()
  let dialog: HTMLDialogElement
  let choices = $state<string[]>()
  let saved = $state(false)
  let problem = $state('')

  onMount(() => {
    dialog.showModal()
    desktop().Targets().then(
      list => { choices = list.choices; saved = list.saved; problem = list.error },
      () => { choices = []; problem = 'Desktop could not list the WSL distributions.' },
    )
  })
  function pick(name: string) {
    dialog.close()
    select(name)
  }
</script>

<dialog bind:this={dialog} aria-labelledby="host-title" aria-busy={!choices} onclose={close}>
  <div class="dialog-title">
    <h2 id="host-title">Change Host</h2>
    <button aria-label="Close" onclick={() => dialog.close()}><Icon name="Close"/></button>
  </div>
  <div class="dialog-body">
    <p>Select the WSL distribution that contains Scuro. Selecting a stopped distribution starts it. Your WSL default does not change.</p>
    {#if problem}<div class="notice warning" role="alert">{problem}</div>{/if}
    {#if !choices}
      <p role="status">Reading distributions…</p>
    {:else}
      <div class="choices">
        {#each choices as name}
          <button aria-current={name === target?.distribution ? 'true' : undefined} onclick={() => pick(name)}>
            <Icon name="Host"/> {name}
            {#if name === target?.distribution}<small>In use as {target.user}</small>{/if}
          </button>
        {/each}
      </div>
      {#if saved}
        <button class="text-button" onclick={() => pick('')}>Use WSL Default</button>
      {/if}
    {/if}
  </div>
</dialog>
