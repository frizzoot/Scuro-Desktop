<script lang="ts">
  import { tick } from 'svelte'
  import CopyText from './CopyText.svelte'
  import DetailDialog from './DetailDialog.svelte'
  import Icon from './Icon.svelte'
  import Notice from './Notice.svelte'
  import { forwardState, stateTone, type Forward, type Machine, type Operation } from './desktop'
  import type { Trail } from './navigation'
  import type { Relations } from './relations'

  // One background forward of this account.
  let { forward, trail, relations, op, stop, inspect }: {
    forward: Forward, trail: Trail, relations: Relations, op?: Operation, stop: (f: Forward) => void, inspect: (m: Machine) => void,
  } = $props()
  let asking = $state(false)
  let button = $state<HTMLElement>()
  let sent = $state(false) // the operation on screen started here
  const busy = $derived(!!op && !op.outcome)
  const machine = $derived(relations.machine(forward.vm))
  const status = $derived(forwardState(forward))
  function cancel() {
    asking = false
    void tick().then(() => button?.focus())
  }
  function confirm() {
    asking = false
    sent = true
    stop(forward)
  }
</script>

<DetailDialog {...trail} title={trail.frame.label} busy={sent && busy}>
  <dl>
    <dt>State</dt><dd><span class={'state ' + stateTone(status)}>{status}</span></dd>
    <dt>Machine</dt><dd>{#if machine}<button class="text-button" data-focus={'machine ' + machine.name} onclick={() => inspect(machine)}>{machine.label || machine.name}</button>{:else}{forward.vm}{/if}</dd>
    <dt>Guest Port</dt><dd>{forward.port}</dd>
    <dt>Host Listener</dt><dd>{#if forward.listen === '-'}Unknown{:else}<CopyText text={forward.listen} what="Host Listener" />{/if}</dd>
    <dt>Key</dt><dd>{#if forward.needs_key}Required<small>The command <code>scuro forward ls</code> shows the path of the key file.</small>{:else if forward.needs_key === false}None<small>Every program on this host can use the forward.</small>{:else}Unknown<small>Scuro did not say if the forward has a key.</small>{/if}</dd>
  </dl>
  {#if forward.needs_key}<p class="empty">A request over HTTP must have the header <code>Authorization: Bearer KEY</code>, with this key. A browser cannot send it.</p>{/if}
  <div class="actions sticky">
    {#if sent && op}<Notice {op} />{/if}
    {#if asking}
      <div class="notice warning" role="alertdialog" aria-label="Stop Forward" tabindex="-1" {@attach box => box.focus({ preventScroll: true })}>
        <strong>Stop the forward to {forward.vm}:{forward.port}?</strong>
        <p>Programs on this host that use it lose the connection.{forward.needs_key ? ' Its key is deleted.' : ''} The machine keeps running.</p>
        <div class="actions">
          <button class="primary" data-action="stop" disabled={busy} onclick={confirm}>Stop Forward</button>
          <button onclick={cancel}>Cancel</button>
        </div>
      </div>
    {:else}
      <button data-action="stop" bind:this={button} disabled={busy} onclick={() => asking = true}><Icon name="Stop" size={16}/>Stop Forward</button>
    {/if}
  </div>
</DetailDialog>
