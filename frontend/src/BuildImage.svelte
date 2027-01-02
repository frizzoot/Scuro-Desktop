<script lang="ts">
  import { onMount } from 'svelte'
  import CopyText from './CopyText.svelte'
  import Icon from './Icon.svelte'
  import Rules from './Rules.svelte'
  import { desktop, memory, onHost, sameTarget, sentence, translated, type BuildPreview, type BuildRecipe, type Launch, type Overview, type SpecFile, type Target } from './desktop'
  import RemoteTag from './RemoteTag.svelte'

  let { data, refresh, rebuild = '', restart, createWithImage, close }: {
    data: Overview,
    refresh: () => Promise<void>,
    rebuild?: string, // an installed image that needs a new build
    restart?: { label: string, run: () => void }, // the running machine that needs it
    createWithImage: (image: string) => void,
    close: () => void,
  } = $props()

  let dialog: HTMLDialogElement
  let alive = true
  let request = 0

  let mode = $state<'recipe' | 'spec'>('recipe')
  let recipes = $state<BuildRecipe[]>([])
  let selectedRecipe = $state('')
  let spec = $state<SpecFile>()
  let nameOverride = $state('')
  let createPolicy = $state(true)
  let canBuild = $state(false)
  let canSave = $state(false)
  let saveRecipe = $state(false)
  let canARM = $state(false)
  let arm = $state(false)

  let busy = $state('Reading available recipes…')
  let problem = $state('')
  let review = $state<BuildPreview>()
  let launch = $state<Launch>()
  let launched = $state(false)
  let tokenConsumed = $state(false)
  let launchTarget = $state.raw<Target | null>()
  let beforeImage = $state<{ ref: string, release: number, error: string } | null>(null)
  let refreshing = $state(false)

  const baseName = (path: string) => path.split(path.includes('\\') ? '\\' : '/').at(-1) ?? path
  const readyToPreview = $derived(mode === 'recipe' ? !!selectedRecipe : !!spec?.ref)
  const buildOutcome = $derived.by((): 'waiting' | 'installed' | 'updated' | 'existing' => {
    if (!launched || !review || !launchTarget || !data.target || !sameTarget(launchTarget, data.target)) return 'waiting'
    const cur = data.inventory?.images?.find(x => x.name === review!.name)
    if (!cur || cur.error) return 'waiting'
    if (!beforeImage || beforeImage.error) return 'installed'
    if (cur.ref !== beforeImage.ref || cur.release !== beforeImage.release) return 'updated'
    return 'existing'
  })
  const readyImage = $derived(buildOutcome === 'installed' || buildOutcome === 'updated')
  const restartable = $derived(buildOutcome === 'updated' && !!restart && review?.name === rebuild)
  const kernelProblem = $derived(review?.kernel_problem || (review?.kernel.kind === 'cpu' && !review.kernel.sha256 ? 'No signed CPU guest kernel is installed for this host.' : ''))

  onMount(() => {
    dialog.showModal()
    void loadRecipes()
    return () => { alive = false; request++ }
  })

  $effect(() => {
    void review
    if (dialog) dialog.scrollTop = 0
  })

  async function loadRecipes() {
    const mine = ++request
    busy = 'Reading available recipes…'
    problem = ''
    const res = await desktop().BuildRecipes()
      .catch(() => ({ error: 'Desktop could not read the available image recipes.', can_build: false, can_trust: false, can_save: false, can_arm: false, recipes: [] }))
    if (!alive || mine !== request) return
    busy = ''
    canBuild = res.can_build
    canSave = res.can_save
    canARM = res.can_arm
    if (res.error) {
      problem = res.error
      recipes = []
      return
    }
    recipes = res.recipes ?? []
    const again = recipes.find(r => r.name === rebuild)
    if (recipes.length && !selectedRecipe) selectedRecipe = (again ?? recipes[0]).name
    if (!recipes.length || rebuild && !again) mode = 'spec'
    if (again) void preview()
    else if (rebuild) problem = 'Scuro has no recipe for the image ' + rebuild + '. Choose the spec file that it was built from.'
  }

  async function pickSpec() {
    if (busy) return
    const mine = ++request
    busy = 'Opening spec file…'
    problem = ''
    const picked = await desktop().OpenSpecFile()
      .catch(() => ({ error: 'Desktop could not open the spec file.', cancelled: false, ref: '', file: '' }))
    if (!alive || mine !== request) return
    busy = ''
    if (picked.cancelled) return
    if (picked.error || !picked.ref) {
      problem = picked.error || 'Scuro cannot use this spec file.'
      return
    }
    spec = picked
    mode = 'spec'
  }

  async function preview(event?: SubmitEvent) {
    event?.preventDefault()
    if (busy || !readyToPreview) return
    const mine = ++request
    busy = 'Checking the build plan…'
    problem = ''
    launch = undefined
    const next = await desktop().PreviewBuild({
      recipe: mode === 'recipe' ? selectedRecipe : '',
      spec_ref: mode === 'spec' ? (spec?.ref ?? '') : '',
      name: mode === 'spec' ? nameOverride.trim() : '',
      no_policy: !createPolicy,
      save: mode === 'spec' && canSave && saveRecipe,
      arm: canARM && arm,
    }).catch(() => ({ error: 'Desktop could not read the build preview. Try again.' }) as BuildPreview)
    if (!alive || mine !== request) return
    busy = ''
    if (next.error) {
      problem = next.error
      return
    }
    review = next
    tokenConsumed = false
    launched = false
    beforeImage = null
    launchTarget = undefined
  }

  async function openKeySetup() {
    if (!review?.token || busy) return
    const mine = ++request
    busy = 'Opening key setup…'
    launch = undefined
    const res = await desktop().OpenKeySetup(review.token)
      .catch(() => ({ error: 'The terminal did not open.', command: '' }))
    if (!alive || mine !== request) return
    busy = ''
    launch = res
  }

  async function startBuild() {
    if (!review?.token || !review.can_run || tokenConsumed || busy) return
    const mine = ++request
    const prev = data.inventory?.images?.find(x => x.name === review!.name)
    beforeImage = prev ? { ref: prev.ref, release: prev.release, error: prev.error } : null
    launchTarget = data.target
    busy = 'Opening terminal…'
    tokenConsumed = true
    launch = undefined
    const res = await desktop().OpenBuild(review.token)
      .catch(() => ({ error: 'The terminal did not open.', command: '' }))
    if (!alive || mine !== request) return
    busy = ''
    launch = res
    if (!res.error) launched = true
  }

  async function refreshImages() {
    if (refreshing) return
    refreshing = true
    await refresh()
    if (alive) refreshing = false
  }

  function back() {
    review = undefined
    launch = undefined
    launched = false
    tokenConsumed = false
    beforeImage = null
    launchTarget = undefined
    problem = ''
  }

  function policyText(p: BuildPreview['policy_preview']) {
    switch (p.action) {
      case 'reuse': return 'Keeps the existing policy'
      case 'write': return 'Writes a new policy'
      default: return 'No policy will be written'
    }
  }
