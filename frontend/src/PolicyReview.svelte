<script lang="ts">
  import type { Snippet } from 'svelte'
  import type { Comparison, Edit } from './desktop'

  // One review of a policy change, with the action that it allows.
  let { review, busy, apply, children }: { review: Comparison, busy: boolean, apply: () => void, children?: Snippet } = $props()
  const both = $derived(review.live && !!review.now?.length && JSON.stringify(review.now) === JSON.stringify(review.next))
  const kinds = { added: 'Added', removed: 'Removed', changed: 'Changed' } as const
</script>

{#snippet edits(rows: Edit[] | null, none: string)}
  {#if rows?.length}
    <dl>
      {#each ['added', 'removed', 'changed'] as const as kind}
        {#if rows.some(r => r.kind === kind)}<dt class={kind}>{kinds[kind]}</dt><dd>{#each rows.filter(r => r.kind === kind) as r}<div>{r.text}</div>{/each}</dd>{/if}
      {/each}
    </dl>
  {:else}<p class="empty">{none}</p>{/if}
{/snippet}

<div class="comparison" role="status">
  {#if review.live}
    <h3>{both ? 'Changes Now and at the Next Start' : 'Changes Now'}</h3>
    {@render edits(review.now, 'None. The running machine already uses these rules.')}
  {/if}
  {#if !both}
    <h3>Changes at the Next Start</h3>
    {@render edits(review.next, review.unclear ? 'The saved policy differs, but Scuro did not list the changes.' : 'None. The saved policy already has these settings.')}
  {/if}
</div>
{#if review.token}
  <div class="dialog-body">
    <p>
      {#if !review.live}The machine is stopped. It uses this policy from its next start.
      {:else if review.now?.length}The new rules take effect at once and stay after a restart. Open connections that they deny are closed.
      {:else}The rules of the running machine do not change. Its next start uses this policy.{/if}
      {#if review.only_removes}<strong>These changes only remove access.</strong>{/if}
    </p>
  </div>
{/if}
{#if review.token || children}
  <div class="actions sticky">
    {#if review.token}<button class="primary" disabled={busy} onclick={apply}>{review.live && review.now?.length ? 'Apply Now' : 'Save for Next Start'}</button>{/if}
    {@render children?.()}
  </div>
{/if}
