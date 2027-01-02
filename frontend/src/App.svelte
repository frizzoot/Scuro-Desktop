<script lang="ts">
  import { onMount, tick, untrack } from 'svelte'
  import { activityView, changes, desktop, forwardPorts, hostName, inTerminal, openIn, pages, savePolicy, saveText, routeKey, sameTarget, settle, storageName, type TerminalAction, type Action, type Asked, type ActivityRow, type AllActivity, type Seek, type Clone, type ControlAction, type CopyRequest, type Forward, type Image, type Machine, type Operation, type Outcome, type Overview, type Page, type Peer, type Plan, type PolicyDocument, type Project, type ProjectReview, type Route, type HostKind, type StorageKind, type Target } from './desktop'
  import { record, subjectOf, type ActivityAction, type ActivityEntry, type Destination } from './activity'
  import { classify } from './readStatus'
  import { relate } from './relations'
  import { remote } from './remote.svelte'
  import { enter, forwardFrame, land, follow, machineFrame, nearest, peerFrame, projectFrame, relabel, renamed, routeFrame, storageFrame, type Frame, type Item } from './navigation'
  import Icon from './Icon.svelte'
  import Backdrop from './Backdrop.svelte'
  import WindowControls from './WindowControls.svelte'
  import Settings from './Settings.svelte'
  import { readPreferences, savePreferences, withFlag, type CollapsibleSection } from './preferences'
  import Home from './Home.svelte'
  import ControlDialog from './ControlDialog.svelte'
  import HostPanel from './HostPanel.svelte'
  import Machines from './Machines.svelte'
  import Resources from './Resources.svelte'
  import Checks from './Checks.svelte'
  import Upgrades from './Upgrades.svelte'
  import Inspector from './Inspector.svelte'
  import NewMachine from './NewMachine.svelte'
  import NewProject from './NewProject.svelte'
  import PolicyDialog from './PolicyDialog.svelte'
  import PeerDialog from './PeerDialog.svelte'
  import ProjectDialog from './ProjectDialog.svelte'
  import RouteDialog from './RouteDialog.svelte'
  import StorageDialog from './StorageDialog.svelte'
  import VaultBackup from './VaultBackup.svelte'
  import CleanImages from './CleanImages.svelte'
  import BuildImage from './BuildImage.svelte'
  import RebuildImage from './RebuildImage.svelte'
  import AddForward from './AddForward.svelte'
  import ForwardDialog from './ForwardDialog.svelte'
  import HostDialog from './HostDialog.svelte'
  import Menu, { type Anchor } from './Menu.svelte'
  import Finder from './Finder.svelte'
  import PowerDialog from './PowerDialog.svelte'
  import CloseDialog from './CloseDialog.svelte'
  import { asks, entries, type Command, type Entry, type Shortcut } from './finder'
  import { depart } from './leaving.svelte'
  import Notice from './Notice.svelte'
  import ActivityDialog from './ActivityDialog.svelte'
  import ReadDialog from './ReadDialog.svelte'
  import { commandKey, mac, shown, spoken } from './keys'

  let data = $state<Overview>()
  let loading = $state(false)
  let failure = $state('')
  let message = $state('') // about the host or the machine list
  let messageAt = $state(0)
  let news = $state(0) // numbers the messages of the bottom bar in their order
  let attempted = $state('') // the time of the latest read of this host
  let usable = $state('') // and of the latest one that returned data
  let settings = $state(readPreferences())
  let page = $state<Page>(untrack(() => settings.page))
  let section = $state(untrack(() => settings.tab)) // the one that opened the screen
  let tab = $state(untrack(() => settings.tab)) // and the one that the user selected there
  let trail = $state.raw<Frame[]>([]) // the details on screen come last
  let note = $state('') // why they are not the ones that the user went back to
  let connect = $state('') // the hostname to check for SSH once it runs
  let op = $state<Operation>()
  let transfer = $state<Operation>() // a copy, which runs next to the changes
  let activity = $state<ActivityEntry[]>([]) // the results from the current host
  let owner = $state<Target>() // the verified host that they belong to
  let viewing = $state<'' | 'activity' | 'read'>('')
  let visit = $state(0)
  let creating = $state(false)
  let creatingImage = $state('')
  let naming = $state(false) // a new project
  let forwarding = $state(false) // a new forward
  let cleaning = $state.raw<{ images: Image[], epoch: number }>() // to delete, as they were when this opened
  let building = $state(false)
  let rebuilding = $state('') // the image that the build replaces
  let vaultJob = $state<{ ref: string }>()
  let choosing = $state(false)
  let policy = $state<{ file: string, picked?: PolicyDocument }>()
  let picking = $state(false)
  let suggestion = $state('') // the change that Scuro suggests for the inspected machine
  let seek = $state.raw<Seek>() // the row of the network activity that a list asked for
  let made = $state.raw<{ attempt: number, m: Machine }>() // the copy that a clone saved
  let form = $state('') // the action that a list asked for, which its details do
  let finding = $state(false)
  let controlling = $state<ControlAction>()
  let asking = $state.raw<{ m: Machine, action: Asked }>()
  let menu = $state.raw<{ m: Machine, at: Anchor, opener: HTMLElement }>()
  let saved = $state(true)
  const systemTheme = matchMedia('(prefers-color-scheme: light)')
  let systemLight = $state(systemTheme.matches)
  const light = $derived(settings.theme === 'system' ? systemLight : settings.theme === 'light')
  // Below this width, the host panel would take too much from the screen.
  const wideWindow = matchMedia('(min-width: 961px)')
  let wide = $state(wideWindow.matches)
  const panel = $derived(settings.hostPanel && wide)
  $effect(() => { saved = savePreferences({ ...$state.snapshot(settings), page, tab }) })
  let content: HTMLElement
  let bell: HTMLButtonElement
  const inventory = $derived(data?.inventory)
  const issues = $derived(data?.doctor?.findings.filter(f => f.level !== 'ok') ?? [])
  const relations = $derived(data && relate(data))
  const top = $derived(trail.at(-1))
  const machine = $derived(top?.kind === 'machine' ? data?.machines?.find(m => m.name === top.key) : undefined)
  // The machine whose image gets a new build, if a restart is enough to run it.
  const needsRestart = $derived(rebuilding && machine?.actions.includes('restart') && !inventory?.vaults?.some(v => v.name === machine.name && v.mode === 'sealed')
    ? { label: machine.label || machine.name, run: () => { building = false; rebuilding = ''; form = 'restart' } } : undefined)
  const vault = $derived(top?.kind === 'vault' ? inventory?.vaults?.find(v => v.ref === top.key) : undefined)
  const disk = $derived(top?.kind === 'disk' ? inventory?.disks?.find(d => d.ref === top.key) : undefined)
  const image = $derived(top?.kind === 'image' ? inventory?.images?.find(x => x.ref === top.key) : undefined)
  const project = $derived(top?.kind === 'project' ? data?.projects?.list.find(p => p.ref === top.key) : undefined)
  const route = $derived(top?.kind === 'route' ? inventory?.routes?.find(r => routeKey(r) === top.key) : undefined)
  const peer = $derived(top?.kind === 'peer' ? inventory?.peers?.find(p => p.ref === top.key) : undefined)
  const forward = $derived(top?.kind === 'forward' ? inventory?.forwards?.find(f => f.ref === top.key) : undefined)
  const reachable = $derived(data?.machines?.filter(m => forwardPorts(m).length) ?? [])
  const unusable = $derived(inventory?.images?.filter(x => x.error && x.ref && !x.keep) ?? [])
  const pending = $derived(!!op && !op.outcome)
  const copying = $derived(!!transfer && !transfer.outcome)
  const working = $derived(pending || copying) // the host cannot change now
  const read = $derived(classify(data, failure))
  // The name of the host and the user, as the header and Live View show them.
  const host = $derived(data?.target?.kind === 'linux' && inventory?.host ? [inventory.user, inventory.host].filter(Boolean).join('@')
    : data?.target ? hostName(data.target) + ' · ' + data.target.user : '')
  $effect.pre(() => { remote.host = data?.target?.kind === 'ssh' ? host : '' })
  const system = $derived(data?.doctor?.os ?? (data?.target ? hostName(data.target) : ''))
  const notification = $derived(op && op.name !== machine?.name && !creating && !naming && !policy && !vault && !disk && !image && !project && !forward && !forwarding && !cleaning && !building && !rebuilding && !vaultJob ? op : undefined)
  const copyNotice = $derived(transfer?.name !== machine?.name ? transfer : undefined)
  // The bottom bar has one line. A new message replaces the ones before it. Only
  // what still runs comes back when the user dismisses that message.
  const newest = $derived([notification, copyNotice].filter(o => !!o && (!o.outcome || o.at === news)).sort((a, b) => b!.at - a!.at)[0])
  const creatable = $derived(!!data?.version && !data.targetError)
  const over = $derived(!!viewing || creating || naming || forwarding || !!cleaning || building || !!rebuilding || !!vaultJob || choosing || picking || !!policy || finding || !!asking || !!controlling)
  const modal = $derived(over || !!top)

  function navigate(next: Page, to = '') {
    page = next
    section = tab = to
    tick().then(() => {
      content.scrollTop = 0
      content.focus({ preventScroll: true })
    })
  }

  // The screen under the dialogs stays as it is. It needs only the control
  // that opened the first one, and its scroll position.
  let origin: HTMLElement | undefined // the last link that was selected
  function remember(event: MouseEvent) {
    origin = event.target instanceof Element ? event.target.closest<HTMLElement>('[data-focus]') ?? undefined : undefined
  }
  // A row opens its details from any place that is not a control of its own.
  // WebKit cannot hold a link over a whole table row.
  function openRow(event: MouseEvent) {
    if (!(event.target instanceof Element) || event.target.closest('button, a, input, select')) return
    const name = event.target.closest('tr')?.querySelector<HTMLElement>('.name')
    name?.focus({ preventScroll: true })
    name?.click()
  }
  let root = { focus: '', scroll: 0, opener: undefined as HTMLElement | undefined }
  let frames = 0
  const show = (item: Item) => depart(() => showNow(item))
  function showNow(item: Item) {
    const focus = origin?.dataset.focus ?? ''
    if (trail.length) {
      const scroll = document.querySelector('dialog[data-frame]')?.scrollTop ?? 0
      trail = enter(trail, item, ++frames, { focus, scroll, ref: machine?.ref ?? '' })
    } else {
      const active = document.activeElement
      root = { focus, scroll: content.scrollTop, opener: active instanceof HTMLElement && active !== document.body ? active : undefined }
      trail = enter([], item, ++frames)
    }
    origin = undefined
    connect = suggestion = form = note = ''
    seek = undefined
  }
  // Nothing of the item that the user leaves is kept.
  function returnTo(next: Frame[], reason: string) {
    trail = next
    connect = suggestion = form = ''
    note = next.length ? reason : ''
    if (next.length) return
    if (reason) tell(reason)
    const { focus, scroll, opener } = root
    tick().then(() => {
      if (modal) return
      land(content, focus, scroll, !focus && opener?.isConnected ? opener : content)
    })
  }
  // The control that had the focus can go away with a change.
  function keepFocus() {
    tick().then(() => { if (!modal && document.activeElement === document.body) content.focus({ preventScroll: true }) })
  }
  // The control that opened a dialog can be new after it, so it has a name.
  function focusOn(name: string) {
    tick().then(() => {
      const button = document.querySelector<HTMLButtonElement>('[data-focus="' + name + '"]')
      if (button) button.focus({ preventScroll: true })
      else keepFocus()
    })
  }
  function closeVaultJob() {
    const ref = vaultJob?.ref
    vaultJob = undefined
    focusOn(ref ? 'backup vault' : 'verify vault')
  }
  function back() {
    const parent = nearest(trail.slice(0, -1), data)
    returnTo(parent.trail, parent.note)
  }
  // The close event of an earlier dialog must not end this trail.
  function leave(id: number) {
    if (top?.id === id) returnTo([], '')
  }
  const inspect = (m: Machine) => show(machineFrame(m))
  const openProject = (p: Project) => show(projectFrame(p))
  const openRoute = (r: Route) => show(routeFrame(r))
  const openPeer = (p: Peer) => show(peerFrame(p))
  function suggest(m: Machine, fix: string) {
    inspect(m)
    suggestion = fix
  }

  function openMenu(m: Machine, at: Anchor, opener: HTMLElement) {
    menu = { m, at, opener }
  }
  // The row has the focus again before anything else opens, so it also gets it
  // back at the end.
  function closeMenu() {
    menu?.opener.focus({ preventScroll: true })
    menu = undefined
  }
  function choose(what: Command) {
    const { m, opener } = menu!
    closeMenu()
    origin = opener.closest('tr')?.querySelector<HTMLElement>('.name') ?? undefined
    command(m, what)
  }
  // A question or a form has its own place. The rest happens at once, and the
  // bottom bar shows the result.
  function command(m: Machine, what: Command) {
    if (what === 'start' || what === 'pause' || what === 'resume' || what === 'restore-network') void change(m, what)
    else if (asks(what)) asking = { m, action: what }
    else if (what === 'save') void save(m)
    else if (inTerminal(what)) void openTerminal(m, what)
    else {
      inspect(m)
      if (what !== 'open') form = what
    }
  }
  async function openTerminal(m: Machine, what: TerminalAction) {
    const mine = epoch
    const waiting = 'Opening a shell in ' + (m.label || m.name) + '…' // can take as long as the machine starts
    if (what === 'shell') tell(waiting)
    const { error, command, rebuild, restart } = await openIn(what, m.ref)
    if (mine !== epoch) return
    if (message === waiting) message = ''
    // The details offer the new build or the restart that the shell needs.
    if ((rebuild || restart) && !modal) {
      inspect(m)
      form = what
    } else if (error) tell(error + (command && ' ' + command))
  }

  // Scuro reviews the rebuild of an image that its isolated builder made. For
  // another image, or with an older Scuro, the user names a recipe or a file.
  function renew(image: string) {
    form = connect = ''
    rebuilding = image
    building = !data?.upgrades?.items.some(u => u.component === 'images' && u.name === image && u.rebuild)
  }

  function closeRebuild() {
    if (building) return // the build dialog follows
    const from = top ? 'rebuild image' : 'rebuild ' + rebuilding
    rebuilding = ''
    focusOn(from)
  }

  async function save(m: Machine) {
    const mine = epoch
    const result = await savePolicy(m.ref)
    if (!result.cancelled && mine === epoch) tell(saveText(m, result))
  }

  const shortcuts = $derived([
    creatable && { name: 'create' as const, label: 'New Machine', key: shown('N') },
    data?.projects && { name: 'project' as const, label: 'New Project' },
    creatable && { name: 'file' as const, label: 'Check Policy File' },
    { name: 'refresh' as const, label: 'Refresh', key: shown('R') },
    { name: 'activity' as const, label: 'Activity' },
    !working && { name: 'host' as const, label: 'Change Host' },
    { name: 'theme' as const, label: light ? 'Use Dark Theme' : 'Use Light Theme' },
  ].filter(x => !!x))
  const doShortcut: Record<Shortcut, () => void> = {
    create: () => creating = true, project: () => naming = true, file: () => void checkFile(), refresh: () => { if (!loading) void refresh() },
    activity: () => viewing = 'activity', host: () => choosing = true, theme: () => settings.theme = light ? settings.night : 'light',
  }
  function pursue({ goal }: Entry) {
    finding = false
    origin = undefined // the focus goes back to where Find was opened
    if (goal.to === 'machine') {
      const m = data?.machines?.find(m => m.name === goal.name)
      if (m) command(m, goal.command)
    } else if (goal.to === 'project') openRef(goal.key)
    else if (goal.to === 'route') open('Routes', goal.key)
    else if (goal.to === 'screen') {
      visit++
      navigate(goal.page, goal.section)
    } else doShortcut[goal.name]()
  }
  function openRef(ref: string) {
    const p = data?.projects?.list.find(p => p.ref === ref)
    if (p) openProject(p)
  }

  function open(list: string, ref: string) {
    if (list === 'Policies') policy = { file: ref }
    else if (list === 'Machine Rules') {
      const found = data?.machines?.find(m => m.name === ref)
      if (found) inspect(found)
    }
    else if (list === 'Routes') {
      const found = inventory?.routes?.find(r => routeKey(r) === ref)
      if (found) openRoute(found)
    } else if (list === 'Peers') {
      const found = inventory?.peers?.find(p => p.ref === ref)
      if (found) openPeer(found)
    } else if (list === 'Forwards') {
      const found = inventory?.forwards?.find(f => f.ref === ref)
      if (found) show(forwardFrame(found))
    } else {
      const kind = list === 'Vaults' ? 'vault' : list === 'Disks' ? 'disk' : 'image'
      const found = inventory?.[`${kind}s`]?.find(x => x.ref === ref)
      if (found) show(storageFrame(kind, found))
    }
  }

  // A row shows one boot. Its machine reads its own list, and a rule starts there.
  function openActivity(row: ActivityRow) {
    const found = data?.machines?.find(m => m.ref === row.machine.ref)
    if (!found?.ref) return tell('Machine changed. Refresh activity.')
    inspect(found)
    form = 'network'
    seek = { dest: row.dest, result: row.result, request: row.request }
  }

  // Only the latest request can change the screen. This also covers a read
  // of the previous host that ends after the switch.
  let turn = 0
  let title: { ref: string, name: string } | undefined // a project that was renamed here
  let selecting = false // no read can replace a change of host that runs
  // The machine that was changed here since the last read, and its reference before.
  let touched: { name: string, ref?: string } | undefined
  let ours = $state('') // the one that the data on screen shows after that change
  let own: Machine | undefined // changed here, so the next read can give it another reference
  // One epoch is one selected host. A refresh does not end it.
  let epoch = 0
  let attempts = 0
  async function refresh() {
    due = false
    if (selecting) return
    const mine = ++turn
    loading = true
    failure = ''
    try {
      const next = await desktop().Overview()
      if (mine !== turn || next.stale) return
      // A read that failed for another reason does not disprove the account.
      if (owner && (next.target ? !sameTarget(owner, next.target) : next.targetError?.kind === 'choose')) forget()
      owner = next.target ?? owner
      // Leave details that this read cannot confirm. They must not open again
      // by themselves after a later read.
      if (own) trail = follow(trail, own, next.machines)
      own = undefined
      const moved = title && next.projects?.list.filter(p => p.name === title!.name)
      if (moved?.length === 1) {
        trail = renamed(trail, title!.ref, moved[0])
        if (root.focus === 'projects ' + title!.ref) root.focus = 'projects ' + moved[0].ref
      }
      title = undefined
      trail = relabel(trail, next.machines)
      const kept = nearest(trail, next, true)
      data = next
      ours = touched?.name ?? ''
      // Without a clear result, the change can still arrive. It explains one
      // new reference, and not the ones after it.
      const arrived = next.machines && next.machines.find(m => m.name === touched?.name)?.ref !== touched?.ref
      if (!pending && (arrived || op?.outcome?.status !== 'unknown')) touched = undefined
      if (kept.trail.length !== trail.length) returnTo(kept.trail, next.targetError ? '' : kept.note)
      attempted = new Date().toLocaleTimeString()
      if (read.state !== 'failed') usable = attempted
    } catch {
      if (mine !== turn) return
      data = undefined
      trail = []
      note = connect = suggestion = form = ''
      attempted = new Date().toLocaleTimeString()
      failure = 'Cannot reach the desktop application. Open Scuro Desktop and try again.'
    } finally {
      if (mine === turn) {
        loading = false
        readAt = Date.now()
      }
    }
  }

  // What the machines did on the network, for the two screens that show it. It
  // follows each read of the host, and nothing waits for it.
  let network = $state.raw<{ of: Overview, reply: AllActivity }>()
  let watched: Overview | undefined
  const seen = $derived(data && activityView(data, network?.reply))
  // Rows of an earlier read stay on screen, but they open nothing.
  const updating = $derived(loading || network?.of !== data)
  $effect(() => {
    const now = data
    if (!now?.version || now === watched || page !== 'Home' && page !== 'Network') return
    if (page === 'Home' && settings.hidden.activity) return
    watched = now
    void desktop().AllNetworkActivity().catch(() => ({ missing: '', machines: null })).then(reply => {
      if (watched !== now) return
      // The focus stays on its row, or goes to the heading if that is gone.
      const at = document.activeElement
      const key = !modal && at instanceof HTMLElement && content.contains(at) ? at.dataset.focus : ''
      network = { of: now, reply }
      if (key) void tick().then(() => { if (!modal && document.activeElement !== at) land(content, key, content.scrollTop, content) })
    })
  })

  // An option reads the host again when the user returns to the window. It does
  // not repeat a read of the last seconds, and it waits for an open dialog.
  let readAt = 0
  let due = $state(false)
  function returned() {
    if (settings.readOnReturn && !loading && Date.now() - readAt > 10_000) due = true
  }
  $effect(() => { if (due && !modal && !menu) untrack(() => void refresh()) })

  // A machine first answers Scuro some seconds after its start, and the read of the
  // host is then too old to show it. So ask about only that until it does. Scuro
  // gives a machine 90 seconds, and then says that there is no reply.
  const waking = $derived(data?.machines?.filter(m => m.ref && m.health === 'starting').map(m => m.ref).join(' ') ?? '')
  $effect(() => {
    if (!waking || loading || pending) return
    const refs = waking.split(' ')
    let left = 40, timer = setTimeout(ask, 3000)
    async function ask() {
      if (!document.hidden) {
        left--
        const still = await desktop().Waking(refs).catch(() => true)
        if (!timer) return
        if (!still) {
          // The details of a machine show its health too. Other dialogs come first.
          if (over || menu || top && top.kind !== 'machine') due = true
          else void refresh()
          return
        }
      }
      if (left) timer = setTimeout(ask, 3000)
    }
    return () => { clearTimeout(timer); timer = 0 }
  })

  // Another host or account makes everything from the last one invalid. A late
  // result then belongs to no operation on screen.
  function forget() {
    if (modal) tick().then(() => content.focus({ preventScroll: true }))
    epoch++
    op = transfer = owner = policy = undefined
    activity = []
    cleaning = vaultJob = undefined
    creating = naming = forwarding = choosing = building = false
    creatingImage = rebuilding = ''
    trail = []
    network = watched = seek = made = undefined
    visit++ // the filters of a list are for one host
    own = title = undefined
    touched = undefined
    ours = ''
    due = false
    viewing = attempted = usable = connect = message = note = suggestion = form = ''
    asking = menu = controlling = undefined
    finding = false
  }

  function toggleSection(id: CollapsibleSection) {
    settings.collapsed = withFlag(settings.collapsed, id, !settings.collapsed[id])
  }

  function tell(text: string) {
    message = text
    if (text) messageAt = ++news
  }

  async function selectHost(kind: HostKind | '', name: string) {
    const mine = ++turn
    forget()
    data = undefined
    failure = ''
    loading = selecting = true
    const selection = await desktop().SelectTarget(kind, name).catch(() => undefined)
    if (mine !== turn) return
    selecting = false
    tell(selection?.error?.message ?? selection?.notice ?? '')
    await refresh()
    // The recovery notice already gives the reason.
    if ((data as Overview | undefined)?.targetError) message = ''
  }

  // Without the selected host, the default of this computer applies again.
  function hostRemoved(name: string) {
    if (data?.target && (data.target.kind !== 'ssh' || data.target.name !== name)) return
    forget()
    choosing = true // the list stays open for another choice
    data = undefined
    void refresh()
  }

  // Every change goes through here. One runs at a time. It gets one result,
  // also when its dialog is closed. Undefined means that nothing was sent, or
  // that the result belongs to another host.
  async function submit(action: ActivityAction, subject: string, name: string, text: string, send: () => Promise<Outcome>) {
    if (pending) return
    const attempt = { id: ++attempts, epoch, action, subject: subjectOf(subject), startedAt: Date.now() }
    op = { name, text, attempt, at: ++news }
    touched = { name, ref: data?.machines?.find(m => m.name === name)?.ref }
    const outcome = await settle(send)
    if (attempt.epoch !== epoch || op?.attempt.id !== attempt.id) return
    activity = record(activity, attempt, outcome.status, Date.now())
    op = { ...op, outcome, at: ++news }
    if (outcome.status === 'rejected' || outcome.status === 'changed') touched = undefined // nothing was changed here
    return outcome
  }

  // A copy does not wait for a change, and a change does not wait for a copy.
  async function copy(m: Machine, request: CopyRequest, text: string) {
    if (copying) return
    const attempt = { id: ++attempts, epoch, action: request.from ? 'copy-from' as const : 'copy-to' as const, subject: subjectOf(m.name), startedAt: Date.now() }
    transfer = { name: m.name, text, attempt, at: ++news }
    const outcome = await settle(() => desktop().CopyFiles(request))
    if (attempt.epoch !== epoch || transfer?.attempt.id !== attempt.id) return
    activity = record(activity, attempt, outcome.status, Date.now())
    transfer = { ...transfer, outcome, at: ++news }
    return outcome
  }
  // End the copy that runs, or put away the result of the last one.
  function endCopy() {
    if (!transfer || transfer.outcome) {
      transfer = undefined
      return
    }
    transfer.cancelling = true
    void desktop().CancelCopy().catch(() => { /* The copy goes on, and its result still arrives. */ })
  }

  async function change(m: Machine, action: Action) {
    if (pending) return
    connect = ''
    const outcome = await submit(action, m.name, m.name, changes[action].text + ' ' + (m.label || m.name) + '…', () => changes[action].run(m.ref))
    if (!outcome) return
    if ((action === 'start' || action === 'restart') && outcome.status === 'done') connect = m.name
    if (outcome.status === 'done') own = m
    await refresh()
  }

  // The list on screen is read again, because the window can stay open.
  async function stopToClose(m: { ref: string, name: string, label: string }) {
    const outcome = await submit('stop', m.name, m.name, 'Stopping ' + m.label + '…', () => desktop().StopMachine(m.ref))
    void refresh()
    return outcome
  }

  async function remove(m: Machine, token: string) {
    const outcome = await submit('remove-machine', m.name, m.name, 'Removing ' + (m.label || m.name) + '…', () => desktop().RemoveMachine(token))
    if (!outcome) return
    // Without a hostname, the machine is gone or its state is not known.
    if (!outcome.name && machine?.name === m.name) returnTo([], '')
    await refresh()
    keepFocus()
    return outcome
  }

  const deleteImage = (name: string, token: string) =>
    submit('delete-image', name, '', 'Deleting the ' + storageName('image', name) + '…', () => desktop().DeleteStorage(token))
  async function deleteStorage(kind: StorageKind, name: string, token: string) {
    const id = top?.id
    const outcome = await submit(`delete-${kind}`, name, '', 'Deleting the ' + storageName(kind, name) + '…', () => desktop().DeleteStorage(token))
    if (!outcome) return
    // Otherwise it is still there, and the dialog shows the reason.
    if ((outcome.status === 'done' || outcome.status === 'unknown') && id) leave(id)
    await refresh()
    keepFocus()
    return outcome
  }

  async function apply(m: Machine, token: string) {
    const outcome = await submit('apply-policy', m.name, m.name, 'Applying the policy to ' + (m.label || m.name) + '…', () => desktop().ApplyPolicy(token))
    if (!outcome) return
    await refresh()
    return outcome
  }

  const controls = {
    block: ['block', 'Blocking the network of your machines…'], restore: ['restore', 'Restoring the network of your machines…'],
    pause: ['pause-all', 'Pausing your machines…'], resume: ['resume-all', 'Resuming your machines…'],
  } as const
  async function control(action: ControlAction) {
    const [entry, text] = controls[action]
    if (!await submit(entry, '', '', text, () => desktop().ControlMachines(action))) return
    await refresh()
    keepFocus()
  }

  async function setLabel(m: Machine, label: string) {
    const outcome = await submit('edit-label', m.name, m.name, 'Changing the label of ' + (m.label || m.name) + '…', () => desktop().SetLabel(m.ref, label))
    if (!outcome) return
    await refresh()
    return outcome
  }

  async function clone(m: Machine, review: Clone) {
    const [mine, id] = [epoch, top?.id]
    const outcome = await submit('clone', m.name, m.name, 'Saving ' + review.label + '…', () => desktop().CloneMachine(review.token))
    if (!outcome) return
    await refresh()
    // The reply names only a hostname. Offer the copy if exactly the machine
    // that was reviewed is listed under it.
    const found = data?.machines?.filter(x => x.name === outcome.name) ?? []
    const [copy] = found
    if (outcome.status === 'done' && mine === epoch && id === top?.id && found.length === 1 && sameCopy(copy) && copy.label === review.label && copy.image === review.image)
      made = { attempt: attempts, m: copy }
    return outcome
  }
  const sameCopy = (m: Machine) => !!m.ref && m.state === 'stopped'
  function openCopied() {
    const found = data?.machines?.find(m => m.ref === made?.m.ref && m.name === made.m.name)
    if (found && sameCopy(found)) inspect(found)
    else note = 'The copy changed since it was saved. Select it in the list of machines.'
    made = undefined
  }

  const steps = { // the action in the log, and the text while it runs
    add: ['join-project', 'Adding a machine to'], remove: ['leave-project', 'Removing a machine from'],
    connect: ['connect-project', 'Connecting machines in'], disconnect: ['disconnect-project', 'Disconnecting machines in'],
    accept: ['accept-project', 'Accepting the access in'], delete: ['delete-project', 'Deleting'],
  } as const
  async function changeProject(p: Project, review: ProjectReview) {
    const id = top?.id
    const [action, text] = steps[review.action]
    const outcome = await submit(action, p.name, '', text + ' the project ' + p.name + '…', () => desktop().ApplyProject(review.token))
    if (!outcome) return
    if (review.action === 'delete' && (outcome.status === 'done' || outcome.status === 'unknown') && id) leave(id)
    await refresh()
    keepFocus()
    return outcome
  }

  async function renameProject(p: Project, name: string) {
    const outcome = await submit('rename-project', p.name, '', 'Renaming the project ' + p.name + '…', () => desktop().RenameProject(p.ref, name))
    if (!outcome) return
    if (outcome.status !== 'rejected') title = { ref: p.ref, name }
    await refresh()
    return outcome
  }

  async function createProject(name: string) {
    const mine = epoch
    const outcome = await submit('create-project', name, '', 'Creating the project ' + name + '…', () => desktop().CreateProject(name))
    if (!outcome || outcome.status === 'rejected') return outcome
    naming = false
    await refresh()
    // Do not replace a dialog that the user opened in the meantime.
    if (mine === epoch && outcome.status === 'done' && !modal) {
      const made = data?.projects?.list.find(p => p.name === name)
      if (made) openProject(made)
    }
    return outcome
  }

  async function addForward(m: Machine, port: number, local: number) {
    const outcome = await submit('add-forward', m.name, '', 'Adding a forward to ' + m.name + ':' + port + '…', () => desktop().AddForward(m.ref, port, local))
    if (!outcome) return
    if (outcome.status === 'done') forwarding = false // the bottom bar has the address and the key file
    await refresh()
    keepFocus()
    return outcome
  }

  async function stopForward(f: Forward) {
    const id = top?.id
    const outcome = await submit('stop-forward', f.vm, '', 'Stopping the forward to ' + f.vm + ':' + f.port + '…', () => desktop().StopForward(f.ref))
    if (!outcome) return
    if ((outcome.status === 'done' || outcome.status === 'unknown') && id) leave(id)
    await refresh()
    keepFocus()
  }

  const create = (plan: Plan, start: boolean) => submit(start ? 'create-start' : 'save-stopped', plan.name, '',
    (start ? 'Creating ' : 'Saving ') + plan.label + '…', () => start ? desktop().CreateMachine(plan.token) : desktop().SaveMachine(plan.token))

  async function checkFile() {
    if (picking) return
    picking = true
    const mine = epoch
    const picked = await desktop().CheckPolicyFile()
      .catch(() => ({ error: 'Desktop could not check the file. Try again.' }) as PolicyDocument)
    picking = false
    if (mine === epoch && !picked.cancelled) policy = { file: '', picked }
  }

  // Open means that the form of this request is still on screen.
  async function created(outcome: Outcome, start: boolean, open: boolean) {
    if (open && (outcome.status === 'changed' || outcome.status === 'rejected')) {
      op = undefined // the form shows the reason
      return
    }
    const mine = epoch
    if (open) creating = false
    if (op) op.name = outcome.name
    await refresh()
    // Do not replace a dialog that the user opened in the meantime.
    if (mine === epoch && outcome.name && !modal) {
      const m = data?.machines?.find(m => m.name === outcome.name)
      if (m) inspect(m)
      if (start && outcome.status === 'done') connect = outcome.name
    }
  }

  function go(to: Destination) {
    visit++ // show the requested tab, also when this screen is open
    navigate(to.page, to.section)
    tick().then(() => {
      const heading = to.anchor && (document.getElementById(to.anchor) ?? content.querySelector<HTMLElement>('h1'))
      if (heading) {
        heading.tabIndex = -1
        heading.focus()
      } else content.querySelector<HTMLInputElement>('input[type=search]')?.focus({ preventScroll: true })
    })
  }

  const togglePanel = () => { if (wide) settings.hostPanel = !settings.hostPanel }

  function shortcut(event: KeyboardEvent) {
    const command = commandKey(event)
    // The webview must not load the page again, also when a dialog is open.
    if (event.key === 'F5' || command && ['r', 'n'].includes(event.key.toLowerCase())) event.preventDefault()
    else if (event.defaultPrevented) return
    if (modal || menu || !command && (event.metaKey || event.ctrlKey) || event.altKey || event.shiftKey || event.repeat) return
    // These also work in a search field.
    if (command || event.key === 'F5') {
      const key = event.key.toLowerCase()
      if (key === 'b') settings.sidebar = !settings.sidebar
      else if (key === 'i') togglePanel()
      else if (key === 'r' || key === 'f5') { if (!loading) void refresh() }
      else if (key === 'n') { if (creatable) creating = true }
      else if (key === 'k') finding = true
      else if (key === ',' && mac) navigate('Settings')
      else return
      event.preventDefault()
      return
    }
    if (event.target instanceof Element && event.target.closest('input, select, textarea, dialog')) return
    const target = pages[Number(event.key) - 1]
    if (target) navigate(target)
    if (event.key === '/') {
      const search = content.querySelector<HTMLInputElement>('input[type=search]')
      if (search) { event.preventDefault(); search.focus() }
    }
  }

  onMount(() => {
    const updateTheme = () => systemLight = systemTheme.matches
    const updateWidth = () => wide = wideWindow.matches
    systemTheme.addEventListener('change', updateTheme)
    wideWindow.addEventListener('change', updateWidth)
    void refresh()
    return () => {
      systemTheme.removeEventListener('change', updateTheme)
      wideWindow.removeEventListener('change', updateWidth)
    }
  })