</script>

<dialog class="wide" bind:this={dialog} aria-labelledby="build-title" aria-busy={!!busy || refreshing} onclose={close}>
  <div class="dialog-title">
    <h2 id="build-title">{(review ? rebuild ? 'Review Rebuild: ' : 'Review Image Build: ' : rebuild ? 'Rebuild Image: ' : 'Build Image') + (review?.name ?? rebuild)}</h2>
    <RemoteTag/>
    <button aria-label="Close" onclick={() => dialog.close()}><Icon name="Close"/></button>
  </div>

  {#if !review}
    <form onsubmit={preview}>
      <div class="columns">
        <div class="dialog-body">
          {#if problem}
            <div class="notice warning" role="alert">{problem}</div>
          {/if}
          <fieldset><legend>Image Source</legend>
            {#if recipes.length}
              <label class="check">
                <input type="radio" name="build-source" value="recipe" bind:group={mode} disabled={!!busy}>
                Built-in recipe
              </label>
              {#if mode === 'recipe'}
                <div class="fields">
                  <label class="wide">Recipe
                    <select bind:value={selectedRecipe} disabled={!!busy}>
                      {#each recipes as r (r.name)}
                        <option value={r.name}>{r.name}</option>
                      {/each}
                    </select>
                  </label>
                </div>
                {#each recipes as r (r.name)}
                  {#if r.name === selectedRecipe && r.description}
                    <small>{r.description}</small>
                  {/if}
                {/each}
              {/if}
            {/if}

            <label class="check">
              <input type="radio" name="build-source" value="spec" bind:group={mode} disabled={!!busy}>
              From a spec file (spec.json)
            </label>
            {#if mode === 'spec'}
              <div class="actions">
                <button type="button" disabled={!!busy} onclick={pickSpec}><Icon name="Policies" size={16}/>{spec?.ref ? 'Choose Another Spec File…' : 'Choose Spec File…'}</button>
                {#if spec?.file}<small class="value">{baseName(spec.file)}</small>{/if}
              </div>
              <div class="fields">
                <label class="wide">Image Name (optional)
                  <input bind:value={nameOverride} maxlength="63" placeholder="From the spec" autocomplete="off" spellcheck="false" disabled={!!busy}>
                </label>
              </div>
              <small>Select a portable spec.json file, such as one downloaded from Scuro.io Recipes.</small>
              {#if canSave}
                <label class="check">
                  <input type="checkbox" bind:checked={saveRecipe} disabled={!!busy}>
                  Save this recipe for future rebuilds
                </label>
                <small>Scuro keeps the recipe {onHost(data.target)} when the image is installed. Then Review Rebuild can build the image again without this file.</small>
              {/if}
            {/if}
          </fieldset>
        </div>

        <div class="dialog-body">
          {#if canARM}
            <fieldset><legend>Programs</legend>
              <label class="check">
                <input type="checkbox" bind:checked={arm} disabled={!!busy}>
                Programs for 64-bit ARM (experimental)
              </label>
              <small>For software for ARM computers, such as a Raspberry Pi. The machine translates the programs while they run, so they are slower. The image name ends with -arm64{mode === 'spec' ? ', unless you enter another name' : ''}.</small>
            </fieldset>
          {/if}
          <fieldset><legend>Policy</legend>
            <label class="check">
              <input type="checkbox" bind:checked={createPolicy} disabled={!!busy}>
              Create a policy for this image if none exists
            </label>
            <small>Existing policies with the same name are kept unchanged. You can review the exact policy action on the next screen.</small>
          </fieldset>

          {#if !canBuild && !busy && !problem}
            <div class="notice warning">
              <strong>Preview only</strong>
              <p>This version of Scuro can preview a build, but cannot run it in the isolated builder. Update Scuro to build images from Desktop.</p>
            </div>
          {/if}
        </div>
      </div>

      <div class="actions sticky">
        <small class="value" role="status">{busy || (mode === 'recipe' && selectedRecipe ? 'Selected recipe: ' + selectedRecipe : mode === 'spec' && spec?.file ? 'Selected spec: ' + baseName(spec.file) : 'Choose a recipe or spec file to review.')}</small>
        <button type="submit" class="primary" disabled={!!busy || !readyToPreview}>Review Build</button>
        <button type="button" onclick={() => dialog.close()}>Cancel</button>
      </div>
    </form>
  {:else}
    <div class="columns">
      <div class="dialog-body">
        {#if problem}
          <div class="notice warning" role="alert">{problem}</div>
        {/if}

        <h3>Image Plan</h3>
        <dl>
          <dt>Image</dt><dd><strong>{review.name}</strong></dd>
          <dt>Backend</dt><dd>{sentence(review.backend)} <span class={['state', review.backend_available ? 'ok' : 'warning']}>{review.backend_available ? 'Available' : 'Unavailable'}</span></dd>
          <dt>Debian</dt><dd>{review.release || '—'}{review.snapshot ? ' · ' + review.snapshot : ''}</dd>
          <dt>Architecture</dt><dd>{review.architecture || '—'}</dd>
          {#if review.programs}<dt>Programs</dt><dd>{translated(review.programs)}</dd>{/if}
          <dt>Kernel</dt><dd>{review.kernel.version || sentence(review.kernel.kind) || '—'}{#if review.kernel.release}{' '}(release {review.kernel.release}){/if}</dd>
          <dt>Compression</dt><dd>{review.compression || 'none'}{#if review.compression_requested && review.compression !== review.compression_requested}{' '}(requested {review.compression_requested}){/if}</dd>
          <dt>Workload</dt><dd>UID {review.workload.uid}:{review.workload.gid}{#if review.workload.login_home}{' '}· {review.workload.login_home}{/if}{#if review.workload.argv?.length}<br><small>{review.workload.argv.join(' ')}</small>{/if}</dd>
          <dt>Packages ({review.packages.length})</dt><dd>{review.packages.length ? review.packages.join(', ') : '—'}</dd>
          {#if review.saves_recipe}
            <dt>Recipe</dt><dd>Saved {onHost(data.target)} when the image is installed<br><small>The Debian release, the archive date, the packages, the workload and the kernel. It has no credentials and no files of the host.</small></dd>
          {:else if review.saves_recipe === false}
            <dt>Recipe</dt><dd>Not saved</dd>
          {/if}
        </dl>

        <h3>Machines from This Image</h3>
        <dl>
          <dt>Policy</dt><dd>{policyText(review.policy_preview)}{#if review.policy_preview.path}<br><small>{review.policy_preview.path}</small>{/if}</dd>
        </dl>
        {#if review.policy_preview.rules}
          <Rules rules={review.policy_preview.rules} />
        {/if}

        {#if kernelProblem}
          <div class="notice error" role="alert">
            <strong>CPU guest kernel unavailable</strong>
            <p>{kernelProblem}</p>
            <p>{#if !review.kernel.sha256}Open Host Checks to review the kernel problem.{' '}{/if}Install or update the signed CPU guest kernel using the terminal, then click Re-check.</p>
          </div>
        {/if}

        {#if review.shortfall?.length}
          <div class="notice error" role="alert">
            <strong>Host limits block the builder VM</strong>
            {#each review.shortfall as text}<p>{text}</p>{/each}
          </div>
        {/if}

        {#if review.warnings?.length}
          <div class="notice warning">
            <strong>Notes</strong>
            {#each review.warnings as text}<p>{text}</p>{/each}
          </div>
        {/if}
      </div>

      <div class="dialog-body">
        {#if review.builder_vm}
          <h3>Isolated Builder VM</h3>
          <dl>
            <dt>Resources</dt><dd>{review.builder_vm.vcpus} vCPUs · {memory(review.builder_vm.memory_mib)} RAM · {memory(review.builder_vm.vault_mib)} encrypted vault</dd>
            <dt>Network</dt><dd>{#each review.builder_vm.egress as rule}<div>{rule}</div>{:else}None{/each}</dd>
            {#if review.builder_source}<dt>Archive</dt><dd><small>{review.builder_source}</small></dd>{/if}
            {#if review.builder_security_source}<dt>Security Archive</dt><dd><small>{review.builder_security_source}</small></dd>{/if}
          </dl>
        {/if}

        <h3>Signing</h3>
        <dl>
          <dt>Signing Key</dt><dd><span class={['state', review.signing.trusted_for_name ? 'ok' : 'warning']}>{review.signing.trusted_for_name ? 'Trusted' : 'Setup Required'}</span>{#if review.signing.signer_id}<br><small>{review.signing.signer_id.slice(0, 16)}…</small>{/if}</dd>
        </dl>

        {#if !review.signing.trusted_for_name}
          <div class="notice warning" role="alert">
            <strong>Signing key is not trusted for {review.name}</strong>
            <p>{review.key_status?.action || 'The host must trust your signing key for this image name before the build.'}</p>
            {#if review.key_status?.next_command || review.signing.enroll_hint}
              <CopyText text={review.key_status?.next_command || review.signing.enroll_hint} what="Command" />
            {/if}
            {#if review.key_status?.can_open}
              <div class="actions">
                <button type="button" disabled={!!busy} onclick={openKeySetup}><Icon name="Terminal" size={16}/>Open Key Setup in Terminal</button>
              </div>
            {/if}
          </div>
        {/if}

        {#if launch?.error}
          <div class="notice warning" role="alert">
            {launch.error}
            {#if launch.command}<br><CopyText text={launch.command} what="Command" />{/if}
          </div>
        {/if}

        {#if launched}
          <div class="notice" role="status">
            <strong>{buildOutcome === 'installed' ? 'Image ' + review.name + ' is installed' : buildOutcome === 'updated' ? 'Image ' + review.name + ' was updated' : 'Build opened in a terminal'}</strong>
            <p>{buildOutcome === 'installed'
              ? 'The new image is installed. You can now create a machine from it.'
              : restartable ? restart!.label + ' keeps the old build until you restart it.'
              : buildOutcome === 'updated'
                ? 'The new build of this image is installed. You can now create a machine from it. A running machine keeps the old build until you restart it.'
                : buildOutcome === 'existing'
                  ? 'An image with this name is already installed. Check the terminal for the rebuild result.'
                  : 'The terminal shows the progress and asks for your password before the installation. Select Refresh Images when the build is complete.'}</p>
            <div class="actions">
              <button type="button" disabled={refreshing} onclick={refreshImages}><Icon name="Refresh" size={16}/>{refreshing ? 'Refreshing…' : 'Refresh Images'}</button>
              {#if restartable}
                <button type="button" class="primary" onclick={restart!.run}><Icon name="Restart" size={16}/>Restart {restart!.label}</button>
              {:else if readyImage}
                <button type="button" class="primary" onclick={() => createWithImage(review!.name)}><Icon name="Add" size={16}/>New Machine with {review.name}</button>
              {/if}
            </div>
          </div>
        {/if}
      </div>
    </div>

    <div class="actions sticky">
      <button type="button" disabled={!!busy} onclick={back}><Icon name="Back" size={16}/>Back</button>
      <small class="value" role="status">{busy || (launched ? (readyImage ? review.name + ' is ready to use.' : 'Waiting for build in terminal…') : tokenConsumed ? 'Click Re-check to review and retry.' : review.can_run ? 'Ready to build in a terminal.' : 'Resolve the items above before building.')}</small>
      {#if !launched && (!review.can_run || tokenConsumed)}
        <button type="button" disabled={!!busy} onclick={() => preview()}><Icon name="Refresh" size={16}/>{busy ? 'Checking…' : 'Re-check'}</button>
      {/if}
      {#if !launched}
        <button type="button" class="primary" disabled={!!busy || !review.can_run || tokenConsumed} onclick={startBuild}><Icon name="Terminal" size={16}/>Build in Terminal</button>
      {/if}
      <button type="button" onclick={() => dialog.close()}>{launched ? 'Close' : 'Cancel'}</button>
    </div>
  {/if}
</dialog>
