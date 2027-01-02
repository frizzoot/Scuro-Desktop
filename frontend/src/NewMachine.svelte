<script lang="ts">
  import { onMount, untrack } from 'svelte'
  import Amount from './Amount.svelte'
  import Icon from './Icon.svelte'
  import RemoteTag from './RemoteTag.svelte'
  import Rules from './Rules.svelte'
  import SiteFields from './SiteFields.svelte'
  import { desktop, hostName, memory, newSite, sentence, siteText, typedSite, type MachineForm, type Outcome, type Plan, type Policy, type Project, type Recipe, type Target } from './desktop'

  let { target, policies, projects, waiting, initialImage = '', create, finished, close }: {
    target?: Target | null,
    policies: Policy[],
    projects: Project[],
    waiting: boolean, // for a change that started elsewhere
    initialImage?: string,
    create: (plan: Plan, start: boolean) => Promise<Outcome | undefined>,
    finished: (outcome: Outcome, start: boolean, open: boolean) => void,
    close: () => void,
  } = $props()
  let dialog: HTMLDialogElement
  let from = $state('') // a policy reference, 'file', or empty for the default
  let read = '' // and the one behind the form
  let picked = false // the user selected it, so another image does not replace it
  let moved = $state('') // the image that replaced it
  let recipe = $state<Recipe>() // the policy behind the form
  let form = $state<MachineForm>({
    ref: '', label: '', hostname: '', project: '', image: '', vcpus: 0, memory_mib: 0, vault_mib: 0, scratch_mib: 0,
    internet: 'policy', sites: [], sources: true, host_ssh: false, gpu: 'policy',
  })
  let site = $state(newSite()) // typed but not added yet
  let plan = $state<Plan>()
  let reasons = $state<string[]>([])
  let problem = $state('')
  let busy = $state('')
  let edited = false
  let held = $state(false) // Escape did not close a form that has changes
  let request = 0
  let alive = true
  // Scuro reads debian.json when a request names no policy.
  const listed = $derived(policies.filter(p => p.valid && p.ref && p.file !== 'debian.json'))
  const usable = $derived(projects.filter(p => p.status !== 'Invalid'))
  const image = $derived(recipe?.images?.find(i => i.name === form.image))
  const twice = (p: Policy) => listed.filter(x => x.name === p.name).length > 1
  const baseName = (path: string) => path.split(path.includes('\\') ? '\\' : '/').at(-1)!
  const sized = (mib: number) => mib ? memory(mib) : 'None'
  const named = (ref: string) => ref === 'file' ? baseName(recipe?.file || 'Policy File') : ref ? listed.find(p => p.ref === ref)?.name ?? '' : 'Debian'
  // The policy that Scuro uses for an image has its name. This is a reference, or
  // undefined if the host has none.
  const policyOf = (name: string) => name === 'debian' ? '' : (listed.find(p => p.file === name + '.json') ?? listed.find(p => p.name === name))?.ref
  const own = $derived(policyOf(form.image))
  // Does the policy lead to another image than the one in the form?
  const misfit = $derived(!!recipe?.image && !!form.image && recipe.image !== form.image)
  const sourcesAsked = $derived(!!image?.needs_sources?.length && (form.internet === 'none' || form.internet === 'sites'))

  onMount(() => {
    dialog.showModal()
    void start(policyOf(initialImage) ?? '', initialImage)
    return () => { alive = false; request++ }
  })

  // Show a new step from its start.
  $effect(() => {
    void plan
    dialog.scrollTop = 0
  })

  async function pick(next: string) {
    const before = picked
    picked = true
    moved = ''
    await start(next)
    if (from !== next) picked = before // it was not read, or the user picked no file
  }
  const reading = 'Reading the policy…'
  async function start(next: string, preferredImage = '') {
    if (busy && busy !== reading) return
    const mine = ++request
    from = next
    busy = reading
    problem = ''
    reasons = []
    const reply = await (next === 'file' ? desktop().OpenRecipe() : desktop().ReadRecipe(next))
      .catch(() => ({ error: 'Desktop could not read the policy. Try again.' }) as Recipe)
    if (mine !== request) return
    busy = ''
    if (reply.ref && !reply.error) {
      recipe = reply
      read = next
      const chosenImage = preferredImage && reply.images?.some(i => i.name === preferredImage) ? preferredImage : reply.image
      form = {
        ...form, ref: reply.ref, image: chosenImage, vcpus: reply.vcpus, memory_mib: reply.memory_mib, vault_mib: reply.vault_mib, scratch_mib: reply.scratch_mib,
        internet: 'policy', sites: [], sources: true, host_ssh: reply.host_ssh, gpu: 'policy',
      }
      fit()
      return
    }
    from = read
    moved = ''
    if (reply.cancelled) return
    problem = reply.error || 'Scuro cannot use this policy.'
    reasons = reply.problems ?? []
  }
  // An image can need storage that the policy does not have, and SSH cannot work
  // without a server.
  function fit() {
    if (image?.needs_vault) form.vault_mib ||= 4096
    if (image?.needs_scratch) form.scratch_mib ||= 128
    if (image?.ssh === 'no') form.host_ssh = false
  }
  // The policy follows the image until the user picks one.
  function use(name: string) {
    const without = image?.ssh === 'no'
    form.image = name
    if (without) form.host_ssh = recipe!.host_ssh
    fit()
    if (!picked && own !== undefined && own !== from) follow()
    else if (!picked) {
      moved = ''
      if (busy === reading) { // the policy of the image before this one
        request++
        busy = ''
        from = read
      }
    }
  }
  function follow() {
    picked = false
    moved = form.image
    void start(own!, form.image)
  }
  function addSite() {
    if (!site.host.trim()) return
    form.sites.push(typedSite(site))
    site = newSite()
  }

  async function review(event: SubmitEvent) {
    event.preventDefault()
    if (busy) return
    if (form.internet === 'sites') addSite()
    const mine = ++request
    busy = 'Checking the host…'
    problem = ''
    reasons = []
    const next = await desktop().PreviewMachine({ ...$state.snapshot(form), label: form.label.trim(), sources: sourcesAsked && form.sources })
      .catch(() => undefined) // the message below covers a missing reply
    if (mine !== request) return
    busy = ''
    if (next && !next.error) plan = next
    else {
      problem = next?.error || 'Desktop could not read the preview. Try again.'
      reasons = next?.problems ?? []
    }
  }

  async function submit(starting: boolean) {
    if (busy || waiting || !plan) return
    const reviewed = plan
    busy = starting ? 'Creating ' + reviewed.label + '…' : 'Saving ' + reviewed.label + '…'
    problem = ''
    const outcome = await create(reviewed, starting)
    busy = ''
    if (!outcome) return // the host changed
    const open = alive
    // Keep the form for a correction only when nothing was created.
    if (outcome.status === 'changed' || outcome.status === 'rejected') {
      plan = outcome.plan ?? undefined
      problem = outcome.message
    } else {
      dialog?.close() // the user can have closed it
    }
    finished(outcome, starting, open)
  }
  // Escape goes back from the review, and it never drops what was typed.
  function keep(event: KeyboardEvent) {
    if (event.key !== 'Escape' || event.defaultPrevented || busy || !(plan || edited)) return
    event.preventDefault()
    if (plan) back()
    else held = true
  }
  function back() {
    plan = undefined
    problem = ''
  }
