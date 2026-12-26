<script lang="ts">
  import { onMount, tick } from 'svelte'
  import DetailDialog from './DetailDialog.svelte'
  import Icon, { type IconName } from './Icon.svelte'
  import Notice from './Notice.svelte'
  import ProjectForm from './ProjectForm.svelte'
  import ProjectReview from './ProjectReview.svelte'
  import type { Trail } from './navigation'
  import type { Relations } from './relations'
  import { desktop, projectSummary, projectTone, ruleDetail, type Machine, type Operation, type Outcome, type Overview, type Project, type ProjectMember, type ProjectRequest, type ProjectReview as Review, type ProjectRule, type Route } from './desktop'

  let { project, trail, data, relations, op, apply, rename, inspect, openRoute }: {
    project: Project, trail: Trail, data: Overview, relations: Relations, op?: Operation,
    apply: (p: Project, review: Review) => Promise<Outcome | undefined>,
    rename: (p: Project, name: string) => Promise<Outcome | undefined>,
    inspect: (m: Machine) => void, openRoute: (r: Route) => void,
  } = $props()
  // The parts that make a rule the same one after another read.
  const ruleKey = (c: ProjectRule) => ['rules', c.check, c.from, c.to, c.port, c.listed].join(' ')
  // A policy file can name a machine of this host, but it is not that machine.
  const machine = (m: ProjectMember) => m.kind === 'vm' ? relations.machine(m.name) : undefined
  const name = (hostname: string) => {
    const m = project.members.find(m => m.name === hostname)
    return (m?.kind === 'file' ? '' : relations.machine(hostname)?.label) || hostname
  }
  const member = (hostname: string) => project.members.some(m => m.name === hostname)

  let alive = true
  let form = $state<'' | 'add' | 'connect' | 'rename'>('')
  let review = $state<Review>()
  let problem = $state('') // why there is no review
  let reviewing = $state(false)
  let sent = $state(false) // the operation on screen started here
  let bar = $state<HTMLElement>()
  let opener: HTMLElement | undefined
  let last = ''
  const busy = $derived(!!op && !op.outcome)
  const readable = $derived(project.status !== 'Invalid')
  onMount(() => () => { alive = false })

  // The actions at the side. A line keeps each group apart from the next one.
  type Command = { name: string, icon: IconName, text: string, run: (event: MouseEvent) => void }
  const groups = $derived.by(() => {
    const add: Command = { name: 'add', icon: 'Add', text: 'Add Machine', run: e => open(e, 'add') }
    const connect: Command = { name: 'connect', icon: 'Network', text: 'Connect Machines', run: e => open(e, 'connect') }
    const accept: Command = { name: 'accept', icon: 'Check', text: 'Accept Current Access', run: e => start(e, { action: 'accept' }) }
    const rename: Command = { name: 'rename', icon: 'Label', text: 'Rename', run: e => open(e, 'rename') }
    const remove: Command = { name: 'delete', icon: 'Remove', text: 'Delete Project', run: e => start(e, { action: 'delete' }) }
    if (!readable) return [[remove]]
    return [project.members.length > 1 ? [add, connect] : [add], ...project.status === 'Fail' ? [[accept]] : [], [rename], [remove]]
  })

  function show(kind: typeof form) {
    review = undefined
    problem = ''
    sent = false
    form = last = kind
  }
  // The control that opened a form or a review takes the focus back.
  function restore() {
    void tick().then(() => {
      if (!alive) return
      const from = opener?.isConnected ? opener : bar?.querySelector<HTMLElement>(`[data-open="${last}"]`) ?? bar?.querySelector('button')
      from?.focus()
    })
  }
  function cancel() {
    form = ''
    review = undefined
    restore()
  }
  // The reason why there is no review, or empty.
  async function preview(request: Partial<ProjectRequest> & Pick<ProjectRequest, 'action'>) {
    reviewing = true
    sent = false
    review = undefined
    problem = ''
    const next = await desktop().PreviewProject({ machine: '', member: '', from: '', to: '', port: 0, ...request, ref: project.ref })
      .catch(() => ({ error: 'Desktop could not read the review. Try again.' }) as Review)
    if (!alive) return ''
    reviewing = false
    if (next.error) return next.error
    form = ''
    review = next
    return ''
  }
  async function start(event: MouseEvent, request: Parameters<typeof preview>[0]) {
    opener = event.currentTarget as HTMLElement
    last = request.action
    problem = await preview(request)
  }
  function open(event: MouseEvent, kind: typeof form) {
    opener = event.currentTarget as HTMLElement
    show(kind)
  }
  async function confirm() {
    const reviewed = review!
    review = undefined
    sent = true
    const outcome = await apply(project, reviewed)
    if (!alive) return
    if (outcome?.project) review = outcome.project
    else restore()
  }
  async function saveName(next: string) {
    sent = true
    const outcome = await rename(project, next)
    // The reason for a refusal is above the buttons. The name stays for a correction.
    if (!outcome || outcome.status === 'rejected') return false
    restore()
    return true
  }
</script>

