<script lang="ts">
  import { onMount, type Snippet } from 'svelte'
  import PolicyReview from './PolicyReview.svelte'
  import { desktop, type Comparison, type Machine, type NetworkActivityRow, type Outcome } from './desktop'

  // One read-only rule for a site that Scuro refused. Nothing changes until the
  // user applies the review.
  let { m, row, busy, apply, close, news }: {
    m: Machine, row: NetworkActivityRow, busy: boolean, apply: (m: Machine, token: string) => Promise<Outcome | undefined>,
    close: (outcome?: Outcome, review?: Comparison) => void, news: Snippet,
  } = $props()
  let alive = true
  let review = $state<Comparison>()

  async function open() {
    review = undefined
    const next = await desktop().ReviewRule(row.site).catch(() => ({ error: 'Desktop could not read the review. Try again.' }) as Comparison)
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

<h3 tabindex="-1" {@attach title => title.focus()}>Review Rule</h3>
<dl>
  <dt>Site</dt><dd>{row.dest}</dd>
  <dt>Access</dt><dd>Read-only</dd>
</dl>
<div class="dialog-body">
  <p>Scuro has not looked up this name. Check that it is the site that you want.</p>
  <p>Programs in the machine can then read from this site. They can still send data to it in web addresses and headers.
    A git clone over HTTPS and most APIs need full access, which only Edit Policy can give.</p>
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
