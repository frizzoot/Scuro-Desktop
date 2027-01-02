<script lang="ts">
  import { onMount, tick, untrack, type Snippet } from 'svelte'
  import { desktop, size, type CopyRequest, type Machine, type Operation, type Outcome, type Picked } from './desktop'

  // One copy between this PC and a machine. Where the files come from is on
  // the left, and where they go is on the right.
  let { m, way, transfer, copy, close, news }: {
    m: Machine, way: string, transfer?: Operation, close: () => void, news: Snippet,
    copy: (m: Machine, request: CopyRequest, text: string) => Promise<Outcome | undefined>,
  } = $props()
  const name = $derived(m.label || m.name)
  const ssh = untrack(() => way === 'ssh')
  const running = $derived(!!transfer && !transfer.outcome)
  let alive = true
  let from = $state(false) // from the machine
  let sources = $state<Picked>()
  let place = $state<Picked>()
  let folder = $state(ssh ? '~/' : '')
  let file = $state(ssh ? '~/' : '')
  let picking = $state(false)
  let problem = $state('')
  const picked = $derived(from ? place : sources)
  const path = $derived((from ? file : folder).trim())
  const ready = $derived(!!picked && !!path && !(from && path === '~/'))
  const total = (p: Picked) => (p.files === 1 ? '1 file' : p.files.toLocaleString() + ' files') + ', ' + size(p.bytes)
  onMount(() => () => { alive = false })

  // The path of the file stays in Go. The system dialog gives it to Desktop.
  async function pick(open: () => Promise<Picked>) {
    if (picking) return
    const receives = from
    picking = true
    problem = ''
    const next = await open().catch(() => ({ error: 'Desktop could not read the selection. Try again.' }) as Picked)
    if (!alive) return
    picking = false
    if (next.error) problem = next.error
    else if (!next.cancelled && receives) place = next
    else if (!next.cancelled) sources = next
  }
  async function submit(event: SubmitEvent) {
    event.preventDefault()
    if (running || picking || !ready) return
    problem = ''
    const text = from ? `Copying ${path} from ${name}…` : `Copying ${total(sources!)} to ${name}…`
    const outcome = await copy(m, { ref: m.ref, from, path, pick: picked!.ref }, text)
    if (!alive || !outcome) return
    if (outcome.pick) sources = outcome.pick
    if (outcome.status === 'done') {
      close()
      await tick()
    }
  }
</script>

{#snippet pc()}
  {#if from}
    <div class="actions"><button type="button" disabled={running || picking} onclick={() => pick(() => desktop().PickCopyPlace())}>Choose Folder</button></div>
    <p class="picked">{place ? place.path : 'No folder chosen'}</p>
    <small>Each copy goes into a new folder there, so nothing on this PC is replaced.</small>
  {:else}
    <div class="actions">
      <button type="button" disabled={running || picking} onclick={() => pick(() => desktop().PickCopyFiles())}>Choose Files</button>
      <button type="button" disabled={running || picking} onclick={() => pick(() => desktop().PickCopyFolder())}>Choose Folder</button>
    </div>
    {#if sources}
      <p class="picked">{sources.names.join(', ')}{sources.more ? ' and ' + sources.more + ' more' : ''}</p>
      <strong>{total(sources)}</strong>
      <small>From {sources.path}</small>
      {#if sources.online}<small>{sources.online === 1 ? '1 file is' : sources.online + ' files are'} stored only online. If the copy fails, open {sources.online === 1 ? 'it' : 'them'} in Windows first.</small>{/if}
    {:else}
      <p class="picked">Nothing chosen</p>
    {/if}
  {/if}
{/snippet}
{#snippet machine()}
  {#if from}
    <label class="field">File or Directory<input bind:value={file} placeholder={ssh ? '' : '/path/to/file'} maxlength="1024" autocomplete="off" spellcheck="false" readonly={running}></label>
    <small>{ssh ? '~ is the home directory of your account in the machine. ' : ''}Treat files from a machine with care before you open them.</small>
  {:else}
    <label class="field">Directory<input bind:value={folder} placeholder={ssh ? '' : '/path/to/directory'} maxlength="1024" autocomplete="off" spellcheck="false" readonly={running}></label>
    <small>{ssh ? '~ is the home directory of your account in the machine. The files belong to that account.' : 'The files belong to the account that runs the programs of the machine. In a Debian machine, that is root.'}</small>
    <small>A file with the same name in this directory is replaced.</small>
  {/if}
{/snippet}

<h3 tabindex="-1" {@attach title => title.focus()}>Copy Files</h3>
<form class="copy" onsubmit={submit}>
  <div class="tabs">
    {#each [false, true] as way}
      <button type="button" aria-pressed={from === way} disabled={running || picking} onclick={() => { from = way; problem = '' }}>{way ? 'From the Machine' : 'To the Machine'}</button>
    {/each}
  </div>
  <div class="columns" aria-busy={picking || running}>
    <fieldset class="dialog-body"><legend>{from ? name : 'This PC'}</legend>{#if from}{@render machine()}{:else}{@render pc()}{/if}</fieldset>
    <fieldset class="dialog-body"><legend>{from ? 'This PC' : name}</legend>{#if from}{@render pc()}{:else}{@render machine()}{/if}</fieldset>
  </div>
  <div class="actions sticky">
    {@render news()}
    {#if problem}<div class="notice warning" role="alert">{problem}</div>{/if}
    <button class="primary" disabled={running || picking || !ready}>Copy Files</button>
    <button type="button" onclick={close}>{running ? 'Back to Details' : 'Cancel'}</button>
    {#if running && transfer!.name !== m.name}<small>Another copy is not finished.</small>{/if}
  </div>
</form>
