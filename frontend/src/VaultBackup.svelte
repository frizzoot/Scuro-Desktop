<script lang="ts">
  import { onMount } from 'svelte'
  import CopyText from './CopyText.svelte'
  import Icon from './Icon.svelte'
  import { desktop, type VaultJob, type VaultJobResult } from './desktop'

  let { ref, close }: { ref: string, close: () => void } = $props()
  const backup = $derived(!!ref)
  let dialog: HTMLDialogElement
  let alive = true
  let job = $state<VaultJob>()
  let archive = $state('')
  const archiveName = $derived(archive.split(/[\\/]/).at(-1) ?? archive)
  const archiveDirectory = $derived(archive.slice(0, archive.length - archiveName.length))
  let key = $state('')
  let withImage = $state(false)
  let error = $state('')
  let picking = $state(false)
  let running = $state(false)
  let stopping = $state(false)
  let result = $state<VaultJobResult>()
  const verificationTitles = {
    done: 'Backup verified',
    rejected: 'Verification failed',
    cancelled: 'Verification cancelled',
    unknown: 'Verification inconclusive',
    partial: 'Verification incomplete',
  }
  const backupTitles = {
    done: 'Vault backup saved',
    partial: 'Vault backup saved · image export failed',
    cancelled: 'Backup cancelled',
    rejected: 'Backup failed',
    unknown: 'Backup status unknown',
  }
  // The status comes from the runner. The CLI diagnostic explains a known
  // wrong-key failure and supplies the fingerprint of the expected key.
  const expectedFingerprint = $derived(!backup && result?.status === 'rejected'
    ? result.message.match(/\bthis backup was made for the public recovery key with fingerprint ([a-f0-9]{32})\b/i)?.[1]
    : undefined)
  const wslHome = $derived(job?.distribution ? '\\\\wsl.localhost\\' + job.distribution + '\\home' : '')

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

