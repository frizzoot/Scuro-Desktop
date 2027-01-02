<script lang="ts">
  import { untrack } from 'svelte'
  import DetailDialog from './DetailDialog.svelte'
  import Machine, { type View } from './Machine.svelte'
  import type { Action, Clone, CopyRequest, Machine as Row, Operation, Outcome, Peer, Project, Route, Seek, Upgrade } from './desktop'
  import type { Trail } from './navigation'
  import type { CollapsibleSection, SectionFlags } from './preferences'
  import RelatedItems from './RelatedItems.svelte'
  import type { Relations } from './relations'

  let { machine, trail, relations, openProject, openRoute, op, transfer, copy, endCopy, connect, change, remove, apply, setLabel, clone, refresh, suggestion, form, host, seek, made, openCopied, ours, machines, peers, upgrades, rebuild, collapsed, toggleSection }: {
    machine: Row, trail: Trail, relations: Relations, openProject: (p: Project) => void, openRoute: (r: Route) => void, op?: Operation, connect: boolean,
    change: (m: Row, action: Action) => void,
    transfer?: Operation, copy: (m: Row, request: CopyRequest, text: string) => Promise<Outcome | undefined>, endCopy: () => void,
    remove: (m: Row, token: string) => Promise<Outcome | undefined>,
    apply: (m: Row, token: string) => Promise<Outcome | undefined>,
    setLabel: (m: Row, label: string) => Promise<Outcome | undefined>, clone: (m: Row, review: Clone) => Promise<Outcome | undefined>, refresh: () => void, suggestion: string, form: string, host: string, seek?: Seek, made: string, openCopied: () => void, ours: boolean, machines: Row[], peers: Peer[], upgrades: Upgrade[], rebuild?: (image: string) => void,
    collapsed: SectionFlags<CollapsibleSection>, toggleSection: (id: CollapsibleSection) => void,
  } = $props()
  let shown = ''
  // The suggestion and the form are for the machine as it was when this opened.
  const first = untrack(() => machine.ref)
  let replaced = $state(false)
  // The next boot of the machine opens in the same tab.
  let view = $state<View>(untrack(() => form === 'watch' ? 'live' : form === 'network' ? 'network' : 'details'))
  // A new reference means another boot or definition. Say so, unless the
  // read follows a change that the user made here.
  $effect(() => {
    if (shown && shown !== machine.ref) replaced = !ours
    shown = machine.ref
  })
</script>

<DetailDialog {...trail} title={machine.label || machine.name} kind="wide machine" closeLabel="Close Details">
  {#key machine.ref}
    <Machine m={machine} {replaced} op={op?.name === machine.name ? op : undefined} busy={!!op && !op.outcome} {transfer} {copy} {endCopy} {connect} {change} {remove} {apply} {setLabel} {clone} {refresh} {machines} {peers} {upgrades} {rebuild} suggestion={machine.ref === first ? suggestion : ''} form={machine.ref === first ? form : ''} bind:view {host} seek={machine.ref === first ? seek : undefined} {made} {openCopied} {collapsed} {toggleSection}>
      <RelatedItems m={machine} {relations} view={trail.frame.view} {openProject} {openRoute} />
    </Machine>
  {/key}
</DetailDialog>
