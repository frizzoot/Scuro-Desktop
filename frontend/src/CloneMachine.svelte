<script lang="ts">
  import { onMount, tick, untrack, type Snippet } from 'svelte'
  import Rules from './Rules.svelte'
  import { desktop, memory, sentence, type Clone, type Machine, type Outcome } from './desktop'

  // Nothing is saved until the user confirms the review.
  let { m, busy, machines, clone, close, news, wide = $bindable() }: {
    m: Machine, busy: boolean, machines: Machine[],
    clone: (m: Machine, review: Clone) => Promise<Outcome | undefined>, close: () => void, news: Snippet,
    wide: boolean, // the review needs a large window
  } = $props()
  const name = $derived(m.label || m.name)
  let alive = true
  let input = $state<HTMLInputElement>()
  let title = $state<HTMLElement>()
  let text = $state(untrack(() => name.slice(0, 120) + ' Copy'))
  let review = $state<Clone>()
  let reading = $state(false)
  let problem = $state('')
  const label = $derived(text.trim())
  const same = $derived(machines.filter(x => x.label === label || x.name === label))

  onMount(() => {
    input?.select()
    return () => {
      alive = false
      wide = false
    }
  })
  async function look(event: SubmitEvent) {
    event.preventDefault()
    if (reading || !label) return
    reading = true
    problem = ''
    const next = await desktop().PreviewClone(m.ref, label).catch(() => ({ error: 'Desktop could not read the review. Try again.' }) as Clone)
    if (!alive) return
    reading = false
    problem = next.error
    if (next.error) return
    review = next
    wide = true
    await tick()
    title?.focus()
  }
  async function save() {
    if (busy || !review) return
    const outcome = await clone(m, review)
    // The reason for a refusal is above the buttons. The label stays for a new review.
    if (!alive || !outcome) return
    if (outcome.status === 'rejected') void back()
    else close()
  }
  async function back() {
    review = undefined
    wide = false
    await tick()
    input?.focus()
  }
</script>

<h3 bind:this={title} tabindex="-1">{review ? 'Review the Copy' : 'Clone Machine'}</h3>
{#if !review}
  <form onsubmit={look}>
    <dl><dt>Copy Of</dt><dd>{name}{#if m.label && m.label !== m.name}<small>{m.name}</small>{/if}</dd></dl>
    <div class="dialog-body">
      <label class="field">Label of the Copy
        <!-- svelte-ignore a11y_autofocus -->
        <input bind:this={input} bind:value={text} maxlength="128" autocomplete="off" spellcheck="false" autofocus readonly={reading}>
      </label>
      <p>The copy gets the saved policy and the image of {name}. It gets new, empty storage. Memory, vault and disk are not copied.</p>
    </div>
    {#if same.length}<div class="dialog-body" role="status"><div class="notice warning">This label or hostname is in use: {same.map(x => x.name).join(', ')}. You can still use the label.</div></div>{/if}
    <div class="actions sticky">
      {@render news()}
      {#if problem}<div class="notice warning" role="alert">{problem}</div>{/if}
      <button class="primary" disabled={reading || !label}>{reading ? 'Reading the review…' : 'Review'}</button>
      <button type="button" onclick={close}>Cancel</button>
    </div>
  </form>
{:else}
  <div class="columns">
    <div>
      <dl>
        <dt>Copy Of</dt><dd>{review.source}<small>{review.source_name}</small></dd>
        <dt>Label</dt><dd>{review.label}</dd>
        <dt>Hostname</dt><dd>{review.name}</dd>
        <dt>Image</dt><dd>{review.image}</dd>
        <dt>Project</dt><dd>None</dd>
        <dt>Login Keys</dt><dd>{review.login_keys || 'None'}{#if review.login_keys}<small>Public SSH keys of {review.source}. Anyone who logs in there with one of them can also log in to the copy</small>{/if}</dd>
      </dl>
      <h3>Resources</h3>
      <dl>
        <dt>CPUs</dt><dd>{review.vcpus || '—'}</dd>
        <dt>Memory</dt><dd>{memory(review.memory_mib)}</dd>
        {#if review.gpu_mode && review.gpu_mode !== 'none'}<dt>GPU</dt><dd>{sentence(review.gpu_mode)}<small>Two machines cannot use one graphics card at the same time</small></dd>{/if}
        {#if review.vault_mib}<dt>Vault</dt><dd>{memory(review.vault_mib)}<small>New and empty</small></dd>{/if}
        {#if review.scratch_mib}<dt>Scratch Disk</dt><dd>{memory(review.scratch_mib)}</dd>{/if}
        {#if !review.vault_mib || !review.scratch_mib}<dt>Storage</dt><dd>{[!review.vault_mib && 'No vault', !review.scratch_mib && 'No scratch disk'].filter(Boolean).join(' · ')}</dd>{/if}
        {#if review.volumes?.length}<dt>Volumes</dt><dd>{#each review.volumes as v}<div>{v}</div>{/each}</dd>{/if}
      </dl>
    </div>
    <div>
      <h3>Access</h3>
      <Rules rules={review} />
    </div>
  </div>
  {#if review.rules_differ}<div class="notice warning">{review.source} runs with other rules than its saved ones. The copy gets the saved rules, which are shown here.</div>{/if}
  {#if review.shortfall?.length}
    <div class="notice warning"><strong>This host cannot start the copy now</strong>{#each review.shortfall as text}<p>{text}</p>{/each}<p>You can save it and start it later.</p></div>
  {/if}
  <div class="actions sticky">
    {@render news()}
    <button class="primary" disabled={busy} onclick={save}>Save Stopped Copy</button>
    <button disabled={busy} onclick={back}>Back</button>
    <button disabled={busy} onclick={close}>Cancel</button>
  </div>
{/if}