{#snippet progress()}{#if sent && op}<Notice {op} />{/if}{/snippet}
<DetailDialog {...trail} kind="project" title={'Project ' + project.name} busy={reviewing || (sent && busy)}>
  {#if form}
    <div data-form="short">
      {#key form}<ProjectForm kind={form} {project} machines={data.machines} busy={busy || reviewing} {name} review={preview} rename={saveName} close={cancel} news={progress} />{/key}
    </div>
  {:else}
  <div class="controlled">
  <div class="side commands" role="group" aria-label="Actions" bind:this={bar}>
    {#each groups as group, i}
      {#if i}<hr>{/if}
      {#each group as c (c.name)}
        <button data-open={c.name} data-action={c.name === 'delete' ? 'remove' : undefined} disabled={busy || reviewing} onclick={c.run}><Icon name={c.icon} size={16}/>{c.text}</button>
      {/each}
    {/each}
  </div>
  <div class="facts">
  <div class="columns">
  <div>
  <dl>
    <dt>Check</dt><dd><span class={'state ' + projectTone(project.status)}>{project.status}</span><small>{projectSummary(project)}</small></dd>
    {#if readable && project.members.length}<dt>Listed Routes</dt><dd>{project.routes}</dd>{/if}
  </dl>
  {#if project.status === 'Invalid'}
    <div class="notice error" role="note"><strong>Scuro cannot read this project</strong>
      <p>{project.problem || 'Scuro did not give a reason.'}</p><p>Its machines and their access are unchanged.</p></div>
  {:else if project.reason === 'no_members'}
    <p class="empty">Add the machines that work together.</p>
  {:else if project.reason === 'policies_changing'}
    <div class="notice warning" role="note">The policies changed while Scuro read them, so there are no results. Refresh to check again.</div>
  {:else if project.reason === 'policy_unreadable' || project.members.some(m => m.problem)}
    <div class="notice warning" role="note">Scuro could not read every policy. It did not check all rules.</div>
  {:else if project.status === 'Unknown' || project.status === 'Incomplete'}
    <div class="notice warning" role="note">Scuro did not give a clear result. Check this project in a terminal.</div>
  {:else if project.status === 'Pass'}
    <p class="empty">The policies allow exactly what the project lists. Scuro has not tested the connections.</p>
  {/if}
  {#if project.members.length}
    <h3 data-section="members">Members</h3>
    <table>
      <thead><tr><th>Name</th><th>State</th><th><span class="sr">Actions</span></th></tr></thead>
      <tbody>
        {#each project.members as m}
          {const vm = $derived(machine(m))}
          <tr>
            <td>{#if vm}<button class="name" data-focus={'members ' + vm.name} onclick={() => inspect(vm)}>{vm.label || vm.name}</button>{#if vm.label && vm.label !== m.name}<small class="value">{m.name}</small>{/if}
              {:else}{m.name}{/if}
              {#if m.kind === 'file'}<small class="value">{m.file}</small>{/if}
              {#if m.problem}<small class="warning">{m.problem}</small>{/if}</td>
            <td>{#if vm}<span class={'state ' + vm.state}>{vm.state}</span>{:else if m.kind === 'file'}Policy file{:else if data.machines && !data.machines.some(x => x.name === m.name)}Not listed{:else}Unknown{/if}</td>
            <td class="act"><button class="text-button" disabled={busy || reviewing} aria-label={'Remove ' + name(m.name)} onclick={e => start(e, { action: 'remove', member: m.name })}>Remove</button></td>
          </tr>
        {/each}
      </tbody>
    </table>
  {/if}
  </div>
  {#if project.checks.length}
    <div>
    <h3 data-section="rules">Rules</h3>
    <table>
      <thead><tr><th>Rule</th><th>Listed</th><th>Found</th><th>Result</th><th><span class="sr">Actions</span></th></tr></thead>
      <tbody>
        {#each project.checks as c}
          {const route = $derived(relations.blocked(c, project))}
          {const detail = $derived(route?.note || ruleDetail(c))}
          {const text = $derived(c.check === 'host_exec' ? 'Host commands in ' + c.to : c.from + ' to ' + c.to + ' on port ' + c.port)}
          <tr>
            <td>{#if route}<button class="name" data-focus={ruleKey(c)} onclick={() => openRoute(route)}>{text}</button>{:else}<span data-focus={ruleKey(c)} tabindex="-1">{text}</span>{/if}{#if detail}<small>{detail}</small>{/if}</td>
            <td>{c.listed ? 'Yes' : 'No'}</td>
            <td class="short">{c.found || 'Unknown'}</td>
            <td><span class={'state ' + projectTone(c.result)}>{c.result || 'Unknown'}</span></td>
            <td class="act">
              {#if c.check === 'route'}
                {const ends = $derived({ from: c.from, to: c.to, port: c.port })}
                {#if c.listed && c.result === 'Fail' && member(c.from) && member(c.to)}
                  <button class="text-button" disabled={busy || reviewing} aria-label={'Connect ' + text} onclick={e => start(e, { action: 'connect', ...ends })}>Connect</button>
                {/if}
                <button class="text-button" disabled={busy || reviewing} aria-label={'Disconnect ' + text} onclick={e => start(e, { action: 'disconnect', ...ends })}>Disconnect</button>
              {/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
    </div>
  {/if}
  </div>
  <div class="news">
    {@render progress()}
    {#if problem}<div class="notice warning" role="alert">{problem}</div>{/if}
    {#if review}<ProjectReview {review} {busy} {name} {confirm} {cancel} />{/if}
  </div>
  </div>
  </div>
  {/if}
</DetailDialog>
