<script lang="ts">
  import { onMount, tick, type Snippet } from 'svelte'
  import PolicyReview from './PolicyReview.svelte'
  import SiteFields from './SiteFields.svelte'
  import { anySite, desktop, fullInternet, newSite, siteText, typedSite, type Comparison, type Machine, type Outcome, type Peer, type PolicyDraft, type PolicyEdits } from './desktop'

  let { m, peers, busy, apply, suggestion, close, news }: {
    m: Machine, peers: Peer[], busy: boolean, suggestion: string, apply: (m: Machine, token: string) => Promise<Outcome | undefined>, close: (applied: boolean) => void,
    news: Snippet, // about the machine, beside the buttons
  } = $props()
  const reached = $derived(peers.find(p => p.address)) // this host can connect to it
  let alive = true
  let draft = $state<PolicyDraft>()
  let edits = $state<PolicyEdits>()
  let review = $state<Comparison>()
  let reviewing = $state(false)
  let held = $state(false) // Escape did not close an edit that has changes
  // Rows that are typed but not added yet.
  let site = $state(newSite())
  let route = $state({ to: '', port: undefined as number | undefined })
  let listen = $state({ port: undefined as number | undefined, from: 'host' })

  async function open() {
    draft = review = undefined
    const next = await desktop().EditPolicy(m.ref).catch(() => ({ error: 'Desktop could not read the policy. Try again.' }) as PolicyDraft)
    if (!alive) return
    draft = next
    edits = {
      vcpus: next.vcpus, memory_mib: next.memory_mib, host_exec: next.host_exec,
      remove_internet: [], remove_routes: [], remove_listen: [], add_internet: [], add_routes: [], add_listen: [],
    }
  }
  onMount(() => {
    void open()
    return () => { alive = false }
  })

  const isPort = (n?: number) => Number.isInteger(n) && n! >= 1 && n! <= 65535
  function addSite() {
    if (!site.host.trim()) return
    edits!.add_internet.push(typedSite(site))
    site = newSite()
  }
  function addRoute() {
    if (!route.to.trim() || !isPort(route.port)) return
    edits!.add_routes.push({ to: route.to, port: route.port! })
    route = { to: '', port: undefined }
  }
  function addListen() {
    if (!isPort(listen.port) || !listen.from.trim()) return
    edits!.add_listen.push({ port: listen.port!, from: listen.from })
    listen = { port: undefined, from: 'host' }
  }
  const count = $derived(!edits || !draft ? 0 : edits.remove_internet.length + edits.remove_routes.length + edits.remove_listen.length
    + edits.add_internet.length + edits.add_routes.length + edits.add_listen.length
    + Number(edits.vcpus !== draft.vcpus) + Number(edits.memory_mib !== draft.memory_mib) + Number(edits.host_exec !== draft.host_exec))
  // With these edits, the machine has full access to any site.
  const unlimited = $derived(!!edits && !!draft && (edits.add_internet.some(s => s.host.trim() === '*' && !s.read_only)
    || (draft.egress ?? []).some((text, i) => text.startsWith('Any public site ') && !text.endsWith('(read-only)') && !edits!.remove_internet.includes(i))))
  const typed = $derived(!!site.host.trim() || !!route.to.trim() || !!listen.port)

  async function preview(event: SubmitEvent) {
    event.preventDefault()
    if (reviewing) return
    const dialog = (event.currentTarget as HTMLElement).closest('dialog')
    addSite()
    addRoute()
    addListen()
    if (!count) return
    reviewing = true
    const next = await desktop().ReviewEdit(draft!.token, $state.snapshot(edits!))
      .catch(() => ({ error: 'Desktop could not read the review. Try again.' }) as Comparison)
    if (!alive) return
    review = next
    reviewing = false
    held = false
    await tick()
    if (!next.error) dialog?.scrollTo({ top: 0 }) // the review starts there
  }
  // Escape closes the window, but it never drops changes. From the review it
  // goes back to the form.
  function keep(event: KeyboardEvent) {
    if (event.key !== 'Escape' || event.defaultPrevented || busy || !(count || typed)) return
    event.preventDefault()
    if (review && !review.error) review = undefined
    else held = true
  }
  async function confirm() {
    const outcome = await apply(m, review!.token)
    if (!alive || !outcome) return
    if (outcome.status === 'rejected') review = undefined // the edit stays, and the reason is above it
    else close(true)
  }
</script>

<svelte:window onkeydown={keep} />

