<script lang="ts">
  import { onMount } from 'svelte'
  import type { Edit, ProjectReview } from './desktop'

  // One review of a change to a project, with the action that it allows.
  let { review, busy, name, confirm, cancel }: {
    review: ProjectReview, busy: boolean, name: (hostname: string) => string, confirm: () => void, cancel: () => void,
  } = $props()
  let box: HTMLElement
  onMount(() => box.focus({ preventScroll: true }))

  const route = $derived(name(review.from) + ' to ' + name(review.to))
  const words = $derived({
    add: { title: `Add ${name(review.member)} to ${review.project}?`, button: 'Add Machine', text: 'The project then lists the access that the policy of this machine gives. No policy changes.' },
    remove: { title: `Remove ${name(review.member)} from ${review.project}?`, button: 'Remove from Project', text: 'The machine and its policy stay as they are.' },
    connect: { title: `Connect ${route} on port ${review.port}?`, button: 'Connect', text: `${name(review.from)} can then open connections to this port of ${name(review.to)}.` },
    disconnect: { title: `Disconnect ${route} on port ${review.port}?`, button: 'Disconnect', text: `${name(review.from)} can then no longer use this port of ${name(review.to)}.` },
    accept: { title: `Accept the current access in ${review.project}?`, button: 'Accept', text: 'The project then lists exactly what the policies allow now. No policy changes.' },
    delete: { title: `Delete the project ${review.project}?`, button: 'Delete Project', text: 'Scuro deletes the project file. You cannot undo this. The machines, their policies and their storage stay.' },
  }[review.action])
  const danger = $derived(review.action === 'delete' || review.action === 'remove')
  const when = { now: 'Now and at the next start', next_start: 'At the next start', file: '' }
  const none = $derived(!review.token)
  // The saved policy of a running machine often gets the same change.
  const twice = (p: NonNullable<ProjectReview['policies']>[number]) => !!p.changes?.length && !!p.saved?.length && JSON.stringify(p.changes) !== JSON.stringify(p.saved)
  const machines = (rows: string[]) => rows.map(name)
</script>

{#snippet edits(rows: Edit[] | null)}
  {#each rows ?? [] as r}<div><span class={'edit ' + r.kind}>{{ added: 'Added', removed: 'Removed', changed: 'Changed' }[r.kind]}</span> {r.text}</div>{/each}
{/snippet}
{#snippet row(title: string, rows: string[] | null)}
  {#if rows?.length}<dt>{title}</dt><dd>{#each rows as text}<div>{text}</div>{/each}</dd>{/if}
{/snippet}

<div class={['notice', 'removal', { error: danger && !none, warning: review.action === 'connect' && !none }]} role="alertdialog" aria-label={words.title} tabindex="-1" bind:this={box}>
  <strong>{none ? 'Nothing to change' : words.title}</strong>
  <p>{none ? 'The project and the policies already match this request.' : words.text}</p>
  {#if review.listed?.length || review.policies?.length || review.blocked?.length || review.stays?.length || review.unknown?.length || review.also?.length || review.action === 'delete'}
    <dl>
      {#each review.policies ?? [] as p}
        <dt>Policy of {name(p.member)}</dt>
        <dd>{@render edits(p.changes?.length ? p.changes : p.saved)}
          <small>{p.file ? 'In the policy file ' + p.file : twice(p) ? 'Now' : when[p.when]}</small>
          {#if twice(p)}{@render edits(p.saved)}<small>At the next start</small>{/if}
        </dd>
      {/each}
      {#if review.listed?.length}<dt>Project List</dt><dd>{@render edits(review.listed)}</dd>{/if}
      {@render row('Does Not Work', review.blocked)}
      {#if review.action === 'delete'}
        {@render row('Machines That Stay', machines(review.machines ?? []))}
        {#if !review.folder}{@render row('Files That Stay', [...review.files ?? [], ...review.more_files ? ['More files'] : []])}{/if}
      {/if}
      {@render row('Access That Stays', review.stays)}
      {@render row('Also in Projects', review.also)}
      {@render row('Unknown', review.unknown)}
    </dl>
  {/if}
  {#if review.action === 'remove' && review.stays?.length}
    <p>To end this access, disconnect the machines before you remove this one, or edit its policy.</p>
  {/if}
  <div class="actions">
    {#if !none}<button class={danger ? 'danger' : 'primary'} disabled={busy} onclick={confirm}>{words.button}</button>{/if}
    <button onclick={cancel}>{none ? 'Close Review' : 'Cancel'}</button>
  </div>
</div>
