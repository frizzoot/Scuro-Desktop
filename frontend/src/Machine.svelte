<script lang="ts" module>
  const titles = { details: 'Details', live: 'Live View', network: 'Network Activity' }
  export type View = keyof typeof titles
</script>

<script lang="ts">
  import { onMount, tick, untrack, type Snippet } from 'svelte'
  import Icon from './Icon.svelte'
  import Notice from './Notice.svelte'
  import Rules from './Rules.svelte'
  import RemoveReview from './RemoveReview.svelte'
  import EditPolicy from './EditPolicy.svelte'
  import EditLabel from './EditLabel.svelte'
  import CloneMachine from './CloneMachine.svelte'
  import CopyFiles from './CopyFiles.svelte'
  import CheckLine from './CheckLine.svelte'
  import CopyText from './CopyText.svelte'
  import NetworkActivity from './NetworkActivity.svelte'
  import ReviewRule from './ReviewRule.svelte'
  import LiveView from './LiveView.svelte'
  import type Terminal from './Terminal.svelte'
  import { depart, leaving } from './leaving.svelte'
  import { pasted } from './terminal'
  import { LiveTerminal } from './liveTerminal.svelte'
  import { blockText } from './live'
  import { arrangement, Watch } from './watch.svelte'
  import { asks, commandOf, icons, slots, waits, type Command } from './finder'
  import { changes, desktop, inTerminal, memory, openIn, powerEffect, savePolicy, saveText, sentence, translated, upgradeState, upgradeSteps, type Action, type Asked, type Check, type CheckPart, type Clone, type Comparison, type CopyRequest, type Details, type Launch, type Machine, type Mark, type NetworkActivity as Network, type NetworkActivityRow, type Seek, type SiteAction, type Operation, type Outcome, type Peer, type Removal, type Saved, type TerminalAction, type Upgrade } from './desktop'
  import type { CollapsibleSection, SectionFlags } from './preferences'

  // Everything here belongs to one reference. Another boot gets a new component.
  let { m, replaced, op, busy, transfer, copy, endCopy, connect, change, remove, apply, setLabel, clone, refresh, machines, peers, upgrades, rebuild, suggestion, form, view = $bindable(), host, seek, made, openCopied, collapsed = {}, toggleSection, children }: {
    m: Machine, op?: Operation, busy: boolean, connect: boolean,
    replaced: boolean, // outside Desktop, while this window was open
    transfer?: Operation, // the latest copy, which can be with another machine
    copy: (m: Machine, request: CopyRequest, text: string) => Promise<Outcome | undefined>, endCopy: () => void,
    change: (m: Machine, action: Action) => void,
    remove: (m: Machine, token: string) => Promise<Outcome | undefined>,
    apply: (m: Machine, token: string) => Promise<Outcome | undefined>,
    setLabel: (m: Machine, label: string) => Promise<Outcome | undefined>,
    clone: (m: Machine, review: Clone) => Promise<Outcome | undefined>, refresh: () => void,
    machines: Machine[], // to find a label that is in use
    peers: Peer[],
    upgrades: Upgrade[], // the components of the host
    rebuild?: (image: string) => void, // opens the review of a new build of an image
    suggestion: string, // opens the policy for an edit with this advice
    form: string, // the action that a list asked for
    view: View, // the tab, which stays when the machine starts again
    host: string, // the selected host and the user
    seek?: Seek, // the row of the network activity that a list asked for
    made: string, openCopied: () => void, // the hostname of the copy that the last clone saved
    collapsed?: SectionFlags<CollapsibleSection>, toggleSection?: (id: CollapsibleSection) => void,
    children: Snippet, // the related items
  } = $props()
  const name = $derived(m.label || m.name)
  const old = $derived(m.ref ? upgrades.find(u => u.component === 'machines' && u.name === m.name && u.state === 'outdated') : undefined)
  let alive = true
  let details = $state<Details>()
  let confirming = $state<Asked>()
  let removal = $state<Removal>()
  let reviewing = $state(false)
  let advice = $state(untrack(() => suggestion))
  const wanted = untrack(() => form)
  let editing = $state(untrack(() => !!suggestion || wanted === 'edit'))
  let ruling = $state.raw<{ row: NetworkActivityRow, action: SiteAction }>() // the site whose access is under review
  let filter = $state('')
  let find = $state.raw(untrack(() => seek))
  let network = $state.raw<Network>()
  let mark = $state.raw<Mark>()
  let back = $state.raw<Seek>() // the row of Live View that had the review
  let facts = $state<HTMLElement>()
  // Only a live machine has a record of the network.
  const live = $derived(!!m.ref && (m.state === 'running' || m.state === 'paused') && (!details || !!details.error || details.live))
  // Live View keeps its last values after the machine has stopped.
  const watch = new Watch(untrack(() => m.ref))
  const tabs = $derived((['details', 'live', 'network'] as const).filter(t => t === 'details' || (t === 'live' ? live && m.actions.includes('watch') || !!watch.state : live)))
  const tab = $derived(tabs.includes(view) ? view : 'details')
  // A terminal in Live View. It stays when the user looks at another tab.
  const embedded = new LiveTerminal(untrack(() => m.ref), why => {
    if (alive) launch = why
  })
  let shell = $state<Terminal>()
  let question = $state.raw<{ title: string, text: string, quote?: string, yes: string, stops?: boolean, run: () => void }>()
  const embeds = $derived(tab === 'live' && m.actions.includes('embed'))
  function openHere(action: 'terminal' | 'shell') {
    launch = question = undefined
    if (arrangement.layout === 'network') arrangement.layout = 'both'
    if (embedded.runs) return void tick().then(() => shell?.type())
    embedded.open(action === 'terminal')
  }
  function askFirst(what: NonNullable<typeof question>) {
    confirming = removal = undefined
    question = what
  }
  function answer(yes: boolean) {
    const { run } = question!
    question = undefined
    if (yes) run()
    void tick().then(() => shell?.type())
  }
  function askPaste(text: string, paste: () => void) {
    const { lines, first, more } = pasted(text)
    askFirst({ title: lines === 1 ? 'Paste a line and its end?' : 'Paste ' + lines.toLocaleString() + ' lines?', quote: first, yes: 'Paste', run: paste,
      text: (lines === 1 ? 'It' : 'Each line') + ' can run as a command in ' + name + ' at once.' + (more ? ' These are the first ' + (lines - more) + ' lines.' : '') })
  }
  const askClose = (run: () => void) => askFirst({ title: 'Close the terminal of ' + name + '?', text: 'The programs that run in it stop. The machine keeps running.', yes: 'Close Terminal', stops: true, run })
  function closeTerminal() {
    const close = () => {
      const from = embedded.ssh ? 'terminal' : 'shell'
      embedded.close()
      void tick().then(() => buttons[from]?.focus({ preventScroll: true }))
    }
    if (embedded.runs) askClose(close)
    else close()
  }
  const running = $derived(embedded.runs)
  $effect(() => {
    if (!running) return
    const ask = (go: () => void) => askClose(() => {
      embedded.close()
      go()
    })
    leaving.ask = ask
    return () => {
      if (leaving.ask === ask) leaving.ask = undefined
      question = undefined
    }
  })
  let hidden = $state(document.hidden)
  const watching = $derived(tab === 'live' && !hidden)
  $effect(() => {
    if (!watching) return
    untrack(() => void watch.start())
    return () => watch.stop()
  })
  // The machine ended by itself or outside Desktop, and the lists do not say so yet.
  const over = $derived(watch.state === 'ended' && !watch.again && live)
  $effect(() => { if (over) untrack(() => { if (!busy) refresh() }) })
  // Live View shows a start of the machine that has ended, but the machine runs
  // again or its new state is not read yet. An action here would be for a start
  // that is not on screen, so none is possible until the new state is.
  const past = $derived(watch.state === 'ended' && live)
  $effect(() => { if (past) untrack(() => { confirming = removal = undefined }) })
  // Each tab keeps its place. The window scrolls the details, and the list of
  // the network scrolls by itself. Live View begins at the newest.
  const places = { details: 0, network: 0 }
  const scroller = () => (tab === 'network' ? facts?.querySelector('#view-network .list') : facts?.closest('dialog')) ?? undefined
  const leave = () => { if (tab !== 'live') places[tab] = scroller()?.scrollTop ?? 0 }
  async function select(to: View) {
    if (to !== tab) {
      leave()
      view = to
      await settle()
    }
    facts?.querySelector<HTMLElement>('#tab-' + to)?.focus({ preventScroll: true })
  }
  async function settle() {
    await tick()
    if (tab === 'live') return
    const now = scroller()
    if (now) now.scrollTop = places[tab]
  }
  // The arrow keys only move the focus. A tab opens when the user selects it.
  function move(event: KeyboardEvent) {
    const all = [...facts!.querySelectorAll<HTMLElement>('[role=tab]')]
    const at = all.indexOf(event.target as HTMLElement), n = all.length
    const to = { ArrowRight: (at + 1) % n, ArrowLeft: (at + n - 1) % n, Home: 0, End: n - 1 }[event.key]
    if (to === undefined) return
    event.preventDefault()
    all[to].focus()
  }
  let labelling = $state(wanted === 'label')
  let cloning = $state(wanted === 'clone')
  let wideClone = $state(false) // the review is on screen
  let copying = $state(false) // the form is open
  let refused = $state(false)
  const noCopy = $derived(!details ? 'Reading the policy…' : details.error ? 'The policy is unavailable.' : details.copy ? ''
    : 'The policy allows no copies. To allow them, select Edit Policy and ' + (m.ssh === 'no' ? '' : 'add port 22 from this host, or ') + 'turn on host commands.')
  let launch = $state<Launch>()
  const launching = $state<Partial<Record<TerminalAction, boolean>>>({}) // a shell waits for the machine
  let saving = $state(false) // the system dialog is open
  let saved = $state<Saved>()
  let ssh = $state<{ state: 'checking' | 'waiting' | 'ready' | 'ended' | 'timeout', detail: string }>()
  let checks = 0
  let boot = $state.raw<CheckPart[]>()
  // The details scroll, and the actions stay beside them. Each action has its
  // own place, so the list looks the same for every state of a machine.
  // Live View knows first who blocks the network, also from outside Desktop.
  const blocks = $derived((watching && watch.state === 'live' && watch.blocks) || m.network_blocks || [])
  const actions = $derived(m.actions.map(a => a !== 'block-network' && a !== 'restore-network' ? a : blocks.includes('vm') ? 'restore-network' : 'block-network'))
  const groups = $derived(slots({ ...m, actions }))
  const has = (c: Command) => (actions as string[]).includes(c)
  const first = $derived((['terminal', 'shell', 'console', 'start', 'resume'] as Command[]).find(has))
  // Live View has one terminal. The other tabs open a window of its own for each.
  const taken = (c: Command) => embeds && embedded.runs && (c === 'terminal' && !embedded.ssh || c === 'shell' && embedded.ssh)
  const why = (c: Command) => past ? watch.again ? 'Select Watch New Start in Live View first' : 'The machine has stopped'
    : has(c) ? taken(c) ? 'Close the terminal in Live View first' : c === 'copy' && noCopy
      || (c === 'shell' ? 'Opens ' + (embeds ? 'here' : 'in a separate window') + ' with scuro exec. It uses no SSH' : c === 'terminal' ? 'Opens ' + (embeds ? 'here' : 'in a separate window') + ' with scuro ssh' : undefined)
    : c === 'remove' ? 'Stop the machine first'
    : m.state !== 'running' ? 'Available when the machine runs'
    : c === 'terminal' ? 'The policy does not open SSH to this host'
    : c === 'block-network' ? 'Update Scuro to block the network of one machine'
    : c !== 'shell' ? 'Not available for this machine'
    : details && !details.error && !details.host_exec ? 'The policy does not allow commands from this host' : 'Update Scuro to open a shell in this machine'
  const buttons = $state<Partial<Record<Command, HTMLButtonElement>>>({})
  // Scuro can check the ports that the policy opens to this host.
  const ports = $derived(m.ref && m.state === 'running' ? (m.host_ports ?? []).filter(p => p !== 22 || !m.actions.includes('terminal')) : [])
  const checkable = $derived(ports.length + Number(m.actions.includes('terminal')) + Number(m.actions.includes('boot')))
  // Messages and questions have an area at the bottom, so nothing above moves.
  let reasons = $state<Record<string, string>>({}) // of the checks that failed
  const tell = (subject: string, reason: string) => { reasons[subject] = reason }
  let dismissed = $state.raw<Operation>()
  const result = $derived(op && op !== dismissed ? op : undefined)
  const failed = $derived(Object.entries(reasons).filter(([, text]) => text))
  const copied = $derived(transfer?.name === m.name && !!transfer.outcome)
  const words = $derived(copied || !!result?.outcome || !!failed.length || !!removal?.error || refused && !!noCopy || !!saved || !!launch?.error)
  function dismiss() {
    if (copied) endCopy()
    if (removal?.error) removal = undefined
    refused = false
    saved = launch = undefined
    reasons = {}
    dismissed = op
  }

  async function load() {
    details = undefined
    let next: Details | undefined
    try { next = await desktop().MachineDetails(m.ref) } catch { /* Shown as unavailable. */ }
    if (!alive) return
    details = next ?? { error: { kind: 'retry', message: 'Desktop could not read the policy.' } } as Details
    if (details.error?.kind === 'gone') refresh()
  }

  // A failed read keeps what is on screen.
  async function readAgain() {
    const next = await desktop().MachineDetails(m.ref).catch(() => undefined)
    if (!alive || !next || next.error) return false
    details = next
    return true
  }

  // The first start of Debian installs the system, which can take minutes. An
  // image that does not declare a server can have none, so it gets less time. A
  // machine that responds at once looks the same as in the other checks.
  const patience = $derived(m.ssh === 'unknown' ? 2 : 15)
  const unsure = $derived(m.ssh === 'unknown' ? 'Scuro cannot confirm that the image ' + m.image + ' has an SSH server.' : '')
  async function check(first = false) {
    if (ssh?.state === 'checking') return
    const mine = ++checks
    const end = Date.now() + patience * 60_000
    ssh = { state: first ? 'waiting' : 'checking', detail: '' }
    tell('SSH', '')
    while (Date.now() < end) {
      const r = await desktop().CheckSSH(m.ref).catch(() => ({ ready: false, ended: true, detail: 'Desktop could not check SSH.' }))
      if (!alive || mine !== checks) return
      if (r.ready || r.ended) {
        ssh = { state: r.ready ? 'ready' : 'ended', detail: '' }
        if (!r.ready) tell('SSH', r.detail)
        return
      }
      ssh = { state: 'waiting', detail: r.detail }
      await new Promise<void>(next => {
        if (!document.hidden) {
          setTimeout(next, 4000)
          return
        }
        const wake = () => {
          if (!document.hidden) {
            document.removeEventListener('visibilitychange', wake)
            next()
          }
        }
        document.addEventListener('visibilitychange', wake)
      })
      if (!alive || mine !== checks) return
    }
    ssh = { state: 'timeout', detail: '' }
    tell('SSH', ['No answer in ' + patience + ' minutes. The machine keeps running.', unsure].filter(Boolean).join(' '))
  }
  // Scuro v0.1.0-alpha.1 gives no parts, only a result.
  async function checkBoot() {
    let next: Check | undefined
    try {
      next = await desktop().CheckBoot(m.ref)
      return next
    } finally {
      boot = next?.parts ?? undefined // an old answer does not stay
    }
  }
  function stopChecking() {
    checks++
    ssh = undefined
  }
  async function terminal(action: TerminalAction) {
    if (launching[action]) return
    launching[action] = true
    launch = undefined
    launch = await openIn(action, m.ref)
    launching[action] = false
  }
  async function save() {
    if (saving) return
    saving = true
    const next = await savePolicy(m.ref)
    if (!alive) return
    saving = false
    if (!next.cancelled) saved = next
  }
  function request(action: Action) {
    confirming = removal = undefined
    stopChecking()
    change(m, action)
  }
  async function review() {
    reviewing = true
    const next = await desktop().PreviewRemove(m.ref).catch(() => ({ error: 'Desktop could not read the review. Try again.' }) as Removal)
    if (!alive) return
    removal = next
    reviewing = false
  }
  async function confirmRemoval() {
    const token = removal!.token
    removal = undefined
    const outcome = await remove(m, token)
    if (alive && outcome?.removal) removal = outcome.removal
  }

  function run(c: Command) {
    if (c === 'open' || c === 'watch') return // the tabs
    if (embeds && (c === 'terminal' || c === 'shell')) return openHere(c)
    if (inTerminal(c)) return void terminal(c)
    if (c === 'copy') return openCopy()
    if (c === 'save') return void save()
    if (c === 'remove') return void review()
    if (c === 'edit' || c === 'label' || c === 'clone') {
      confirming = removal = undefined
      if (c === 'edit') editing = true
      else if (c === 'label') labelling = true
      else cloning = true
      return
    }
    // A second click on the same button must not answer the question.
    if (asks(c)) {
      removal = undefined
      confirming = c
      return
    }
    request(c)
  }
  function openCopy() {
    if (noCopy) {
      refused = !!details
      return
    }
    confirming = removal = undefined
    copying = true
    if (transfer?.outcome) endCopy()
  }
  // The focus goes back to the button that asked.
  function decline(c: Asked | 'remove') {
    confirming = removal = undefined
    void tick().then(() => buttons[c]?.focus({ preventScroll: true }))
  }
  function closeEdit(applied: boolean) {
    editing = false
    if (applied) {
      advice = ''
      // The list and the reviewed rule are older than this policy. The list is
      // read again when it is open.
      network = undefined
      mark = undefined
      void load()
    }
    void settle().then(() => buttons.edit?.focus({ preventScroll: true }))
  }
  function reviewRule(row: NetworkActivityRow, action: SiteAction) {
    leave()
    confirming = removal = undefined
    ruling = { row, action }
  }
  // Read the place in the record before the user tries again. A lost reply gets
  // no mark, because the rule can be missing.
  async function closeRule(outcome?: Outcome, review?: Comparison) {
    const { row, action } = ruling!
    if (outcome) {
      const [next, current] = await Promise.all([desktop().NetworkActivity(m.ref).catch(() => undefined), readAgain()])
      if (!alive) return
      network = next ?? { error: { kind: 'retry', message: 'Desktop could not read the network activity.' } } as Network
      mark = (outcome.status === 'done' || outcome.status === 'partial') && review?.now?.length
        ? { unsaved: outcome.status === 'partial', action, site: row.site, epoch: next?.epoch ?? '', seq: next?.seq ?? 0, dropped: next?.dropped ?? 0, read: network } : undefined
      if (!current) void load() // says why
    }
    ruling = undefined
    await settle()
    const seek = { dest: row.dest, result: row.result, request: row.request, action }
    if (tab === 'live') back = seek
    else find = seek
  }
  function closeCopy() {
    copying = false
    void tick().then(() => buttons.copy?.focus({ preventScroll: true }))
  }
  function closeClone() {
    cloning = false
    void tick().then(() => buttons.clone?.focus({ preventScroll: true }))
  }
  function closeLabel() {
    labelling = false
    void tick().then(() => buttons.label?.focus({ preventScroll: true }))
  }

  onMount(() => {
    if (m.ref) void load().then(() => { if (!alive) return
      if (wanted === 'copy') openCopy()
    })
    if (wanted === 'shell') void terminal('shell')
    if (wanted === 'remove') void review()
    if (wanted === 'restart' && m.actions.includes('restart')) run('restart')
    if (connect && m.actions.includes('terminal')) void check(true)
    return () => {
      alive = false
      watch.close()
      embedded.close()
    }
  })
  const setting = (value: string) => ({ off: 'Off (insecure)', required: 'Required', default: 'Host default' })[value] ?? (value || '—')
