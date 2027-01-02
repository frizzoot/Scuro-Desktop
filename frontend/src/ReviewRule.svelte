<script lang="ts">
  import { onMount, type Snippet } from 'svelte'
  import PolicyReview from './PolicyReview.svelte'
  import { desktop, type Comparison, type Machine, type NetworkActivityRow, type Outcome, type SiteAction } from './desktop'

  // Access to one site of the list, or its end. Nothing changes until the
  // user applies the review.
  let { m, row, action, busy, apply, close, news }: {
    m: Machine, row: NetworkActivityRow, action: SiteAction, busy: boolean, apply: (m: Machine, token: string) => Promise<Outcome | undefined>,
    close: (outcome?: Outcome, review?: Comparison) => void, news: Snippet,
  } = $props()
  let alive = true
  let review = $state<Comparison>()
  let sent = $state(false) // until the window has the result
  const port = $derived(row.dest.slice(row.dest.lastIndexOf(':') + 1))
  const others = (rule: string) => rule === '*' ? 'every host' : rule.includes('/') ? 'every address in ' + rule : 'every host matching ' + rule

  async function open() {
    review = undefined
    const next = await desktop().ReviewRule(row.site, action).catch(() => ({ error: 'Desktop could not read the review. Try again.' }) as Comparison)
    if (alive) review = next
  }
  onMount(() => {
    void open()
    return () => { alive = false }
  })
  async function confirm() {
    if (sent || !review?.token) return
    const now = review
    sent = true
    const outcome = await apply(m, now.token)
    if (!alive) return
    if (outcome && !outcome.comparison && outcome.status !== 'rejected') return close(outcome, now)
    sent = false
    if (outcome) review = outcome.comparison ?? { ...now, token: '' } // the reason of a refusal is above the buttons
  }
</script>

<h3 tabindex="-1" {@attach title => title.focus()}>{{ read: 'Allow Read-Only Access', full: 'Allow Full Access', block: 'Block Site' }[action]}</h3>
<dl>
  <dt>Machine</dt><dd>{m.label || m.name}{#if m.label && m.label !== m.name}<small>{m.name}</small>{/if}</dd>
  <dt>Site</dt><dd>{row.dest}</dd>
  <dt>New Access</dt><dd>{{ read: 'Read-only', full: 'Full', block: 'None' }[action]}</dd>
</dl>
<div class="dialog-body">
  {#if action === 'block'}
  <p>Programs in the machine can then not connect to port {port} of this site. Open connections that are no longer allowed are closed.</p>
  {#if review?.wide?.length}<div class="notice warning"><strong>This affects more than this site</strong>
    <p>This also removes access to port {port} for {review.wide.map(others).join(', and for ')}.</p></div>{/if}
  {:else}
  <p>Scuro does not verify who operates this site. Check that the name is correct.</p>
  {#if action === 'full'}<p>Programs in the machine can then send any data to this site on port {port}.</p>
  {:else}<p>Programs in the machine can then read from this site. They can still send data to it in web addresses and headers.
    A git clone over HTTPS and most APIs need full access, which <b>Edit Policy</b> can give.</p>{/if}
  {/if}
  {#if review?.replaces_saved}<div class="notice warning"><strong>This replaces changes that wait for the next start</strong>
    <p>The policy saved for the next start is different. This change starts from the active rules and replaces the saved policy.</p></div>{/if}
</div>
{#if !review}
  <p class="empty" role="status" aria-busy="true">Reading the review…</p>
  <div class="actions sticky">{@render news()}<button onclick={() => close()}>Cancel</button></div>
{:else if review.error}
  <div class="actions sticky">
    {@render news()}
    <div class="notice warning" role="alert">{review.error}</div>
    <button onclick={open}>Try Again</button>
    <button onclick={() => close()}>Back</button>
  </div>
{:else}
  <PolicyReview {review} busy={busy || sent} apply={confirm} now={action === 'block' && review.wide?.length ? 'Block Port for Listed Rules' : undefined} tone={action === 'block' ? 'pause' : undefined}>
    {@render news()}
    {#if !review.token}<button disabled={busy || sent} onclick={open}>Review Again</button>{/if}
    <button disabled={busy || sent} onclick={() => close()}>Cancel</button>
  </PolicyReview>
{/if}
