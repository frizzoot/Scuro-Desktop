<script lang="ts">
  import { onMount } from 'svelte'
  import CopyText from './CopyText.svelte'
  import Icon from './Icon.svelte'
  import RemoteTag from './RemoteTag.svelte'
  import { desktop, toClipboard, type VaultJob, type VaultJobResult } from './desktop'

  let { ref, close }: { ref: string, close: () => void } = $props()
  const backup = $derived(!!ref)
  let dialog: HTMLDialogElement
  let alive = true
  let job = $state<VaultJob>()
  let archive = $state('')
  const archiveName = $derived(archive.split(/[\\/]/).at(-1) ?? archive)
  let key = $state('')
  let withImage = $state(false)
  let error = $state('')
  let picking = $state(false)
  let running = $state(false)
  let stopping = $state(false)
  let result = $state<VaultJobResult>()
  let copyStatus = $state('')
  const diagnostic = $derived(result?.message || job?.error || error)
  const canCopy = $derived(result?.status === 'rejected' || result?.status === 'partial' || result?.status === 'unknown')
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
    error = copyStatus = ''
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
    error = copyStatus = ''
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

  async function copyDetails() {
    const text = diagnostic
    const copied = await toClipboard(text)
    if (diagnostic === text) copyStatus = copied ? 'Copied' : 'Copy failed'
  }

  function escape(event: Event) {
    if (running || picking) event.preventDefault()
    if (running) void cancel()
  }
</script>

