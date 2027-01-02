<script lang="ts">
  import { onMount } from 'svelte'
  import Icon from './Icon.svelte'
  import Notice from './Notice.svelte'
  import RemoteTag from './RemoteTag.svelte'
  import { validName, type Operation, type Outcome } from './desktop'

  let { taken, op, create, close }: {
    taken: string[], op?: Operation, create: (name: string) => Promise<Outcome | undefined>, close: () => void,
  } = $props()
  let dialog: HTMLDialogElement
  let input: HTMLInputElement
  let text = $state('')
  let sent = $state(false) // the operation on screen started here
  const name = $derived(text.trim())
  const busy = $derived(!!op && !op.outcome)

  onMount(() => dialog.showModal())
  async function save(event: SubmitEvent) {
    event.preventDefault()
    if (busy || !validName(name) || taken.includes(name)) return
    sent = true
    // App opens the new project. After a refusal, the name stays here.
    const outcome = await create(name)
    if (outcome?.status === 'rejected') input?.focus()
  }
</script>

<dialog bind:this={dialog} aria-labelledby="new-project" aria-busy={sent && busy} onclose={close}>
  <div class="dialog-title">
    <h2 id="new-project">New Project</h2>
    <RemoteTag/>
    <button aria-label="Close" onclick={() => dialog.close()}><Icon name="Close"/></button>
  </div>
  <form onsubmit={save}>
    <div class="dialog-body">
      <!-- svelte-ignore a11y_autofocus -->
      <label class="field">Name<input bind:this={input} bind:value={text} maxlength="63" autocomplete="off" spellcheck="false" autofocus readonly={busy}></label>
      <p>{taken.includes(name) ? 'A project with this name exists.' : 'Use lowercase letters, digits or hyphens. Start with a letter.'}</p>
      <p>A project groups machines and lists the access that is allowed between them. You can add machines after it is created.</p>
    </div>
    <div class="actions sticky">
      {#if sent && op}<Notice {op} />{/if}
      <button class="primary" disabled={busy || !validName(name) || taken.includes(name)}>Create Project</button>
      <button type="button" onclick={() => dialog.close()}>Cancel</button>
    </div>
  </form>
</dialog>