</script>

<svelte:window onkeydown={keep} />

<dialog class="wide" bind:this={dialog} aria-labelledby="new-title" aria-busy={!!busy} onclose={close}>
  <div class="dialog-title">
    <h2 id="new-title">New Machine</h2>
    <RemoteTag/>
    <button aria-label="Close" onclick={() => dialog.close()}><Icon name="Close"/></button>
  </div>
  {#snippet trouble()}
    {#if problem}<div class="notice warning" role="alert">{problem}{#each reasons as text}<p>{text}</p>{/each}</div>{/if}
  {/snippet}
  {#if !plan}
    <form onsubmit={review} oninput={() => edited = true}>
      <div class={['columns', { reading: !recipe && busy }]}>
        <div class="dialog-body">
          <fieldset><legend>Machine</legend>
            <div class="fields">
              <!-- svelte-ignore a11y_autofocus -->
              <label class="wide">Label<input bind:value={form.label} required maxlength="128" autocomplete="off" spellcheck="false" autofocus></label>
              <label class="wide">Hostname<input bind:value={form.hostname} maxlength="63" placeholder="Made from the label" autocomplete="off" spellcheck="false"></label>
            </div>
            {#if usable.length}
              <div class="fields">
                <label>Project
                  <select bind:value={form.project}>
                    <option value="">None</option>
                    {#each usable as p}<option value={p.ref}>{p.name}</option>{/each}
                  </select></label>
              </div>
              <small>A project groups machines. It gives them no access.</small>
            {/if}
          </fieldset>
          <fieldset><legend>System</legend>
            <div class="fields">
              <label class="wide">Start From
                <select bind:value={() => from, pick} disabled={!!busy}>
                  <option value="">Debian (Default)</option>
                  {#each listed as p}<option value={p.ref}>{p.name}{twice(p) ? ' (' + p.file + ')' : ''}</option>{/each}
                  {#if from === 'file'}<option value="file">{recipe ? baseName(recipe.file) : 'Policy File'}</option>{/if}
                </select></label>
              <button type="button" disabled={!!busy} onclick={() => pick('file')}>Use Policy File</button>
            </div>
            {#if recipe}
              <div class="fields">
                <label>Image
                  <select bind:value={() => form.image, use} required>
                    <option value="" disabled>{recipe.images?.length ? 'Select an installed image' : 'No installed images'}</option>
                    {#each recipe.images ?? [] as i}<option value={i.name}>{i.name}</option>{/each}
                    {#if recipe.image && !recipe.images?.some(i => i.name === recipe!.image)}<option value={recipe.image}>{recipe.image}</option>{/if}
                  </select></label>
              </div>
              {#if image?.ends}
                <div class="notice warning" role="status"><strong>{image.name} only checks a host</strong><p>Its machine makes one web request and powers off. To work in a machine, select another image.</p></div>
              {/if}
              {#if busy !== reading}
                {#if moved && moved === form.image && !misfit}
                  <small role="status">Start From is now {named(from)}, the policy of this image. It sets the resources and the access.</small>
                {:else if misfit && own !== undefined && own !== from}
                  <div class="notice warning" role="status"><p>The policy {named(from)} is for the image {recipe.image}. The image {form.image} has a policy of its own.</p>
                    <div class="actions"><button type="button" onclick={follow}>Use Policy {named(own)}</button></div></div>
                {:else if misfit}
                  <div class="notice warning" role="status"><p>This host has no policy for the image {form.image}. The form has the settings of {named(from)}, which is for the image {recipe.image}. Check the resources and the access.</p></div>
                {/if}
              {/if}
            {/if}
            {#if from === 'file' && recipe}
              <small>The file sets resources and access. It installs no tools. For a recipe from Scuro.io, copy the command for the machine from the website and run it in the terminal of the new machine.</small>
            {/if}
          </fieldset>
          {#if recipe}
            {#key recipe}
              <fieldset><legend>Resources</legend>
                <div class="fields">
                  <Amount label="CPUs" other="Number of CPUs" bind:value={form.vcpus} common={[1, 2, 4, 8, 16]} text={String} whole />
                  <Amount label="Memory" other="Memory (GiB)" bind:value={form.memory_mib} common={[512, 1024, 2048, 4096, 8192, 16384, 32768]} text={sized} scale={1024} />
                </div>
                {#if recipe.gpus?.length || recipe.gpu_mode !== 'none'}
                  <div class="fields">
                    <label>GPU
                      <select bind:value={form.gpu}>
                        <option value="policy">{recipe.gpu_mode === 'none' ? 'None' : sentence(recipe.gpu_mode) + ' (From the Policy)'}</option>
                        {#if recipe.gpu_mode !== 'none'}<option value="none">None</option>{/if}
                        {#each recipe.gpus ?? [] as g}<option value={g.addr}>{g.addr}{g.state ? ' (' + sentence(g.state) + ')' : ''}</option>{/each}
                      </select></label>
                  </div>
                {/if}
              </fieldset>
            {/key}
          {/if}
        </div>
        <div class="dialog-body">
          {#if !recipe}
            {#if busy}<p role="status">{busy}</p>{:else}<button type="button" class="text-button" onclick={() => start(from)}>Read the Policy Again</button>{/if}
          {:else}
            {#key [recipe, form.image]}
              <fieldset><legend>Storage</legend>
                <div class="fields">
                  <Amount label="Vault" other="Vault (GiB)" bind:value={form.vault_mib} common={[...image?.needs_vault ? [] : [0], 4096, 6144, 8192, 16384, 32768, 65536]} text={sized} scale={1024} />
                  <Amount label="Scratch Disk" other="Scratch Disk (GiB)" bind:value={form.scratch_mib} common={[...image?.needs_scratch ? [] : [0], 128, 1024, 4096, 16384]} text={sized} scale={1024} />
                </div>
                <small>The vault stays when the machine stops. You can make it larger later, but not smaller. The scratch disk is discarded.</small>
              </fieldset>
            {/key}
            <fieldset><legend>This Host</legend>
              {#if image?.ssh === 'no'}
                <small>The image {image.name} has no SSH server, so port 22 stays closed.
                  {#if image.ends}{:else if !recipe.host_exec}The policy does not allow commands from this host either, so you cannot open a shell in the machine or copy files.
                  {:else if recipe.can_shell}To work in the machine, open its shell from its details.
                  {:else}Update Scuro to open a shell in the machine.{/if}</small>
              {:else}
                <label class="check"><input type="checkbox" bind:checked={form.host_ssh}> Allow SSH from this host</label>
                <small>{#if image?.ssh === 'unknown'}Scuro cannot confirm that this image has an SSH server. {/if}Without SSH, you cannot open a terminal in the machine.</small>
              {/if}
            </fieldset>
            <fieldset><legend>Internet</legend>
              <div class="fields">
                <label>Access
                  <select bind:value={form.internet}>
                    <option value="policy">Rules of the Policy</option>
                    <option value="none">None</option>
                    <option value="web">Any Website, Read-Only</option>
                    <option value="full" disabled={!recipe.can_full_internet}>Any Website, Full Access{recipe.can_full_internet ? '' : ' (Update Scuro First)'}</option>
                    <option value="sites">Named Sites</option>
                  </select></label>
              </div>
              {#if form.internet !== 'policy' && recipe.egress?.length}<small>This replaces the Internet rules of the policy: {recipe.egress.join('; ')}.</small>{/if}
              {#if form.internet === 'policy'}
                <ul class="edits">{#each recipe.egress ?? [] as text}<li><span>{text}</span></li>{:else}<li>No access</li>{/each}</ul>
              {:else if form.internet === 'full'}
                <small>Programs in this machine can send data to any public site on ports 22, 80 and 443. This setting does not open the local network. Rules of the policy for this host and other machines stay:</small>
                <ul class="edits">{#each recipe.routes ?? [] as text}<li><span>{text}</span></li>{:else}<li>No connections to this host or other machines</li>{/each}</ul>
              {:else if form.internet === 'sites'}
                <SiteFields bind:site add={addSite} />
                {#if form.sites.length}
                  <ul class="edits">
                    {#each form.sites as s, i}<li><span>{siteText(s)}</span><button type="button" aria-label={'Remove ' + siteText(s)} onclick={() => form.sites.splice(i, 1)}>Remove</button></li>{/each}
                  </ul>
                {/if}
              {/if}
              {#if sourcesAsked}
                <label class="check"><input type="checkbox" bind:checked={form.sources}> Allow the sites that the image installs from</label>
                <small>{image!.needs_sources!.join(', ')}. Read-only. The first start needs them.</small>
              {/if}
            </fieldset>
          {/if}
        </div>
      </div>
      <div class="actions sticky">
        {@render trouble()}
        {#if held}<small role="alert">This machine is not saved. Cancel discards the form.</small>{/if}
        <button class="primary" disabled={!form.label.trim() || !recipe || !form.image || !!busy}>{busy || 'Review'}</button>
        <button type="button" onclick={() => dialog.close()}>Cancel</button>
      </div>
    </form>
  {:else}
    <div class="columns">
      <div>
        <dl>
          <dt>Label</dt><dd>{plan.label}</dd>
          <dt>Hostname</dt><dd>{plan.name}</dd>
          {#if plan.project}<dt>Project</dt><dd>{plan.project}</dd>{/if}
          <dt>Image</dt><dd>{plan.image}</dd>
          <dt>Host</dt><dd>{hostName(target)}{target?.user ? ' · ' + target.user : ''}</dd>
          {#if recipe?.file}<dt>Policy File</dt><dd>{recipe.file}<small>A later change of the file has no effect on this machine</small></dd>{/if}
        </dl>
        <h3>Resources</h3>
        <dl>
          <dt>CPUs</dt><dd>{plan.vcpus || '—'}</dd>
          <dt>Memory</dt><dd>{memory(plan.memory_mib)}</dd>
          {#if plan.gpu_mode && plan.gpu_mode !== 'none'}<dt>GPU</dt><dd>{sentence(plan.gpu_mode)}</dd>{/if}
          <dt>Vault</dt><dd>{sized(plan.vault_mib)}{#if plan.vault_mib}<small>Kept when the machine stops</small>{/if}</dd>
          <dt>Scratch Disk</dt><dd>{sized(plan.scratch_mib)}{#if plan.scratch_mib}<small>Discarded when the machine stops</small>{/if}</dd>
          {#if plan.volumes?.length}<dt>Volumes</dt><dd>{#each plan.volumes as v}<div>{v}</div>{/each}</dd>{/if}
        </dl>
      </div>
      <div>
        <h3>Access</h3>
        <Rules rules={plan} />
      </div>
    </div>
    {#if plan.credentials?.length}<div class="notice">This policy uses credentials. The machine cannot start until each one is set in Scuro. Desktop does not check them.</div>{/if}
    {#if plan.shortfall?.length}
      <div class="notice warning">
        <strong>This host cannot start the machine now</strong>
        {#each plan.shortfall as text}<p>{text}</p>{/each}
        <p>You can save it and start it later.</p>
      </div>
    {/if}
    {#each plan.warnings ?? [] as text}<div class="notice warning">{text}</div>{/each}
    <div class="actions sticky">
      {@render trouble()}
      <button class="primary" disabled={!!busy || waiting || !!plan.shortfall?.length} onclick={() => submit(true)}>Create and Start</button>
      <button disabled={!!busy || waiting} onclick={() => submit(false)}>Save Stopped</button>
      <button disabled={!!busy} onclick={back}>Back</button>
      {#if busy || waiting}<small role="status">{busy || 'Wait for the current change to finish.'}</small>{/if}
    </div>
  {/if}
</dialog>