<dialog class="vault-job" bind:this={dialog} aria-labelledby="vault-job-title" onclose={close} oncancel={escape}>
  <div class="dialog-title">
    <h2 id="vault-job-title">{backup ? 'Back Up Vault' : 'Verify Backup'}{job?.name ? ' · ' + job.name : ''}</h2>
    <RemoteTag/>
    <button aria-label="Close" disabled={running || picking} onclick={() => dialog.close()}><Icon name="Close" /></button>
  </div>

  <div class="dialog-body" aria-busy={running}>
    {#if job?.token}
      <div class="files">
        <div class="fields file-row">
          <div class="file-details">
            <strong>{backup ? 'Backup destination' : 'Backup archive'}</strong>
            <span class={archive && 'path'} id="vault-archive-selection" title={archive || undefined}>{archiveName || (backup ? 'No destination selected' : 'No archive selected')}</span>
          </div>
          <button aria-describedby="vault-archive-selection" disabled={picking || running || !!result} onclick={() => pick(false)}>
            {backup ? 'Choose Destination' : 'Choose Archive'}
          </button>
        </div>
        <div class="fields file-row">
          <div class="file-details">
            <strong>{backup ? 'Public recovery key' : 'Private recovery key'}</strong>
            <span class={key && 'path'} id="vault-key-selection" title={key || undefined}>{key || 'No key selected'}</span>
          </div>
          <button aria-describedby="vault-key-selection" disabled={picking || running || !!result} onclick={() => pick(true)}>
            Choose {backup ? 'Public' : 'Private'} Key
          </button>
        </div>
      </div>

      {#if backup}
        <label class="check">
          <input type="checkbox" bind:checked={withImage} disabled={running || !!result} />
          <span>Also save the matching image</span>
        </label>
      {/if}
    {/if}

  </div>

  <section class="notification" aria-label={backup ? 'Backup status' : 'Verification status'}>
    {#if result}
      <div role={result.status === 'rejected' || result.status === 'unknown' ? 'alert' : 'status'}
           class={['notice message outcome', result.status === 'rejected' ? 'error' : result.status !== 'done' && 'warning']}>
        <Icon name={result.status === 'done' ? 'Check' : 'Warning'} size={17} />
        <div class="outcome-content">
          <div class="outcome-title">
            <strong>{(backup ? backupTitles : verificationTitles)[result.status]}</strong>
            {#if canCopy && !expectedFingerprint}
              <button class="text-button copy-details" onclick={copyDetails}>Copy details</button>
            {/if}
          </div>
          {#if expectedFingerprint}
            <p>This backup requires a different private recovery key.</p>
            <p class="fingerprint">Expected public key fingerprint <code>{expectedFingerprint}</code></p>
          {:else if result.status === 'done'}
            {#if backup && withImage}
              <p class="summary-text" title={archive + '.image'}>Matching image saved as <code>{archiveName}.image</code>.</p>
            {:else if backup}
              <p>Use <strong>Verify Backup</strong> in Assets › Vaults to check this archive.</p>
            {:else}
              <p>The archive and key match. Restore in a terminal to test unlock.</p>
            {/if}
          {:else if diagnostic && (result.status !== 'cancelled' || diagnostic === 'Cancelled before Scuro started.')}
            <p class="summary-text" title={diagnostic}>{diagnostic}</p>
          {/if}
        </div>
      </div>
    {:else if diagnostic}
      <div class="notice error message outcome" role="alert">
        <Icon name="Warning" size={17} />
        <div class="outcome-content">
          <div class="outcome-title">
            <strong>{job?.error ? 'Vault operation unavailable' : 'Could not complete the request'}</strong>
            <button class="text-button copy-details" onclick={copyDetails}>Copy details</button>
          </div>
          <p class="summary-text" title={diagnostic}>{diagnostic}</p>
        </div>
      </div>
    {:else if running}
      <div class="notice message" role="status">{stopping ? 'Stopping…' : backup ? 'Backing up vault…' : 'Verifying archive…'}</div>
    {:else if backup}
      <div class="help">
        <p>Choose a new destination file and the public recovery key.</p>
        <p>Keep the private key separate from the backup.</p>
      </div>
    {:else if job?.token}
      <div class="help">
        {#if wslHome}
          <p>To find your private key, paste this WSL path into the Windows file picker's address bar.</p>
          <div class="location" title={wslHome}><CopyText text={wslHome} what="WSL directory path" /></div>
        {/if}
        <p>Set the private key's file permissions to <code>600</code> or <code>400</code>.</p>
      </div>
    {/if}
  </section>

  <div class="actions footer">
    <small class="copy-status" role="status">{copyStatus}</small>
    {#if result || job?.error}
      <button class="primary" onclick={() => dialog.close()}>Close</button>
    {:else}
      <button disabled={picking || stopping} onclick={() => running ? cancel() : dialog.close()}>Cancel</button>
      <button class="primary" disabled={!key || !archive || !!error || picking || running} onclick={run}>{backup ? 'Save Backup' : 'Verify Backup'}</button>
    {/if}
  </div>
</dialog>

<style>
  .vault-job { --inset: 16px; --tall: 365px; width: min(540px, 94%); }
  .vault-job[open] {
    display: grid;
    grid-template-rows: auto auto 112px auto;
    overflow: clip;
  }
  .dialog-body { display: grid; gap: 6px; padding-block: 6px; }
  p { margin: 0; }
  .file-row {
    display: grid;
    grid-template-columns: minmax(0, 1fr) min(10rem, 48%);
    align-items: center;
    gap: 4px 12px;
    margin: 0;
    padding-block: 5px;
  }
  .file-row + .file-row { border-top: 1px solid var(--line); }
  .file-details, .help { display: grid; gap: 3px; }
  .file-details { min-width: 0; }
  .file-details span, .help { color: var(--sub); font-size: 13px; }
  .path, .location { font-family: var(--mono); }
  .path, .location :global(bdi) { overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
  .file-details .path { color: var(--ink); font-size: 12px; }
  .location { background: var(--field); padding: 3px 8px; font-size: 12px; }
  .location :global(.copy-text) { display: flex; flex-wrap: nowrap; }
  .check { display: flex; align-items: center; gap: 8px; border-top: 1px solid var(--line); margin: 0; padding-top: 6px; }
  .check input { margin: 0; }
  .notification { border-top: 1px solid var(--edge); padding: 8px var(--inset); }
  .message { margin: 0; padding: 8px 10px; }
  .outcome { display: grid; grid-template-columns: 17px minmax(0, 1fr); gap: 8px; }
  .outcome :global(svg) { margin-top: 1px; color: var(--good); }
  .outcome.error :global(svg) { color: var(--bad); }
  .outcome.warning :global(svg) { color: var(--warn); }
  .outcome-title { display: flex; align-items: baseline; justify-content: space-between; gap: 8px; margin-bottom: 3px; }
  .copy-details { flex: none; padding: 0; font-size: 12px; text-decoration: underline; }
  .summary-text { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; overflow: hidden; }
  .fingerprint { margin-top: 4px; font-size: 13px; }
  .fingerprint code { display: block; }
  .footer { margin: 0; padding: 8px var(--inset); border-top: 1px solid var(--edge); }
  .footer .primary { min-inline-size: 8rem; }
  .copy-status { margin-right: auto; }
  @media (max-height: 420px) {
    .vault-job { --top: 12px; max-height: calc(100vh - 24px); }
  }
</style>
