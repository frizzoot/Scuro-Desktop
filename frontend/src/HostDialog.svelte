<script lang="ts">
  import { onMount, tick } from 'svelte'
  import CopyText from './CopyText.svelte'
  import Icon from './Icon.svelte'
  import { desktop, type HostCheck, type HostKind, type RemoteHost, type Target, type Targets } from './desktop'

  // The host that Desktop shows, and the list of the other Linux hosts. A new host
  // gets into the list only after the user compared its key.
  let { target, select, removed, close }: {
    target?: Target | null, select: (kind: HostKind | '', name: string) => void, removed: (name: string) => void, close: () => void,
  } = $props()
  const titles = { list: 'Change Host', add: 'Add Host', compare: 'Compare Host Key', remove: 'Remove Host' }
  let dialog: HTMLDialogElement
  let step = $state<keyof typeof titles>('list')
  let list = $state.raw<Targets>()
  let busy = $state('')
  let problem = $state('')
  let form = $state({ name: '', address: '', port: 22 as number | null, user: '' })
  let keyFile = $state('') // the name of the one that the user picked
  let check = $state.raw<HostCheck>()
  let same = $state(false)
  let leaving = $state.raw<RemoteHost>()
  const ready = $derived(!!form.name.trim() && !!form.address.trim() && !!form.user.trim() && Number.isInteger(form.port) && form.port! >= 1 && form.port! <= 65535)
  const inUse = (kind: HostKind, name = '') => target?.kind === kind && (kind === 'ssh' ? target.name : target.distribution) === name

  onMount(() => {
    dialog.showModal()
    void read()
  })
  async function read() {
    list = await desktop().Targets().catch(() => ({ here: false, wsl: false, choices: [], error: '', saved: false, hosts: [], hosts_error: 'Desktop could not list the hosts.' }))
  }
  function pick(kind: HostKind | '', name: string) {
    dialog.close()
    select(kind, name)
  }
  async function go(next: typeof step) {
    step = next
    problem = ''
    same = false
    await tick()
    dialog.querySelector<HTMLElement>('[data-first]')?.focus()
  }
  // One request at a time. Undefined means that the dialog is gone.
  async function ask<T>(text: string, send: () => Promise<T>, failed: T) {
    busy = text
    problem = ''
    const answer = await send().catch(() => failed)
    busy = ''
    return dialog?.open ? answer : undefined
  }
  async function pickKey() {
    const file = await ask('', () => desktop().PickKeyFile(), { name: '', error: 'The file dialog did not open.' })
    problem = file?.error ?? ''
    keyFile = file?.name || keyFile
  }
  async function checkHost(event: SubmitEvent) {
    event.preventDefault()
    if (busy || !ready) return
    const request = { ...form, port: form.port!, key_file: !!keyFile }
    const answer = await ask('Reading the key of the host…', () => desktop().CheckHost(request), { error: 'Desktop could not check the host.', token: '', address: '', key_type: '', fingerprint: '' })
    if (!answer) return
    problem = answer.error
    if (answer.error) return
    check = answer
    void go('compare')
  }
  async function add(event: SubmitEvent) {
    event.preventDefault()
    if (busy || !same || !check) return
    const { token, fingerprint } = check
    const failed = await ask('Signing in…', () => desktop().AddHost(token, fingerprint), 'Desktop could not add the host.')
    if (failed === undefined) return
    if (failed) problem = failed
    else pick('ssh', form.name.trim())
  }
  async function remove() {
    const { name } = leaving!
    const failed = await ask('Removing…', () => desktop().RemoveHost(name), 'Desktop could not remove the host.')
    if (failed === undefined) return
    if (failed) {
      problem = failed
      return
    }
    removed(name)
    await read()
    void go('list')
  }
</script>

