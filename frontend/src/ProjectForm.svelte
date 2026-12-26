<script lang="ts">
  import { untrack, type Snippet } from 'svelte'
  import { validName, type Machine, type Project, type ProjectRequest } from './desktop'

  // What to add, connect or rename. The first two go on to a review.
  let { kind, project, machines, busy, name, review, rename, close, news }: {
    kind: 'add' | 'connect' | 'rename', project: Project, machines: Machine[] | null, busy: boolean,
    name: (hostname: string) => string,
    review: (request: Partial<ProjectRequest> & Pick<ProjectRequest, 'action'>) => Promise<string>, // why there is none
    rename: (name: string) => Promise<boolean>, close: () => void, news: Snippet,
  } = $props()
  const title = $derived({ add: 'Add Machine', connect: 'Connect Machines', rename: 'Rename Project' }[kind])
  const members = $derived(project.members.map(m => m.name))
  // Scuro reads the saved policy of a member.
  const free = $derived((machines ?? []).filter(m => m.actions.includes('edit') && !members.includes(m.name)))
  const full = (hostname: string) => name(hostname) === hostname ? hostname : name(hostname) + ' (' + hostname + ')'
  let machine = $state(untrack(() => free[0]?.ref ?? ''))
  let from = $state(untrack(() => members[0] ?? ''))
  let to = $state(untrack(() => members[1] ?? ''))
  let port = $state<number | null>(null)
  let next = $state(untrack(() => project.name))
  let problem = $state('')
  const ready = $derived(kind === 'add' ? free.some(m => m.ref === machine)
    : kind === 'connect' ? from !== to && members.includes(from) && members.includes(to) && Number.isInteger(port) && port! > 0 && port! < 65536
    : validName(next.trim()) && next.trim() !== project.name)

  async function submit(event: SubmitEvent) {
    event.preventDefault()
    if (busy || !ready) return
    problem = ''
    if (kind === 'add') problem = await review({ action: 'add', machine })
    else if (kind === 'connect') problem = await review({ action: 'connect', from, to, port: port! })
    else if (await rename(next.trim())) close()
  }
</script>

<h3>{title}</h3>
<form onsubmit={submit}>
  <div class="dialog-body">
    {#if kind === 'add'}
      {#if free.length}
        <!-- svelte-ignore a11y_autofocus -->
        <label class="field">Machine<select bind:value={machine} disabled={busy} autofocus>
          {#each free as m}<option value={m.ref}>{full(m.name)}</option>{/each}
        </select></label>
        <p>A machine can be in more than one project. Adding it does not change its policy.</p>
      {:else}
        <p>{machines ? 'Every saved machine of this account is in the project already.' : 'The machine list is unavailable. Refresh, then try again.'}</p>
      {/if}
    {:else if kind === 'connect'}
      <div class="fields">
        <!-- svelte-ignore a11y_autofocus -->
        <label class="wide">From<select bind:value={from} disabled={busy} autofocus>{#each members as m}<option value={m}>{full(m)}</option>{/each}</select></label>
        <label class="wide">To<select bind:value={to} disabled={busy}>{#each members as m}<option value={m}>{full(m)}</option>{/each}</select></label>
        <label>Port<input type="number" min="1" max="65535" step="1" placeholder="5432" bind:value={port} readonly={busy}></label>
      </div>
      <p>{from === to ? 'Select two different machines.' : `${name(from)} can then open connections to this port of ${name(to)}.`}</p>
    {:else}
      <!-- svelte-ignore a11y_autofocus -->
      <label class="field">Name<input bind:value={next} maxlength="63" autocomplete="off" spellcheck="false" autofocus readonly={busy}></label>
      <p>Use lowercase letters, digits or hyphens. Start with a letter. Only the name of the project changes.</p>
    {/if}
  </div>
  <div class="actions sticky">
    {@render news()}
    {#if problem}<div class="notice warning" role="alert">{problem}</div>{/if}
    {#if kind !== 'add' || free.length}<button class="primary" disabled={busy || !ready}>{kind === 'rename' ? 'Save Name' : busy ? 'Reviewing…' : 'Review Changes'}</button>{/if}
    <button type="button" disabled={busy} onclick={close}>Cancel</button>
  </div>
</form>