<dialog class="vault-job" bind:this={dialog} aria-labelledby="vault-job-title" onclose={close} oncancel={escape}>
  <div class="dialog-title">
    <h2 id="vault-job-title">{backup ? 'Back Up Vault' : 'Verify Backup'}{job?.name ? ' · ' + job.name : ''}</h2>
    <button aria-label="Close" disabled={running || picking} onclick={() => dialog.close()}><Icon name="Close" /></button>
  </div>

  <div class="dialog-body" aria-busy={running}>
    <p>{backup ? 'Save a copy of this sealed vault with a public recovery key.' : 'Check a vault backup with its private recovery key.'}</p>
    {#if job?.token}
      <div class="files">
        <div class="fields file-row">
          <div class="file-details">
            <strong>{backup ? 'Backup destination' : 'Backup archive'}</strong>
            <span class={archive && 'path'} id="vault-archive-selection">{archiveName || (backup ? 'No destination selected' : 'No archive selected')}</span>
          </div>
          <button aria-describedby={archiveDirectory ? 'vault-archive-selection vault-archive-location' : 'vault-archive-selection'} disabled={picking || running || !!result} onclick={() => pick(false)}>
            {backup ? 'Choose Destination' : 'Choose Archive'}
          </button>
          {#if archiveDirectory}
            <small class="path file-location" id="vault-archive-location">{archiveDirectory}</small>
          {/if}
        </div>
        <div class="fields file-row">
          <div class="file-details">
            <strong>{backup ? 'Public recovery key' : 'Private recovery key'}</strong>
            <span class={key && 'path'} id="vault-key-selection">{key || 'No key selected'}</span>
          </div>
          <button aria-describedby="vault-key-selection" disabled={picking || running || !!result} onclick={() => pick(true)}>
            Choose {backup ? 'Public' : 'Private'} Key
          </button>
        </div>
      </div>

      {#if backup}
        <label class="check">
          <input type="checkbox" bind:checked={withImage} disabled={running || !!result} />
          <span><strong>Also save the matching image</strong><small>Scuro saves it beside the backup as a separate <code>.image</code> file.</small></span>
        </label>
      {/if}
    {/if}

    <details class="restore">
      <summary>Restore requirements</summary>
      <p>Use the Scuro CLI in a terminal to restore and test unlock. A sealed vault needs its original image build, kernel, and policy. Minimum release requirements still apply.</p>
    </details>
  </div>

  <section class="notification" aria-label={backup ? 'Backup status' : 'Verification status'}>
    {#if result}
      <div role={result.status === 'rejected' || result.status === 'unknown' ? 'alert' : 'status'}
           class={['notice message outcome', result.status === 'rejected' ? 'error' : result.status !== 'done' && 'warning']}>
        <Icon name={result.status === 'done' ? 'Check' : 'Warning'} size={17} />
        <div>
          <strong>{(backup ? backupTitles : verificationTitles)[result.status]}</strong>
          {#if expectedFingerprint}
            <p>This backup requires a different private recovery key.</p>
            <p class="fingerprint">Expected public key fingerprint <code>{expectedFingerprint}</code></p>
          {:else if result.status === 'done'}
            {#if backup && withImage}
              <p>Matching image saved as <code>{archiveName}.image</code>.</p>
            {:else if backup}
              <p>Use <strong>Verify Backup</strong> in Assets › Vaults to check this archive.</p>
            {:else}
              <p>The archive is readable and matches the selected private recovery key.</p>
            {/if}
          {:else if result.status !== 'cancelled' || result.message === 'Cancelled before Scuro started.'}
            <p>{result.message}</p>
          {/if}
        </div>
      </div>
    {:else if job?.error || error}
      <div class="notice error message" role="alert">{job?.error || error}</div>
    {:else if running}
      <div class="notice message" role="status">{stopping ? 'Stopping…' : backup ? 'Backing up vault…' : 'Verifying archive…'}</div>
    {:else if backup}
      <div class="help">
        <p>In the save dialog, open the destination folder and enter a new file name.</p>
        <p>Keep the private recovery key separate from the backup.</p>
      </div>
    {:else if job?.token}
      <div class="help">
        {#if wslHome}
          <p>Choose the private key from <strong>{job.distribution}</strong>'s Linux filesystem. Paste this path into the Windows file picker's address bar.</p>
          <div class="location"><CopyText text={wslHome} what="WSL folder path" /></div>
        {/if}
        <p>Set the private key's file permissions to <code>600</code> or <code>400</code>.</p>
      </div>
    {/if}
  </section>

  <div class="actions footer">
    {#if result || job?.error}
      <button class="primary" onclick={() => dialog.close()}>Close</button>
    {:else}
      <button disabled={picking || stopping} onclick={() => running ? cancel() : dialog.close()}>Cancel</button>
      <button class="primary" disabled={!key || !archive || !!error || picking || running} onclick={run}>{backup ? 'Save Backup' : 'Verify Backup'}</button>
    {/if}
  </div>
</dialog>

<style>
  .vault-job { --inset: 16px; --tall: 500px; }
  .vault-job[open] {
    display: grid;
    grid-template-rows: auto minmax(0, 1fr) auto auto;
    block-size: min(var(--tall), calc(100vh - var(--top) - 20px));
    overflow: hidden;
  }
  .dialog-body {
    display: grid;
    align-content: start;
    gap: 12px;
    padding-block: 12px;
    overflow: auto;
    scrollbar-gutter: stable;
  }
  p { margin: 0; }
  .files { border-block: 1px solid var(--line); }
  .file-row {
    display: grid;
    grid-template-columns: minmax(0, 1fr) min(10rem, 48%);
    align-items: start;
    gap: 12px;
    margin: 0;
    padding-block: 10px;
  }
  .file-row + .file-row { border-top: 1px solid var(--line); }
  .file-details, .help, .check span { display: grid; gap: 4px; }
  .file-details span, .help, .check small { color: var(--sub); font-size: 13px; }
  .path, .location { font-family: var(--mono); overflow-wrap: anywhere; }
  .file-details .path { color: var(--ink); font-size: 12px; }
  .file-location { grid-column: 1 / -1; color: var(--sub); margin-top: -8px; }
  .location { background: var(--field); padding: 5px 8px; font-size: 12px; }
  .location :global(.copy-text) { max-width: 100%; }
  .check { display: flex; align-items: start; gap: 8px; }
  .check input { margin: 3px 0 0; }
  .notification {
    block-size: clamp(110px, 25vh, 140px);
    border-top: 1px solid var(--edge);
    padding: 10px var(--inset);
    overflow: auto;
    scrollbar-gutter: stable;
  }
  .message { margin: 0; }
  .outcome { display: grid; grid-template-columns: 17px minmax(0, 1fr); gap: 8px; }
  .outcome :global(svg) { margin-top: 1px; color: var(--good); }
  .outcome.error :global(svg) { color: var(--bad); }
  .outcome.warning :global(svg) { color: var(--warn); }
  .outcome strong + p, .outcome p + p { margin-top: 4px; }
  .fingerprint { font-size: 13px; }
  .fingerprint code { display: block; overflow-wrap: anywhere; }
  summary { cursor: pointer; color: var(--sub); }
  .restore p { margin-top: 6px; }
  .footer { margin: 0; padding: 8px var(--inset); border-top: 1px solid var(--edge); }
  .footer .primary { min-inline-size: 8rem; }
</style>
