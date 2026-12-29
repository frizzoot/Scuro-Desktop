<script lang="ts">
  import { onMount } from 'svelte'
  import Icon from './Icon.svelte'
  import { desktop, type VaultJob, type VaultJobResult } from './desktop'

  let { ref, close }: { ref: string, close: () => void } = $props()
  const backup = $derived(!!ref)
  let dialog: HTMLDialogElement
  let alive = true
  let job = $state<VaultJob>()
  let archive = $state('')
  let key = $state('')
  let withImage = $state(false)
  let error = $state('')
  let picking = $state(false)
  let running = $state(false)
  let stopping = $state(false)
  let result = $state<VaultJobResult>()

  onMount(() => {
    dialog.showModal()
    void prepare()
    return () => {
      alive = false
      if (job?.token) void desktop().CancelVaultJob(job.token).catch(() => {})
    }
  })

  async function prepare() {
    try {
      const prepared = await desktop().PrepareVaultJob(ref)
      if (alive) job = prepared
      else if (prepared.token) await desktop().CancelVaultJob(prepared.token)
    } catch {
      if (alive) error = 'Desktop could not prepare the vault operation.'
    }
  }

  async function pick(isKey: boolean) {
    if (!job?.token || picking || running) return
    picking = true
    error = ''
    try {
      const file = await desktop().PickVaultFile(job.token, isKey)
      if (!alive) return
      if (file.error) error = file.error
      else if (file.name) {
        if (isKey) key = file.name
        else archive = file.name
      }
    } catch {
      if (alive) error = 'Desktop could not open the file dialog.'
    } finally {
      if (alive) picking = false
    }
  }

  async function run() {
    if (!job?.token || !key || !archive || error || picking || running || result) return
    error = ''
    running = true
    try {
      result = await desktop().RunVaultJob(job.token, backup && withImage)
    } catch {
      result = { status: 'unknown', message: backup
        ? 'Desktop lost the reply from Scuro. Check the backup destination before retrying.'
        : 'Desktop lost the reply from Scuro. Verification could not be confirmed.' }
    } finally {
      running = stopping = false
    }
  }

  async function cancel() {
    if (!job?.token || stopping || !running) return
    stopping = true
    try {
      await desktop().CancelVaultJob(job.token)
    } catch {
      if (running) {
        stopping = false
        error = 'Desktop could not request cancellation. Try again.'
      }
    }
  }

  function escape(event: Event) {
    if (running || picking) event.preventDefault()
    if (running) void cancel()
  }
</script>

<dialog bind:this={dialog} aria-labelledby="vault-job-title" onclose={close} oncancel={escape}>
  <div class="dialog-title">
    <h2 id="vault-job-title">{backup ? 'Back Up Vault' : 'Verify Backup'}{job?.name ? ' · ' + job.name : ''}</h2>
    <button aria-label="Close" disabled={running || picking} onclick={() => dialog.close()}><Icon name="Close" /></button>
  </div>
  {#if backup}
    <p>Use the public recovery key to back up this sealed vault. Keep the private key separate from the backup. Choose a new destination file.</p>
  {:else}
    <p>Choose an archive and its private recovery key. Scuro checks the archive and key. Testing unlock requires restoring and starting the vault.</p>
    {#if job?.distribution}
      <p>Keep the private key on the Linux filesystem of {job.distribution} with mode <code>600</code> or <code>400</code>. In the file picker, browse to <code>{'\\\\wsl.localhost\\' + job.distribution + '\\home'}</code>.</p>
    {:else}
      <p>The private key must have no group or other permissions. Use mode <code>600</code> or <code>400</code>.</p>
    {/if}
  {/if}
  {#if job?.error || error}<div class="notice warning" role="alert">{job?.error || error}</div>{/if}
  {#if job?.token}
    <div class="files">
      <div>
        <button disabled={picking || running || !!result} onclick={() => pick(false)}>{backup ? 'Choose Destination' : 'Choose Archive'}</button>
        <span>{archive || 'No file selected'}</span>
      </div>
      <div>
        <button disabled={picking || running || !!result} onclick={() => pick(true)}>Choose {backup ? 'Public' : 'Private'} Key</button>
        <span>{key || 'No key selected'}</span>
      </div>
    </div>
    {#if backup}
      <label class="check"><input type="checkbox" bind:checked={withImage} disabled={running || !!result} /> Also save the matching image as a separate <code>.image</code> file</label>
    {/if}
  {/if}
  <p class="vault-note">Use the Scuro CLI in a terminal to restore. A restored sealed vault still needs its original image build, kernel, and policy. Minimum release requirements still apply.</p>
  {#if result}
    <div role="status" class={['notice', result.status !== 'done' && 'warning']}>
      {result.message}
      {#if backup && withImage && result.status === 'done'} The matching image was saved as <code>{archive}.image</code>.{/if}
    </div>
  {/if}
  <div class="actions sticky">
    {#if running}
      <small role="status">{stopping ? 'Stopping…' : backup ? 'Backing up vault…' : 'Verifying archive…'}</small>
      <button disabled={stopping} onclick={cancel}>Cancel</button>
    {:else if result || job?.error}
      <button onclick={() => dialog.close()}>Close</button>
    {:else}
      <button class="primary" disabled={!key || !archive || !!error || picking} onclick={run}>{backup ? 'Save Backup' : 'Verify Backup'}</button>
      <button disabled={picking} onclick={() => dialog.close()}>Cancel</button>
    {/if}
  </div>
</dialog>

<style>
  .files { display: grid; gap: .6rem; margin-block: 1rem; }
  .files div { display: flex; flex-wrap: wrap; gap: .5rem; align-items: center; }
  .files span, .notice, .vault-note { overflow-wrap: anywhere; }
  .check { display: block; }
</style>