{#snippet choice(kind: HostKind, name: string, label: string, about: string)}
  <button class="choice" aria-current={inUse(kind, name) ? 'true' : undefined} onclick={() => pick(kind === 'linux' ? '' : kind, name)}>
    <Icon name="Host"/> <bdi>{label}</bdi>
    <small>{inUse(kind, name) ? 'In use as ' + target!.user : about}</small>
  </button>
{/snippet}
{#snippet notes()}
  {#if problem}<div class="notice error" role="alert"><p>{problem}</p></div>{/if}
  {#if busy}<p role="status">{busy}</p>{/if}
{/snippet}

<dialog bind:this={dialog} aria-labelledby="host-title" aria-busy={!list || !!busy} onclose={close}>
  <div class="dialog-title">
    <h2 id="host-title">{titles[step]}</h2>
    <button aria-label="Close" onclick={() => dialog.close()}><Icon name="Close"/></button>
  </div>
  {#if step === 'list'}
    <div class="dialog-body hosts">
      {#if !list}
        <p role="status">Reading hosts…</p>
      {:else}
        {#if list.here}<div class="choices">{@render choice('linux', '', 'This Computer', '')}</div>{/if}
        {#if list.wsl}
          <section aria-labelledby="wsl-title">
            <div class="group"><h3 id="wsl-title">WSL Distributions</h3>
              {#if list.saved}<button class="text-button" onclick={() => pick('', '')}>Use WSL Default</button>{/if}</div>
            {#if list.error}<div class="notice warning" role="alert">{list.error}</div>{/if}
            <div class="choices">{#each list.choices as name}{@render choice('wsl', name, name, '')}{/each}</div>
            {#if list.choices.length}<small>Selecting a stopped distribution starts it. Your WSL default does not change.</small>{/if}
          </section>
        {/if}
        <section aria-labelledby="remote-title">
          <div class="group"><h3 id="remote-title">Remote Hosts</h3>
            <button class="text-button" data-first onclick={() => go('add')}><Icon name="Add" size={14}/>Add Host</button></div>
          {#if list.hosts_error}<div class="notice warning" role="alert">{list.hosts_error}</div>{/if}
          <div class="choices">
            {#each list.hosts as h (h.name)}
              <div class="remote">
                {@render choice('ssh', h.name, h.name, h.user + '@' + h.address)}
                <button class="square" aria-label={'Remove ' + h.name} title={'Remove ' + h.name} onclick={() => { leaving = h; void go('remove') }}><Icon name="Remove" size={15}/></button>
              </div>
            {/each}
          </div>
          {#if !list.hosts.length && !list.hosts_error}<small>Desktop can manage Scuro on another Linux computer over SSH.</small>{/if}
        </section>
      {/if}
    </div>
  {:else if step === 'add'}
    <form onsubmit={checkHost}>
      <div class="dialog-body">
        <p class="intro">Scuro must be installed on the host, and the host must accept an SSH key of this computer.</p>
        <label class="field">Name<input data-first required maxlength="40" autocomplete="off" bind:value={form.name} readonly={!!busy}></label>
        <div class="address">
          <label class="field">Address<input required autocomplete="off" spellcheck="false" bind:value={form.address} readonly={!!busy}></label>
          <label class="field">Port<input type="number" min="1" max="65535" step="1" required bind:value={form.port} readonly={!!busy}></label>
        </div>
        <label class="field">Linux Account<input required autocomplete="off" spellcheck="false" bind:value={form.user} readonly={!!busy}></label>
        <div class="field" role="group" aria-labelledby="key-label"><span id="key-label">SSH Key</span>
          <div class="key"><bdi>{keyFile || 'SSH agent and default keys'}</bdi>
            {#if keyFile}<button type="button" disabled={!!busy} onclick={() => keyFile = ''}>Use Default Keys</button>{/if}
            <button type="button" disabled={!!busy} onclick={pickKey}>Choose Key File</button></div>
        </div>
        {@render notes()}
      </div>
      <div class="actions sticky">
        <button class="primary" disabled={!!busy || !ready}>Check Host</button>
        <button type="button" onclick={() => go('list')}>Back</button>
      </div>
    </form>
  {:else if step === 'compare' && check}
    <form onsubmit={add}>
      <dl>
        <dt>Host</dt><dd>{form.name.trim()}</dd>
        <dt>Address</dt><dd>{form.user.trim()}@{check.address}</dd>
        <dt>Key Type</dt><dd>{check.key_type}</dd>
        <dt>Fingerprint</dt><dd><CopyText text={check.fingerprint} what="Fingerprint" /></dd>
      </dl>
      <div class="dialog-body">
        <p>Compare this fingerprint with the one on the host, or ask the person who manages the host. If the fingerprints are different, do not add the host. Another computer could have answered in its place.</p>
        <label class="check"><input type="checkbox" data-first bind:checked={same} disabled={!!busy}> Both fingerprints are the same</label>
        {@render notes()}
      </div>
      <div class="actions sticky">
        <button class="primary" disabled={!!busy || !same}>Add Host</button>
        <button type="button" disabled={!!busy} onclick={() => go('add')}>Back</button>
      </div>
    </form>
  {:else if leaving}
    <div class="dialog-body">
      <p>Desktop forgets the address and the key of <strong>{leaving.name}</strong>. Nothing on the host changes, and its machines keep running.</p>
      {@render notes()}
    </div>
    <div class="actions sticky">
      <button class="danger" disabled={!!busy} onclick={remove}>Remove Host</button>
      <button data-first disabled={!!busy} onclick={() => go('list')}>Cancel</button>
    </div>
  {/if}
</dialog>

<style>
  .hosts { display: grid; gap: 14px; }
  .group { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
  .group h3 { margin: 0; padding: 0; }
  .group .text-button { display: flex; align-items: center; gap: 4px; padding-right: 0; }
  .intro { margin-bottom: 8px; }
  .choices { margin-top: 5px; }
  section > small { display: block; margin-top: 6px; color: var(--sub); }
  .remote { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 5px; }
  .remote .square { width: auto; }
  .address { display: grid; grid-template-columns: minmax(0, 1fr) 90px; gap: 10px; }
  .key { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 8px; font-weight: 400; }
  .key bdi { flex: 1; min-width: 12ch; overflow-wrap: anywhere; }
</style>
