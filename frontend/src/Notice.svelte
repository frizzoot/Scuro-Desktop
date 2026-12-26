<script lang="ts">
  import { desktop, type Operation } from './desktop'

  // The state of one change or copy: in progress, or what is known about its
  // result. The bottom bar also shows plain text this way, and all on one line.
  let { op, text = '', line = false, dismiss, cancel }: {
    op?: Operation, text?: string, line?: boolean, dismiss?: () => void, cancel?: () => void,
  } = $props()
  const tones = { done: '', cancelled: '', rejected: 'error', failed: 'error', partial: 'warning', unknown: 'warning', changed: 'warning' }
  const tone = $derived(op?.outcome ? tones[op.outcome.status] : '')
  const running = $derived(!!op && !op.outcome)
  // Why the folder did not open. The next copy has a folder of its own.
  let failed = $state<{ copy?: number, why: string }>()
  const shown = $derived(failed && failed.copy === op?.attempt.id ? failed.why : '')
  const words = $derived((op ? op.outcome?.message ?? op.text : text) + (shown && ' ' + shown))
  async function open() {
    const copy = op?.attempt.id
    failed = { copy, why: await desktop().OpenReceived().catch(() => 'The folder did not open.') }
  }

  // Text that the line cuts off shows in full under the pointer or with the focus.
  let p: HTMLElement
  let whole = $state(false)
  const expand = () => { whole = line && p.scrollWidth > p.clientWidth }
  const reduce = () => { whole = false }
</script>

<svelte:window onkeydown={e => { if (e.key === 'Escape') reduce() }} />
<div class={['notice', 'operation', tone]} role={tone ? 'alert' : 'status'} aria-busy={running}
  onpointerenter={expand} onpointerleave={reduce} onfocusout={reduce}
  onfocusin={e => { if ((e.target as Element).matches(':focus-visible')) expand() }}>
  <p bind:this={p}>{words}</p>
  {#if op?.outcome?.received}<button onclick={open}>Open Folder</button>{/if}
  {#if running && cancel}<button disabled={op!.cancelling} onclick={cancel}>{op!.cancelling ? 'Cancelling…' : 'Cancel Copy'}</button>{/if}
  {#if !running && dismiss}<button onclick={dismiss}>Dismiss</button>{/if}
  {#if whole}<div class="whole" aria-hidden="true">{words}</div>{/if}
</div>