{#snippet rows(kept: string[] | null, removed: number[], added: string[], drop: (i: number) => void, none: string)}
  <ul class="edits">
    {#each kept ?? [] as text, i}
      <li><span class={{ gone: removed.includes(i) }}>{text}</span>
        <button type="button" aria-label={(removed.includes(i) ? 'Keep ' : 'Remove ') + text} onclick={() => removed.includes(i) ? removed.splice(removed.indexOf(i), 1) : removed.push(i)}>{removed.includes(i) ? 'Keep' : 'Remove'}</button></li>
    {/each}
    {#each added as text, i}
      <li><span><b>New</b> {text}</span><button type="button" aria-label={'Remove ' + text} onclick={() => drop(i)}>Remove</button></li>
    {/each}
    {#if !kept?.length && !added.length}<li>{none}</li>{/if}
  </ul>
{/snippet}

{#if !review || review.error}<h3 tabindex="-1" {@attach title => title.focus()}>Edit Policy</h3>{/if}
{#if !draft || !edits}
  <p class="empty" role="status" aria-busy="true">Reading the policy…</p>
{:else if draft.error || draft.read_only}
  <div class="notice warning" role="alert">{draft.error || draft.read_only}</div>
  <div class="actions sticky">
    {@render news()}
    {#if draft.error}<button onclick={open}>Try Again</button>{/if}
    <button onclick={() => close(false)}>Back</button>
  </div>
{:else if review && !review.error}
  <PolicyReview {review} {busy} apply={confirm}>
    {@render news()}
    <button disabled={busy} onclick={() => review = undefined}>Back to Edit</button>
    <button disabled={busy} onclick={() => close(false)}>Cancel</button>
  </PolicyReview>
{:else}
  <p class="empty">Nothing changes until you review and apply the edit.
    {draft.live ? 'Stop the machine to change its CPUs or memory.' : ''}</p>
  {#if suggestion}
    <div class="notice"><strong>Suggested change</strong><br><code>{suggestion}</code>
      <p>Make this change below if you want the connection. If the form does not have the setting, change the policy with <code>scuro policy save</code> and <code>scuro policy apply</code>.</p></div>
  {/if}
  {#if draft.saved_differs}
    <div class="notice warning">The policy saved for the next start is different. This edit starts from the rules in force and replaces the saved policy.</div>
  {/if}
  <form onsubmit={preview} aria-busy={reviewing}>
    <div class="columns">
    <div class="dialog-body">
    {#if !draft.live}
      <fieldset><legend>Resources</legend>
        <div class="fields">
          <label>CPUs<input type="number" min="1" required bind:value={edits.vcpus}></label>
          <label>Memory (MiB)<input type="number" min="1" required bind:value={edits.memory_mib}></label>
        </div>
      </fieldset>
    {/if}
    <fieldset><legend>Internet</legend>
      <SiteFields bind:site add={addSite} />
      <div><button type="button" disabled={!draft.can_full_internet || unlimited} onclick={() => edits!.add_internet.push(anySite())}>Allow Any Website, Full Access</button></div>
      {#if !draft.can_full_internet}<small>Full access to any website requires Scuro v0.1.0-alpha.2 on the host.</small>{/if}
      {#if unlimited}<small role="status">{fullInternet}</small>{/if}
      {@render rows(draft.egress, edits.remove_internet, edits.add_internet.map(siteText), i => edits!.add_internet.splice(i, 1), 'No access')}
    </fieldset>
    </div>
    <div class="dialog-body">
    <fieldset><legend>Routes</legend>
      <div class="fields">
        <label class="wide">Hostname<input required={!!route.port} pattern=".*\S.*" bind:value={route.to} placeholder="web" autocomplete="off" spellcheck="false"></label>
        <label>Port<input type="number" min="1" max="65535" required={!!route.to.trim()} bind:value={route.port}></label>
        <button type="button" aria-label="Add Route" disabled={!route.to.trim() || !isPort(route.port)} onclick={addRoute}>Add</button>
      </div>
      <small>The other machine must also accept the connection.{reached ? ' For a machine on a paired host, add the name of that host: web.' + reached.name : ''}</small>
      {@render rows(draft.routes, edits.remove_routes, edits.add_routes.map(n => n.to + ' port ' + n.port), i => edits!.add_routes.splice(i, 1), 'None')}
    </fieldset>
    <fieldset><legend>Accepts</legend>
      <div class="fields">
        <label>Port<input type="number" min="1" max="65535" bind:value={listen.port}></label>
        <label class="wide">From<input required={!!listen.port} pattern=".*\S.*" bind:value={listen.from} placeholder="host, web" autocomplete="off" spellcheck="false"></label>
        <button type="button" aria-label="Add Accepted Port" disabled={!isPort(listen.port) || !listen.from.trim()} onclick={addListen}>Add</button>
      </div>
      <small>Enter hostnames, or host for this host. A port that is in the list keeps its callers.{peers.length ? ' For a machine on a paired host, enter the name of that host first: ' + peers[0].name + '/web' : ''}</small>
      {@render rows(draft.listen, edits.remove_listen, edits.add_listen.map(n => 'Port ' + n.port + ' from ' + n.from), i => edits!.add_listen.splice(i, 1), 'No connections')}
    </fieldset>
    <fieldset><legend>Host Commands</legend>
      <label class="check"><input type="checkbox" bind:checked={edits.host_exec}> Allow commands and file copies from this host</label>
    </fieldset>
    </div>
    </div>
    <div class="dialog-body">
    <p>The edit keeps all other settings of the policy.{draft.unlisted?.length ? ' This includes settings that Desktop does not know: ' + draft.unlisted.join(', ') + '.' : ''}</p>
    </div>
    <div class="actions sticky">
      {@render news()}
      {#if review?.error}
        <div class="notice warning" role="alert"><strong>{review.error}</strong>{#each review.problems ?? [] as text}<p>{text}</p>{/each}</div>
      {/if}
      {#if held && (count || typed)}<small role="alert">This edit has changes. Cancel discards them.</small>{/if}
      <button class="primary" disabled={reviewing || (!count && !typed)}>{reviewing ? 'Reviewing…' : 'Review Changes'}</button>
      <button type="button" onclick={() => close(false)}>Cancel</button>
    </div>
  </form>
{/if}
