<script lang="ts">
  import CopyText from './CopyText.svelte'
  import DetailDialog from './DetailDialog.svelte'
  import type { Trail } from './navigation'
  import type { Relations } from './relations'
  import { endName, sentence, stateTone, type Machine, type Peer, type Route } from './desktop'

  // One connection between two policies, in the words of Scuro.
  let { route, trail, relations, inspect, openPeer, edit }: {
    route: Route, trail: Trail, relations: Relations, inspect: (m: Machine) => void, openPeer: (p: Peer) => void, edit: (m: Machine, fix: string) => void,
  } = $props()
  // The advice is for one of the ends, and that end is on screen.
  const target = $derived(!route.fix ? undefined : route.fix_vm === route.from ? relations.end(route, 'from') : route.fix_vm === route.to ? relations.end(route, 'to') : undefined)
  const editable = $derived(!!target?.actions.includes('edit'))
  const peer = $derived(relations.peer(route))
  // What a program in the first machine connects to. This host has no such name,
  // and a caller on a paired host uses the name that its host gave to this one.
  const address = $derived(route.from === 'host' || route.to === 'host' || route.from.includes('/') ? '' : route.to + '.scuro:' + route.port)
  // Scuro does not say why an end is unavailable. Do not guess.
  const missing = $derived(route.unavailable === 'from' ? route.from : route.unavailable === 'to' ? route.to : '')
</script>

{#snippet end(side: 'from' | 'to')}
  {const name = $derived(route[side])}
  {const m = $derived(relations.end(route, side))}
  {#if m}<button class="text-button" data-focus={'ends ' + side} onclick={() => inspect(m)}>{m.label || m.name}</button><small class="value">{m.label && m.label !== name ? name + ' · ' : ''}{sentence(m.state)}</small>
  {:else}{endName(name)}{/if}
{/snippet}

<DetailDialog {...trail} title={endName(route.from) + ' to ' + endName(route.to)}>
  <dl>
    <dt>From</dt><dd>{@render end('from')}</dd>
    <dt>To</dt><dd>{@render end('to')}</dd>
    <dt>Port</dt><dd>{route.port}</dd>
    {#if peer}<dt>Paired Host</dt><dd><button class="text-button" data-focus={'peer ' + peer.name} onclick={() => openPeer(peer)}>{peer.name}</button></dd>{/if}
    {#if address}<dt>Address</dt><dd><CopyText text={address} what="Address" /></dd>{/if}
    <dt>Status</dt><dd><span class={'state ' + stateTone(route.status)}>{route.status || 'Unknown'}</span></dd>
    {#if route.note}<dt>Details</dt><dd>{route.note}</dd>{/if}
  </dl>
  {#if route.status === 'Allowed'}
    <p class="empty">The policies allow this connection, and the machines run. Scuro has not tested the connection.</p>
  {:else if route.status === 'Waiting'}
    <p class="empty">The policies allow this connection. It can work when the machines run.</p>
  {:else if route.status === 'Remote'}
    <p class="empty">Scuro checked only the policy on this host. The policy on the paired host must also allow the connection.</p>
  {:else if missing}
    <p class="empty">Scuro does not say why {missing} is unavailable. Only the rule in the other policy is known.</p>
  {/if}
  {#if route.fix}
    <h3 data-section="change">Suggested Change</h3>
    <div class="dialog-body">
      <p>Scuro suggests this change to the policy of {route.fix_vm}. Make it only if you want this connection.
        {editable ? 'Nothing changes until you review and apply the edit.' : 'Desktop cannot edit this policy.'}</p>
      <code class="row">{route.fix}</code>
      {#if target && editable}
        <div class="actions"><button class="primary" data-focus="change" onclick={() => edit(target, route.fix)}>Edit Policy of {target.label || target.name}</button></div>
      {/if}
    </div>
  {/if}
</DetailDialog>
