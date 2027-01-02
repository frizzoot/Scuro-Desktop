<script lang="ts">
  import { onMount } from 'svelte'
  import CopyText from './CopyText.svelte'
  import Icon from './Icon.svelte'
  import RemoteTag from './RemoteTag.svelte'
  import { archiveDate, desktop, memory, rebuildResult, translated, upgradeName, upgradeSteps, type Launch, type Overview, type RebuildReview } from './desktop'

  // The review of a new build of an image that the isolated builder of Scuro made.
  let { image, host, data, refresh, restart, buildFromFile, close }: {
    image: string,
    host: string, // the host and its user
    data: Overview,
    refresh: () => Promise<void>,
    restart?: { label: string, run: () => void }, // the running machine that needs the new build
    buildFromFile?: () => void, // for an image without a recipe
    close: () => void,
  } = $props()

  let dialog: HTMLDialogElement
  let alive = true
  let request = 0
  let busy = $state('')
  let problem = $state('')
  let review = $state<RebuildReview>()
  let newer = $state(false) // take the packages from the newer archive
  let agreed = $state(false)
  let launch = $state<Launch>()
  let used = $state(false) // a review starts one terminal
  let before = $state.raw<{ host: string, ref: string }>()
  let refreshing = $state(false)

  const rebuild = $derived(review?.image.rebuild)
  const changes = $derived(rebuild?.changes)
  const blocked = $derived(rebuild?.state === 'blocked')
  const current = $derived(!!review && review.image.state !== 'outdated')
  const waits = $derived(review?.image.waits_for?.length ? upgradeSteps({ ...review.image, reason: '', note: '' }, [], data.machines) : [])
  const ready = $derived(!!review?.can_run && !used && (rebuild?.state !== 'needs_review' || agreed))
  const launched = $derived(used && !!launch && !launch.error)
  const result = $derived(launched ? rebuildResult(data, image, host, before) : 'waiting')
  // A rebuild takes the kernel that is installed now.
  const oldKernel = $derived(data.upgrades?.items.some(u => u.component === 'kernel' && u.name === 'cpu' && u.state === 'outdated'))
  // The machines that still need something after the new build.
  const left = $derived(data.upgrades?.items.filter(u => u.component === 'machines' && u.state === 'outdated' && data.machines?.some(m => m.name === u.name && m.image === image)))
  const names = $derived(rebuild?.used_by?.map(n => data.machines?.find(m => m.name === n)?.label || n) ?? [])
  const status = $derived(busy || (!review ? '' : launched ? (result === 'new' ? image + ' has a new build.' : 'Waiting for the build in the terminal…')
    : used ? 'Review the rebuild again to retry.'
    : ready ? 'Ready to build in a terminal.'
    : current ? 'Nothing to build.'
    : review.can_run ? 'Compare the rebuild, then confirm it.'
    : 'Solve the problems above before the build.'))

  onMount(() => {
    dialog.showModal()
    void load()
    return () => { alive = false; request++ }
  })

  async function load() {
    const mine = ++request
    busy = review ? 'Checking again…' : 'Comparing the image with this Scuro…'
    problem = ''
    const next = await desktop().PreviewRebuild(image, newer)
      .catch(() => ({ error: 'Desktop could not read the review. Try again.' }) as RebuildReview)
    if (!alive || mine !== request) return
    busy = ''
    launch = undefined
    agreed = used = false
    review = next.error ? undefined : next
    problem = next.error
  }

  async function open(what: 'OpenKeySetup' | 'OpenRebuild') {
    if (!review || busy || what === 'OpenRebuild' && !ready) return
    const mine = ++request
    if (what === 'OpenRebuild') {
      const old = data.inventory?.images?.find(x => x.name === image)
      before = old && { host, ref: old.ref }
      used = true
    }
    busy = 'Opening a terminal…'
    launch = undefined
    const opened = await desktop()[what](review.token).catch(() => ({ error: 'The terminal did not open.', command: '' }))
    if (!alive || mine !== request) return
    busy = ''
    launch = opened
  }

  async function check() {
    refreshing = true
    await refresh()
    if (alive) refreshing = false
  }
