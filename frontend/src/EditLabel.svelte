<script lang="ts">
  import { onMount, untrack, type Snippet } from 'svelte'
  import { sameLabel, type Machine, type Outcome } from './desktop'

  let { m, busy, machines, setLabel, close, news }: {
    m: Machine, busy: boolean, machines: Machine[],
    setLabel: (m: Machine, label: string) => Promise<Outcome | undefined>, close: () => void, news: Snippet,
  } = $props()
  let alive = true
  let input: HTMLInputElement
  let text = $state(untrack(() => m.label || m.name))
  const label = $derived(text.trim())
  const same = $derived(sameLabel(machines, m, label))

  onMount(() => {
    input.select()
    return () => { alive = false }
  })
  async function save(event: SubmitEvent) {
    event.preventDefault()
    if (busy || !label || label === m.label) return
    const outcome = await setLabel(m, label)
    // The reason for a refusal is above the buttons. The text stays for a correction.
    if (!alive || !outcome) return
    if (outcome.status === 'rejected') input.focus()
    else close()
  }
</script>

<h3>Edit Label</h3>
<form onsubmit={save}>
  <div class="dialog-body">
    <label class="field">Label
      <!-- svelte-ignore a11y_autofocus -->
      <input bind:this={input} bind:value={text} maxlength="128" autocomplete="off" spellcheck="false" autofocus readonly={busy}>
    </label>
    <p>The label is the name that you see. Nothing else changes, and the machine does not restart.</p>
  </div>
  <div class={{ 'dialog-body': same.length }} role="status">
    {#if same.length}
      <div class="notice warning">{same.length === 1 ? 'Another machine has' : 'Other machines have'} this label or hostname: {same.map(x => x.name).join(', ')}. You can still use the label. In a terminal, use <code>@{m.name}</code> to name this machine.</div>
    {/if}
  </div>
  <dl><dt>Hostname</dt><dd>{m.name}<small>Stays the same</small></dd></dl>
  <div class="actions sticky">
    {@render news()}
    <button class="primary" disabled={busy || !label || label === m.label}>Save Label</button>
    <button type="button" disabled={busy} onclick={close}>Cancel</button>
  </div>
</form>