</script>

<svelte:document onvisibilitychange={() => hidden = document.hidden} />
{#snippet progress()}
  {#if replaced}<div class="notice warning" role="alert">This machine restarted or was replaced outside Desktop. These are its current details.</div>{/if}
  {#if transfer?.name === m.name}<Notice op={transfer} cancel={endCopy} />{/if}
  {#if result}<Notice op={result} />{/if}
  {#if result && made}<button class="text-button made" onclick={openCopied}>Open {made}</button>{/if}
  {#if question}
    {#key question}
    <div class="notice warning" role="alertdialog" aria-label={question.title} tabindex="-1" {@attach box => box.focus({ preventScroll: true })}
      onkeydown={event => { if (event.key === 'Escape') { event.preventDefault(); answer(false) } }}>
      <strong>{question.title}</strong>
      <p>{question.text}</p>
      {#if question.quote}<pre>{question.quote}</pre>{/if}
      <div class="actions">
        <button class="primary" data-action={question.stops ? 'stop' : undefined} onclick={() => answer(true)}>{question.yes}</button>
        <button onclick={() => answer(false)}>Cancel</button>
      </div>
    </div>
    {/key}
  {/if}
{/snippet}
{#if editing}
  <div data-form><EditPolicy {m} {peers} {busy} {apply} suggestion={advice} close={closeEdit} news={progress} /></div>
{:else if ruling}
  <div data-form="short"><ReviewRule {m} row={ruling.row} action={ruling.action} {busy} {apply} close={closeRule} news={progress} /></div>
{:else if labelling}
  <div data-form="short"><EditLabel {m} {busy} {machines} {setLabel} close={closeLabel} news={progress} /></div>
{:else if cloning}
  <div data-form={wideClone ? '' : 'short'}><CloneMachine {m} {busy} {machines} {clone} bind:wide={wideClone} close={closeClone} news={progress} /></div>
{:else if copying}
  <div data-form><CopyFiles {m} way={details?.copy ?? ''} {transfer} {copy} close={closeCopy} news={progress} /></div>
{:else}
<div class={['whole-window', { controlled: groups.length, bounded: tab !== 'details' }]}>
{#if groups.length}
  <div class="side commands" role="group" aria-label="Actions" aria-busy={reviewing}>
    {#each groups as group, i}
      {#if i}<hr>{/if}
      {#each group as c (c)}
        <button bind:this={buttons[c]} data-action={c} class={{ primary: c === first }} disabled={!has(c) || past || taken(c) || busy && waits(c) || c === 'remove' && reviewing || c === 'save' && saving}
          aria-disabled={has(c) && c === 'copy' && !!noCopy || undefined} title={why(c)}
          onclick={event => { if (event.detail < 2 || !inTerminal(c)) run(c) }}>
          <Icon name={icons[c]} size={16}/>{c === 'remove' && reviewing ? 'Reviewing…' : c === 'shell' && launching.shell ? commandOf(c, m).replace('Open', 'Opening') + '…' : commandOf(c, m)}</button>
      {/each}
    {/each}
  </div>
{/if}
<div class="facts" bind:this={facts}>
{#if tabs.length > 1}
  <div class="tabs" role="tablist" aria-label={name} tabindex="-1" onkeydown={move}>
    {#each tabs as t (t)}
      <button role="tab" id={'tab-' + t} aria-controls={'view-' + t} aria-selected={tab === t} tabindex={tab === t ? 0 : -1} onclick={() => select(t)}>{titles[t]}</button>
    {/each}
  </div>
{/if}
<div class="view" id="view-details" role={tabs.length > 1 ? 'tabpanel' : undefined} aria-labelledby={tabs.length > 1 ? 'tab-details' : undefined} hidden={tab !== 'details'}>
{#if checkable}
  <div class="probes" style:--across={checkable < 4 ? checkable : checkable === 4 ? 2 : 3}>
    {#if m.actions.includes('terminal')}
      <div class="probe" role="status" aria-busy={ssh?.state === 'checking' || ssh?.state === 'waiting'}>
        <div class="ssh">
          <span>SSH {#if !ssh}<span class="state">not checked</span>
            {:else if ssh.state === 'checking'}<span class="state">Checking…</span>
            {:else if ssh.state === 'waiting'}<span class="state">Waiting…</span>
            {:else if ssh.state === 'ready'}<span class="state ok">responded</span>
            {:else}<span class="state error">failed</span>{/if}</span>
          {#if ssh?.state === 'waiting'}<button aria-label="Cancel SSH Check" title="The machine keeps running." onclick={stopChecking}>Cancel</button>
          {:else}<button aria-label="Check SSH" aria-disabled={ssh?.state === 'checking'} onclick={() => check()}>Check</button>{/if}
        </div>
      </div>
    {/if}
    {#if m.actions.includes('boot')}
      <CheckLine subject="Measured boot" passed="verified" label="Check Measured Boot" run={checkBoot} {tell} />
    {/if}
    {#each ports as port (port)}
      <CheckLine subject={'Port ' + port} passed="responded" label={'Check Port ' + port} run={() => desktop().CheckPort(m.ref, port)} {tell} />
    {/each}
  </div>
{/if}
<div class="columns">
<div>
<div class="section-heading">
  <h3>Machine</h3>
  {#if toggleSection}
    <button type="button" class="section-toggle" aria-expanded={!collapsed.machine} aria-controls="machine-section-machine"
      aria-label={(collapsed.machine ? 'Expand ' : 'Collapse ') + 'Machine'} title={(collapsed.machine ? 'Expand ' : 'Collapse ') + 'Machine'} onclick={() => toggleSection('machine')}>
      <Icon name={collapsed.machine ? 'Next' : 'Down'} size={14}/>
    </button>
  {/if}
</div>
<div id="machine-section-machine" hidden={Boolean(collapsed.machine)}>
<dl>
  <dt>Hostname</dt><dd>{#if m.ref}<CopyText text={m.name} what="Hostname" />{:else}{m.name}{/if}</dd>
  {#if m.actions.includes('terminal')}<dt>SSH Command</dt><dd><CopyText text={'scuro ssh @' + m.name} what="SSH Command" /></dd>
  {:else if has('shell')}<dt>Shell Command</dt><dd><CopyText text={'scuro exec -tty @' + m.name} what="Shell Command" /></dd>{/if}
  <dt>State</dt><dd><span class={'state ' + m.state}>{m.state}</span></dd>
  <dt>Image</dt><dd>{m.image || '—'}</dd>
  {#if m.programs}<dt>Programs</dt><dd>{translated(m.programs)}</dd>{/if}
  {#if m.kernel}<dt>Guest Kernel</dt><dd>{m.kernel}</dd>{/if}
  {#if m.health}<dt>Guest Health</dt><dd>{m.health === 'ok' ? 'OK' : m.health === 'no-reply' ? 'No reply' : sentence(m.health)}</dd>{/if}
  {#if blocks.length}<dt>Network</dt><dd><span class="state warning">Blocked</span><small>{blockText(blocks)}</small></dd>{/if}
  {#if old}<dt>Scuro Versions</dt><dd><span class="state warning">{upgradeState.outdated}</span><small>{upgradeSteps(old, upgrades, machines).join(' ')}</small></dd>{/if}
</dl>
</div>
<div class="section-heading">
  <h3>Resources</h3>
  {#if toggleSection}
    <button type="button" class="section-toggle" aria-expanded={!collapsed.resources} aria-controls="machine-section-resources"
      aria-label={(collapsed.resources ? 'Expand ' : 'Collapse ') + 'Resources'} title={(collapsed.resources ? 'Expand ' : 'Collapse ') + 'Resources'} onclick={() => toggleSection('resources')}>
      <Icon name={collapsed.resources ? 'Next' : 'Down'} size={14}/>
    </button>
  {/if}
</div>
<div id="machine-section-resources" hidden={Boolean(collapsed.resources)}>
<dl>
  <dt>CPUs</dt><dd>{m.spec?.vcpus || '—'}</dd>
  <dt>Memory</dt><dd>{memory(m.spec?.memory_mib)}</dd>
  {#if m.stats && m.stats.cpu_percent >= 0}
    <dt>CPU Usage</dt><dd>{m.stats.cpu_percent}%</dd>
  {/if}
  {#if m.stats && m.stats.mem_total_mib > 0}
    <dt>Guest Memory</dt>
    <dd>{m.stats.mem_used_mib} of {m.stats.mem_total_mib} MiB in use
      <progress aria-label="Guest Memory" max={m.stats.mem_total_mib} value={m.stats.mem_used_mib}></progress>
    </dd>
  {/if}
  <dt>Vault</dt><dd>{memory(m.spec?.vault_mib)}</dd>
  <dt>Scratch Disk</dt><dd>{memory(m.spec?.scratch_mib)}</dd>
  {#if details?.gpu_mode && details.gpu_mode !== 'none'}<dt>GPU</dt><dd>{sentence(details.gpu_mode)}</dd>{/if}
  {#if details?.volumes?.length}<dt>Volumes</dt><dd>{#each details.volumes as v}<div>{v}</div>{/each}</dd>{/if}
</dl>
</div>
{@render children()}
</div>
<div>
<div class="section-heading">
  <h3>Access and Protections</h3>
  {#if toggleSection}
    <button type="button" class="section-toggle" aria-expanded={!collapsed.access} aria-controls="machine-section-access"
      aria-label={(collapsed.access ? 'Expand ' : 'Collapse ') + 'Access and Protections'} title={(collapsed.access ? 'Expand ' : 'Collapse ') + 'Access and Protections'} onclick={() => toggleSection('access')}>
      <Icon name={collapsed.access ? 'Next' : 'Down'} size={14}/>
    </button>
  {/if}
</div>
{#if details?.error}
  <div class="empty"><strong>Policy unavailable</strong><p>{details.error.message}</p>
    <button class="text-button" onclick={load}>Retry Details</button></div>
{/if}
<div id="machine-section-access" hidden={Boolean(collapsed.access)}>
{#if m.channel || m.tpm}
  <dl>
    <dt>Channel Now</dt><dd>{sentence(m.channel) || '—'}</dd>
    <dt>Virtual TPM Now</dt><dd>{sentence(m.tpm) || '—'}</dd>
  </dl>
{/if}
{#if boot}
  <details open>
    <summary>Measured Boot</summary>
    <dl>
      {#each boot as part (part.name)}
        <dt>{part.name}</dt><dd>{#if part.state}<span class={['state', part.state === 'passed' ? 'ok' : 'error']}>{part.value}</span>{:else}{part.value}{/if}{#each part.detail ?? [] as text}<small>{text}</small>{/each}</dd>
      {/each}
    </dl>
    <p class="empty">The check covers the TPM record and the image. The other rows are what Scuro reports.</p>
  </details>
{/if}
{#if !m.ref}
  <p class="empty">Scuro did not return a hostname that Desktop can use for details.</p>
{:else if !details}
  <p class="empty" role="status" aria-busy="true">Reading the policy…</p>
{:else if !details.error}
  {#if live}<button class="text-button" onclick={() => select('network')}>Inspect Network Activity <Icon name="Arrow" size={14}/></button>{/if}
  <p class="empty">{details.live ? 'Rules of the running machine. A rule does not confirm that a service responds.' : 'Rules saved for the next start.'}</p>
  <Rules rules={{ egress: details.egress, full_internet: details.full_internet, routes: details.routes, listen: details.listen, host_exec: details.host_exec }} />
  {#if details.budget?.length}
    <dl><dt>Data Budget</dt><dd>{#each details.budget as b}<div>{b}</div>{/each}{#if details.budget_resets}<small>{details.budget_resets}</small>{/if}</dd></dl>
  {/if}
  <details>
    <summary>Policy Protections</summary>
    <dl>
      <dt>Secure Channel</dt><dd>{setting(details.secure_channel)}</dd>
      <dt>End to End</dt><dd>{setting(details.end_to_end)}</dd>
      <dt>Scratch Encryption</dt><dd>{setting(details.scratch_encryption)}</dd>
      <dt>Vault Seal</dt><dd>{setting(details.vault_seal)}</dd>
      <dt>Boot TPM</dt><dd>{setting(details.boot_tpm)}</dd>
      <dt>Rollback Protection</dt><dd>{setting(details.rollback)}</dd>
    </dl>
  </details>
  {#if details.live}
    <details open={details.next_start === 'different'}>
      <summary>Next Start</summary>
      <div class="empty">
        {#if details.next_start === 'same'}<p>The next start uses the same policy.</p>
        {:else if details.next_start === 'unknown'}<p>Scuro did not report the saved policy.</p>
        {:else}
          <p>These changes take effect the next time {name} starts.</p>
          {#each details.saved_changes ?? [] as c}<code class="row">{c}</code>{:else}<p>Scuro did not list the changes.</p>{/each}
        {/if}
      </div>
    </details>
  {/if}
{/if}
</div>
</div>
</div>
</div>
{#if tabs.includes('live')}
<div class="view" id="view-live" role="tabpanel" aria-labelledby="tab-live" hidden={tab !== 'live'}>
  {#if tab === 'live'}<LiveView {watch} terminal={embedded} bind:shell ask={askPaste} close={closeTerminal} {name} {host} busy={busy || !!confirming || !!removal || !!question} {mark} bind:seek={back} review={row => reviewRule(row, 'read')} {refresh} />{/if}
</div>
{/if}
{#if live}
<div class="view" id="view-network" role="tabpanel" aria-labelledby="tab-network" hidden={tab !== 'network'}>
  {#if !details}<p class="empty" role="status" aria-busy="true">Reading the machine…</p>
  {:else if details.error}
    <div class="empty"><strong>Network activity unavailable</strong><p>{details.error.message}</p>
      <button class="text-button" onclick={load}>Retry Details</button></div>
  {:else}<NetworkActivity ref={m.ref} denied={details.denied} busy={busy || !!confirming || !!removal} {mark} visible={tab === 'network'} bind:read={network} bind:filter bind:seek={find} again={readAgain} review={reviewRule} />{/if}
</div>
{/if}
<div class="news">
  {@render progress()}
  {#if ssh?.state === 'waiting'}<div class="notice" role="status"><p><b>SSH</b> {unsure || 'The first start can take several minutes.'} {ssh.detail}</p></div>{/if}
  {#if failed.length}<div class="notice warning" role="status">{#each failed as [subject, text]}<p><b>{subject}</b> {text}</p>{/each}</div>{/if}
  {#if refused && noCopy}<div class="notice warning" role="alert">{noCopy}</div>{/if}
  {#if saved}<div class={['notice', { warning: saved.error }]} role={saved.error ? 'alert' : 'status'}>{saveText(m, saved)}</div>{/if}
  {#if launch?.error}
    <div class="notice warning" role="alert">{launch.error}{#if launch.command}<br><CopyText text={launch.command} what="Command" />{/if}
      {#if launch.rebuild && rebuild}<div class="actions"><button onclick={() => depart(() => rebuild!(launch!.rebuild!))}>Review Rebuild</button></div>
      {:else if launch.restart}<div class="actions"><button disabled={busy || past} onclick={() => { launch = undefined; run('restart') }}>Restart {name}</button></div>{/if}</div>
  {/if}
  {#if removal?.error}<div class="notice warning" role="alert">{removal.error}</div>{/if}
  {#if words && !confirming && !question && (!removal || removal.error)}<button class="dismiss" aria-label="Dismiss" title="Dismiss" onclick={dismiss}><Icon name="Close" size={14}/></button>{/if}
  {#if confirming}
    {#key confirming}
    <div class="notice warning" role="alertdialog" aria-label={changes[confirming].label + (confirming === 'block-network' ? ' of ' : ' ') + name} tabindex="-1" {@attach box => box.focus({ preventScroll: true })}>
      <strong>{changes[confirming].label}{confirming === 'block-network' ? ' of' : ''} {name}?</strong>
      <p>{powerEffect(m, confirming, transfer?.name === m.name && !transfer.outcome, details?.next_start === 'different')}</p>
      <div class="actions">
        <button class="primary" data-action={confirming} disabled={busy} onclick={() => request(confirming!)}>{changes[confirming].label}</button>
        <button onclick={() => decline(confirming!)}>Cancel</button>
      </div>
    </div>
    {/key}
  {/if}
  {#if removal && !removal.error}
    <RemoveReview review={removal} save={m.actions.includes('save') ? save : undefined} {busy} confirm={confirmRemoval} cancel={() => decline('remove')} />
  {/if}
</div>
</div>
</div>
{/if}
