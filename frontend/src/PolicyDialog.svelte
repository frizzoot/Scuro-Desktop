<script lang="ts">
  import { onMount } from 'svelte'
  import Icon from './Icon.svelte'
  import Notice from './Notice.svelte'
  import PolicyReview from './PolicyReview.svelte'
  import RemoteTag from './RemoteTag.svelte'
  import Rules from './Rules.svelte'
  import { desktop, memory, type Comparison, type Launch, type Machine, type Operation, type Outcome, type PolicyDocument } from './desktop'

  // Either a file of the policy list, or one that the user picked.
  let { file, picked, machines, op, apply, close }: {
    file: string, picked?: PolicyDocument, machines: Machine[], op?: Operation,
    apply: (m: Machine, token: string) => Promise<Outcome | undefined>, close: (applied: boolean) => void,
  } = $props()
  let dialog: HTMLDialogElement
  let alive = true
  let read = $state<PolicyDocument>()
  const doc = $derived(picked ?? read)
  const choices = $derived(machines.filter(m => m.ref))
  let chosen = $state('') // a hostname, because a change can give the machine another reference
  const machine = $derived(choices.find(m => m.name === chosen))
  let comparison = $state<Comparison>()
  let comparing = $state(false)
  let launch = $state<Launch>()
  let sent = $state(false) // the operation on screen started here
  let request = 0
  const busy = $derived(!!op && !op.outcome)

  onMount(() => {
    dialog.showModal()
    if (!picked) {
      desktop().ReviewPolicy(file).catch(() => ({ error: 'Desktop could not read this policy.' }) as PolicyDocument)
        .then(next => { if (alive) read = next })
    }
    return () => { alive = false }
  })
  function reset() {
    request++
    sent = false
    comparison = launch = undefined
    comparing = false
  }
  async function compare() {
    if (!doc?.ref || !machine) return
    reset()
    const mine = request
    comparing = true
    const next = await desktop().ComparePolicy(doc.ref, machine.ref)
      .catch(() => ({ error: 'Desktop could not read the comparison. Try again.' }) as Comparison)
    if (!alive || mine !== request) return
    comparison = next
    comparing = false
  }
  async function confirm() {
    if (!machine || !comparison) return
    const mine = request
    sent = true
    const outcome = await apply(machine, comparison.token)
    if (alive && mine === request) comparison = outcome?.comparison ?? undefined
  }
  async function terminal() {
    if (!machine) return
    const mine = request
    const next = await desktop().OpenApply(doc!.ref, machine.ref).catch(() => ({ error: 'The terminal did not open.', command: '' }))
    if (alive && mine === request) launch = next
  }
  const differs = $derived(!!comparison && (comparison.unclear || !!comparison.now?.length || !!comparison.next?.length))
</script>

<dialog class="wide" bind:this={dialog} aria-labelledby="policy-title" aria-busy={!doc || comparing || (sent && busy)} onclose={() => close(!!launch)}>
  <div class="dialog-title">
    <h2 id="policy-title">Policy{doc?.name ? ' ' + doc.name : ''}</h2>
    <RemoteTag/>
    <button aria-label="Close" onclick={() => dialog.close()}><Icon name="Close"/></button>
  </div>
  {#if !doc}
    <p class="empty" role="status">Reading the policy…</p>
  {:else if doc.error}
    <div class="notice warning" role="alert">{doc.error}</div>
  {:else}
    <dl>
      <dt>File</dt><dd>{doc.file}</dd>
      <dt>Validation</dt><dd><span class={['state', doc.valid ? 'ok' : 'error']}>{doc.valid ? 'Valid' : 'Invalid'}</span></dd>
    </dl>
    {#if !doc.valid}
      <div class="notice error" role="alert"><strong>Scuro cannot use this policy</strong>
        {#each doc.problems ?? [] as text}<p>{text}</p>{/each}
      </div>
    {:else}
      <div class="columns">
      <div>
      <h3>Image and Resources</h3>
      <dl>
        <dt>Image</dt><dd>{#each doc.image_rules ?? [] as text}<div>{text}</div>{/each}</dd>
        <dt>CPUs</dt><dd>{doc.vcpus || '—'}</dd>
        <dt>Memory</dt><dd>{memory(doc.memory_mib)}</dd>
        <dt>GPU</dt><dd>{doc.gpu_mode && doc.gpu_mode !== 'none' ? doc.gpu_mode : 'None'}</dd>
        <dt>Vault</dt><dd>{doc.vault_mib ? memory(doc.vault_mib) : 'None'}</dd>
        <dt>Scratch Disk</dt><dd>{doc.scratch_mib ? memory(doc.scratch_mib) : 'None'}</dd>
        {#if doc.volumes?.length}<dt>Volumes</dt><dd>{#each doc.volumes as v}<div>{v}</div>{/each}</dd>{/if}
      </dl>
      </div>
      <div>
      <h3>Access and Protections</h3>
      <Rules rules={doc} />
      </div>
      </div>
      <h3>Compare with Machine</h3>
      <div class="dialog-body">
        <p>See what this file would change on a machine. A comparison changes nothing.</p>
        <div class="actions">
          <select aria-label="Machine" bind:value={chosen} onchange={reset} disabled={sent && busy}>
            <option value="" disabled>{choices.length ? 'Select a machine' : 'No machines'}</option>
            {#each choices as m}<option value={m.name}>{m.label || m.name}{m.label && m.label !== m.name ? ' (' + m.name + ')' : ''}</option>{/each}
          </select>
          <button class={['compare', { primary: !comparison }]} disabled={!machine || comparing || (sent && busy)} onclick={compare}>{comparing ? 'Comparing…' : comparison ? 'Compare Again' : 'Compare'}</button>
        </div>
      </div>
      {#snippet progress()}
        {#if sent && op}<Notice {op} />{/if}
        {#if comparison?.error}<div class="notice warning" role="alert"><strong>No comparison</strong><p>{comparison.error}</p></div>{/if}
      {/snippet}
      {#if !comparison || comparison.error}
        <div class="news">{@render progress()}</div>
      {:else if machine}
        {#if doc.name !== machine.name}
          <p class="empty">The file is for the hostname {doc.name}. Scuro uses a copy for {machine.name}. The file does not change.</p>
        {/if}
        <PolicyReview review={comparison} {busy} apply={confirm} children={sent && op ? progress : undefined} />
        {#if differs && !comparison.token}
          <div class="dialog-body">
            <p>This version of Scuro cannot apply a review from Desktop. Update Scuro, or continue in a terminal. Scuro compares again there and asks before a change that can add access.
              <strong>If the change only removes access, Scuro applies it without a question.</strong>
              {comparison.live ? 'Open connections that are no longer allowed are closed.' : ''}</p>
            <div class="actions"><button onclick={terminal}><Icon name="Terminal" size={16}/>Apply in Terminal</button></div>
          </div>
        {/if}
        {#if launch}
          <div class={['notice', { warning: launch.error }]} role={launch.error ? 'alert' : 'status'}>
            {#if launch.error}{launch.error}{#if launch.command}<br><code>{launch.command}</code>{/if}
            {:else}The terminal opened. When you finish there, select <strong>Compare Again</strong> to see the result.{/if}
          </div>
        {/if}
      {/if}
    {/if}
  {/if}
</dialog>
