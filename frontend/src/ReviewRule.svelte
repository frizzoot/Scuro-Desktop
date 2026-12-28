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
    const sent = review!
    const outcome = await apply(m, sent.token)
    if (!alive || !outcome) return
    if (outcome.comparison) review = outcome.comparison
    else if (outcome.status === 'rejected') review = { ...sent, token: '' } // the reason is above the buttons
    else close(outcome, sent)
  }
</script>

<h3 tabindex="-1" {@attach title => title.focus()}>{action === 'block' ? 'Block Site' : 'Allow Site'}</h3>
<dl>
  <dt>Site</dt><dd>{row.dest}</dd>
  <dt>Access</dt><dd>{{ read: 'Read-only', full: 'Full', block: 'None' }[action]}</dd>
</dl>
<div class="dialog-body">
  {#if action === 'block'}
  <p>Programs in the machine can then not connect to this site any more. Open connections to it are closed.</p>
  {#if review?.wide?.length}<div class="notice warning">{review.wide.length === 1 ? 'A rule allows' : 'Rules allow'} more than this site: {review.wide.join(', ')}.
    To block it, this change closes the same port for all of them.</div>{/if}
  {:else}
  <p>Scuro has not looked up this name. Check that it is the site that you want.</p>
  {#if action === 'full'}<p>Programs in the machine can then send any data to this site. Read-only access is not enough for this connection.</p>
  {:else}<p>Programs in the machine can then read from this site. They can still send data to it in web addresses and headers.
    A git clone over HTTPS and most APIs need full access, which <b>Edit Policy</b> can give.</p>{/if}
  {/if}
  {#if review?.replaces_saved}<div class="notice warning">The policy saved for the next start is different. This change starts from the rules in force and replaces the saved policy.</div>{/if}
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
  <PolicyReview {review} {busy} apply={confirm}>
    {@render news()}
    {#if !review.token}<button disabled={busy} onclick={open}>Review Again</button>{/if}
    <button disabled={busy} onclick={() => close()}>Cancel</button>
  </PolicyReview>
{/if}