</script>

<svelte:window onfocus={returned} onkeydown={shortcut} onclickcapture={remember} onclick={openRow} />
<div class={['shell', { light, soft: settings.theme === 'soft', compact: settings.compact, railOnly: !settings.sidebar, panelOnly: !panel,
  solid: !settings.glass, still: !settings.motion, busy: loading || working || picking }]} data-page={page}>
  {#if settings.glass}<Backdrop {page}/>{/if}
  <header>
    <div class="brand">Scuro <span>Desktop</span></div>
    <div class="connection">
      <Icon name="Host" />
      <button class="host-button" title="Change Host" disabled={working} onclick={() => choosing = true}>
        <bdi>{host || 'Change Host'}</bdi>
        <span class="sr">Change Host</span><Icon name="Next" size={14}/>
      </button>
    </div>
    <div class="tools">
      <button aria-label="Find" title={`Find (${shown('K')})`} aria-haspopup="dialog" aria-keyshortcuts={spoken('K')} onclick={() => finding = true}><Icon name="Search" size={16}/></button>
      <button aria-label={light ? 'Use Dark Theme' : 'Use Light Theme'} onclick={() => settings.theme = light ? settings.night : 'light'}><Icon name={light ? 'Moon' : 'Sun'} size={16}/></button>
    </div>
    <WindowControls />
  </header>
  <div class="workspace">
    <nav class={['side', { closed: !settings.sidebar }]} aria-label="Screens">
      {#each pages as view, i}
        <button data-page={view} aria-current={page === view ? 'page' : undefined} aria-keyshortcuts={String(i + 1)}
          onclick={() => navigate(view)} title={view + ' (' + (i + 1) + ')'}>
          <Icon name={view} /><span class={{sr: !settings.sidebar}}>{view}</span>
          {#if view === 'Host' && issues.length}<span class="alert-dot" aria-label="Host issues"></span>{/if}
          <kbd aria-hidden="true">{i + 1}</kbd>
        </button>
      {/each}
      {const fold = $derived(settings.sidebar ? 'Collapse' : 'Expand')}
      <button class="fold" aria-label={fold + ' Sidebar'} aria-keyshortcuts={spoken('B')} title={`${fold} Sidebar (${shown('B')})`}
        onclick={() => settings.sidebar = !settings.sidebar}>
        <Icon name={fold} /><span class={{sr: !settings.sidebar}}>{fold}</span>
      </button>
    </nav>
    <article bind:this={content} tabindex="-1" aria-busy={loading}>
      {#if page === 'Settings'}
        <Settings bind:settings {saved} {data} pending={working} chooseHost={() => choosing = true} initial={section} turned={to => tab = to} />
      {:else if failure}
        <p role="alert">{failure}</p>
      {:else if !data}
        <p>Reading machines and host checks…</p>
      {:else if data.targetError}
        <h1>{page}</h1>
        <div class="notice warning" role="alert"><h2>Host unavailable</h2><p>{data.targetError.message}</p>
          <div class="actions">
            <button class="primary" disabled={working} onclick={() => choosing = true}>Change Host</button>
            <button onclick={refresh} disabled={loading}>Retry</button>
          </div>
        </div>
      {:else if page === 'Home'}
        <Home {data} activity={seen!} {updating} {loading} {openActivity} {navigate} {inspect} menu={openMenu} limit={settings.homeRows} {openRoute} {openProject} create={() => creating = true} newProject={() => naming = true} busy={pending} control={action => controlling = action} retry={refresh} chooseHost={working ? undefined : () => choosing = true} collapsed={settings.collapsed} hidden={settings.hidden} order={settings.homeOrder} {toggleSection} />
      {:else if page === 'Machines'}
        <Machines {data} busy={pending} {loading} control={action => controlling = action} retry={refresh} {navigate} {inspect} menu={openMenu} openProject={openRef} create={() => creating = true} bind:grouped={settings.byProject} />
      {:else if page === 'Host' && section === 'Upgrades'}
        {#key visit}<Upgrades {data} {navigate} {open} rebuild={renew} />{/key}
      {:else if page === 'Host' && section !== 'GPUs'}
        {#key visit}<Checks {data} {navigate} initial={section} />{/key}
      {:else}
        {#key page + section + visit}
          <Resources {page} {data} activity={seen!} {updating} {loading} {openActivity} retry={refresh} {navigate} initial={section} turned={to => tab = to} {open} {checkFile} addForward={reachable.length ? () => forwarding = true : undefined} clean={unusable.length ? () => cleaning = { images: unusable, epoch } : undefined} build={data?.can_build ? () => building = true : undefined} verifyVault={data?.can_backup_vault && !working ? () => vaultJob = { ref: '' } : undefined} {picking} />
        {/key}
      {/if}
    </article>
    <HostPanel {data} open={panel} narrow={!wide} toggle={togglePanel} navigate={(to, tab) => { visit++; navigate(to, tab) }} />
  </div>
  <footer>
    <section class="notifications" aria-label="Notifications">
      <button class="bell" aria-label="Activity" aria-haspopup="dialog" title="Activity" bind:this={bell}
        onclick={() => { bell.focus(); viewing = 'activity' }}><Icon name="Bell" size={16}/></button>
      <div class="messages">
        {#if message && messageAt === news}
          <Notice line text={message} dismiss={() => message = ''} />
        {:else if newest}
          {#key newest.attempt.id}
            <Notice line op={newest} dismiss={newest === copyNotice ? endCopy : () => op = undefined} cancel={newest === copyNotice ? endCopy : undefined} />
          {/key}
        {:else}
          No notifications
        {/if}
      </div>
    </section>
    <span class="host" title={system}>{system}</span>
    {#if data?.version && data.version !== 'unknown'}<span class="version">Scuro {data.version}</span>{/if}
    <span class="read" role="status">
      {#if loading}Reading Host…
      {:else if read.state === 'complete'}Last Read {attempted}
      {:else}
        <button class={['text-button', read.state === 'failed' ? 'error' : 'warning']} aria-haspopup="dialog" title="Read Details" onclick={() => viewing = 'read'}>{read.state === 'failed' ? 'Read Failed' : 'Partial Read ' + attempted}</button>
        {#if read.state === 'failed' && usable}<small class="value">Last Usable Read {usable}</small>{/if}
      {/if}
    </span>
    <button class="bell" aria-label="Refresh" title="Refresh (F5)" aria-keyshortcuts="F5 Control+R" disabled={loading} onclick={refresh}><Icon name="Refresh" size={15}/></button>
  </footer>
  <CloseDialog busy={pending} stop={stopToClose} />
  {#if menu}
    {#key menu}<Menu m={menu.m} at={menu.at} busy={pending} run={choose} close={closeMenu} />{/key}
  {/if}
  {#if viewing === 'read'}
    <ReadDialog {read} {loading} {attempted} {usable} {go} retry={refresh} chooseHost={!working ? () => choosing = true : undefined}
      close={() => {
        viewing = ''
        keepFocus() // a complete read removes the control that opened this
      }} />
  {:else if viewing}
    <ActivityDialog entries={activity} current={[op, transfer].filter(x => x && !x.outcome).map(x => x!.attempt)} {owner} {data} {go} clear={() => activity = []} close={() => viewing = ''} />
  {:else if finding}
    <Finder all={entries(data, shortcuts, pending)} go={pursue} close={() => finding = false} />
  {:else if asking}
    <PowerDialog {...asking} busy={pending} copying={transfer?.name === asking.m.name && copying} confirm={() => change(asking!.m, asking!.action)} close={() => asking = undefined} />
  {:else if controlling && data?.controls}
    <ControlDialog action={controlling} controls={data.controls} busy={pending} confirm={() => control(controlling!)} close={() => { controlling = undefined; keepFocus() }} />
  {:else if creating}
    <NewMachine target={data?.target} policies={inventory?.policies ?? []} projects={data?.projects?.list ?? []} waiting={pending} initialImage={creatingImage} {create} finished={created} close={() => { creating = false; creatingImage = '' }} />
  {:else if naming}
    <NewProject taken={data?.projects?.list.map(p => p.name) ?? []} {op} create={createProject} close={() => naming = false} />
  {:else if forwarding}
    <AddForward machines={reachable} target={data?.target ?? null} {op} add={addForward} close={() => forwarding = false} />
  {:else if cleaning}
    <CleanImages {...cleaning} busy={pending} remove={deleteImage} finished={mine => { if (mine === epoch) void refresh() }} close={() => { cleaning = undefined; keepFocus() }} />
  {:else if rebuilding && !building && data}
    <RebuildImage image={rebuilding} {host} {data} {refresh} restart={needsRestart} buildFromFile={data.can_build ? () => building = true : undefined} close={closeRebuild} />
  {:else if building && data}
    <BuildImage {data} {refresh} rebuild={rebuilding} restart={needsRestart} createWithImage={name => { building = false; rebuilding = ''; creatingImage = name; creating = true }} close={() => { building = false; rebuilding = ''; keepFocus() }} />
  {:else if vaultJob}
    <VaultBackup ref={vaultJob.ref} close={closeVaultJob} />
  {:else if choosing}
    <HostDialog target={data?.target} select={selectHost} removed={hostRemoved} close={() => choosing = false} />
  {:else if policy}
    <PolicyDialog {...policy} {op} {apply} machines={data?.machines ?? []} close={applied => { policy = undefined; if (applied) void refresh() }} />
  {:else if top && data && relations}
    {const links = $derived({ frame: top, parent: trail.at(-2), note, back, close: leave })}
    {#key top.id}
      {#if vault || disk || image}
        <StorageDialog {vault} {disk} {image} trail={links} {data} {relations} {op} remove={deleteStorage} {inspect} backupVault={!working && data.can_backup_vault && vault?.mode === 'sealed' && !vault.keep ? () => { if (vault) vaultJob = { ref: vault.ref } } : undefined} rebuild={renew} />
      {:else if project}
        <ProjectDialog {project} trail={links} {data} {relations} {op} apply={changeProject} rename={renameProject} {inspect} {openRoute} />
      {:else if route}
        <RouteDialog {route} trail={links} {relations} {inspect} {openPeer} edit={suggest} />
      {:else if forward}
        <ForwardDialog {forward} trail={links} {relations} {op} stop={stopForward} {inspect} />
      {:else if peer}
        <PeerDialog {peer} trail={links} {relations} {openRoute} />
      {:else if machine}
        <Inspector {machine} trail={links} {relations} {openProject} {openRoute} {op} {transfer} {copy} {endCopy} connect={connect === machine.name} {change} {remove} {apply} {setLabel} {clone} {refresh} {suggestion} {form} {host} {seek} made={made && op?.attempt.id === made.attempt ? made.m.name : ''} {openCopied} ours={ours === machine.name} machines={data.machines ?? []} peers={inventory?.peers ?? []} upgrades={data.upgrades?.items ?? []} rebuild={data.can_build ? renew : undefined} collapsed={settings.collapsed} {toggleSection} />
      {/if}
    {/key}
  {/if}
</div>