</script>

<dialog class="wide" bind:this={dialog} aria-labelledby="rebuild-title" aria-busy={!!busy || refreshing} onclose={close}>
  <div class="dialog-title">
    <h2 id="rebuild-title">Review Rebuild: {image}</h2>
    <RemoteTag/>
    <button aria-label="Close" onclick={() => dialog.close()}><Icon name="Close"/></button>
  </div>
  {#if problem}
    <div class="dialog-body"><div class="notice warning" role="alert">{problem}</div></div>
  {/if}
  {#if review && rebuild}
    <div class="columns">
      <div class="dialog-body">
        <h3>What Changes</h3>
        <dl>
          <dt>Installed Build</dt><dd>{review.image.installed || '—'}{#if review.image.reason}<br><small>{review.image.reason}</small>{/if}</dd>
          {#if rebuild.recipe}<dt>Recipe</dt><dd>{rebuild.recipe}</dd>{/if}
          {#if changes}
            <dt>Kernel</dt>
            <dd>
              {#if !changes.kernel.new}Not available
              {:else if changes.kernel.changes && changes.kernel.installed && changes.kernel.installed !== changes.kernel.new}
                <span class="versions"><span class="sr">Installed</span><span>{changes.kernel.installed}</span><Icon name="Arrow" size={14}/><span class="sr">New</span><span>{changes.kernel.new}</span></span>
              {:else}{changes.kernel.new} <small class="value">{changes.kernel.changes ? 'Another build' : 'Stays the same'}</small>{/if}
            </dd>
            <dt>Guest Agent</dt><dd>From the installed Scuro <small class="value">{changes.agent_changes ? 'Changes' : 'Stays the same'}</small></dd>
            <dt>Debian</dt><dd>{changes.debian}{rebuild.snapshot ? ', archive of ' + archiveDate(rebuild.snapshot) : ''}{#if changes.packages_known} <small class="value">{rebuild.new_packages ? 'Changes' : 'Stays the same'}</small>{/if}</dd>
            {#if changes.programs}<dt>Programs</dt><dd>{translated(changes.programs)}</dd>{/if}
            {#if changes.added?.length}<dt>Added</dt><dd>{changes.added.join(', ')}</dd>{/if}
            {#if changes.removed?.length}<dt>Removed</dt><dd>{changes.removed.join(', ')}</dd>{/if}
            <dt>Packages ({changes.packages?.length ?? 0})</dt><dd>{changes.packages?.join(', ') || 'None'}</dd>
          {/if}
        </dl>
        {#if rebuild.newer_snapshot || rebuild.new_packages}
          <label class="check">
            <input type="checkbox" bind:checked={newer} disabled={!!busy || launched} onchange={load}>
            Use the newer packages of {archiveDate(rebuild.newer_snapshot || rebuild.snapshot)}
          </label>
        {/if}
      </div>

      <div class="dialog-body">
        {#if changes}
          <h3>How It Is Built</h3>
          <dl>
            {#if host}<dt>Host</dt><dd>{host}</dd>{/if}
            <dt>Builder</dt><dd>A temporary machine with {changes.builder.vcpus} vCPUs, {memory(changes.builder.memory_mib)} memory and a {memory(changes.builder.vault_mib)} encrypted vault</dd>
            <dt>Network</dt><dd>{changes.builder.reads?.length ? 'Only reads from ' + changes.builder.reads.join(' and ') : 'None'}</dd>
            <dt>Signing Key</dt><dd>{rebuild.signer ? rebuild.signer.slice(0, 16) + '…' : '—'}</dd>
            <dt>Used By</dt><dd>{names.join(', ') || 'No machine'}</dd>
          </dl>
        {/if}

        {#if blocked}
          <div class="notice error" role="alert">
            <strong>This rebuild is not possible now</strong>
            {#each rebuild.problems ?? [] as text}<p>{text}</p>{/each}
            {#if review.key_status}
              {#if review.key_status.can_open}
                <div class="actions"><button disabled={!!busy} onclick={() => open('OpenKeySetup')}><Icon name="Terminal" size={16}/>Open Key Setup in Terminal</button></div>
              {:else if review.key_status.next_command}<CopyText text={review.key_status.next_command} what="Command" />{/if}
            {:else if !changes && buildFromFile}
              <div class="actions"><button onclick={buildFromFile}><Icon name="Policies" size={16}/>Build From a Spec File…</button></div>
            {/if}
          </div>
        {:else if current}
          <div class="notice"><strong>This image is current</strong>{#if rebuild.newer_snapshot}<p>You can still build it again with the newer packages.</p>{/if}</div>
        {:else if rebuild.state === 'needs_review' && !launched}
          <div class="notice warning">
            <strong>Compare this rebuild first</strong>
            {#each rebuild.problems ?? [] as text}<p>{text}</p>{/each}
            <p>Scuro cannot confirm that the installed image came from this recipe. The new build replaces it.</p>
            <label class="check"><input type="checkbox" bind:checked={agreed} disabled={!!busy || used}>I compared the recipe and the packages</label>
          </div>
        {/if}
        {#if waits.length}<div class="notice warning" role="alert">{#each waits as text}<p>{text}</p>{/each}</div>{/if}
        {#if review.old_services}
          <div class="notice error" role="alert"><strong>The Scuro services are older than the programs</strong><p>Restart them first. Upgrades on Host shows how.</p></div>
        {:else if oldKernel && review.can_run && !launched}
          <div class="notice">Scuro has a newer CPU kernel. Select Open Upgrade in Upgrades first, so that the new build gets it.</div>
        {/if}
        {#if review.shortfall.length}
          <div class="notice error" role="alert"><strong>Host limits block the builder</strong>{#each review.shortfall as text}<p>{text}</p>{/each}</div>
        {/if}
        {#if review.warning}<div class="notice warning">{review.warning}</div>{/if}
        {#if launch?.error}
          <div class="notice warning" role="alert">{launch.error}{#if launch.command}<br><CopyText text={launch.command} what="Command" />{/if}</div>
        {/if}

        {#if launched}
          <div class="notice" role="status">
            <strong>{result === 'new' ? 'Image ' + image + ' has a new build' : 'The rebuild opened in a terminal'}</strong>
            {#if result !== 'new'}
              <p>{result === 'same' ? 'The installed image is still the earlier build. ' : ''}Enter your password there when it asks for it. Select Refresh Images when it ends.</p>
            {:else if !left}
              <p>A running machine keeps the old build until you restart it.</p>
            {:else}
              {#each left as u (u.name)}<p>{upgradeName(u, data.machines)}: {upgradeSteps(u, data.upgrades!.items, data.machines).join(' ')}</p>{:else}<p>No machine needs a change.</p>{/each}
            {/if}
            <div class="actions">
              <button disabled={refreshing} onclick={check}><Icon name="Refresh" size={16}/>{refreshing ? 'Refreshing…' : 'Refresh Images'}</button>
              {#if result === 'new' && restart}<button class="primary" onclick={restart.run}><Icon name="Restart" size={16}/>Restart {restart.label}</button>{/if}
            </div>
          </div>
        {/if}
      </div>
    </div>
  {/if}

  <div class="actions sticky">
    <small class="value" role="status">{status}</small>
    {#if !launched}
      {#if !busy && !ready}<button onclick={load}><Icon name="Refresh" size={16}/>Re-check</button>{/if}
      <button class="primary" disabled={!!busy || !ready} onclick={() => open('OpenRebuild')}><Icon name="Terminal" size={16}/>Rebuild in Terminal</button>
    {/if}
    <button onclick={() => dialog.close()}>{launched ? 'Close' : 'Cancel'}</button>
  </div>
</dialog>
