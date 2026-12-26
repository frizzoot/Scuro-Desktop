<script lang="ts">
  import CheckLine from './CheckLine.svelte'
  import CopyText from './CopyText.svelte'
  import DetailDialog from './DetailDialog.svelte'
  import { desktop, endName, routeKey, stateTone, type Peer, type Route } from './desktop'
  import type { Trail } from './navigation'
  import type { Relations } from './relations'

  // One paired host. The list says that this host trusts it, not that it answers.
  let { peer, trail, relations, openRoute }: { peer: Peer, trail: Trail, relations: Relations, openRoute: (r: Route) => void } = $props()
  const routes = $derived(relations.peerRoutes(peer))
  let reason = $state('') // of a check that failed
</script>

<DetailDialog {...trail} title={'Paired Host ' + peer.name}>
  {#if peer.address}
    <div class="probes"><CheckLine subject="Connection" label="Check Connection" run={() => desktop().CheckPeer(peer.ref)} tell={(_, text) => reason = text} /></div>
  {/if}
  <dl>
    <dt>Address</dt><dd>{#if peer.address}<CopyText text={peer.address} what="Address" />{:else}None<small>{peer.name} can connect to this host, but this host cannot connect to {peer.name}.</small>{/if}</dd>
    <dt>Fingerprint</dt><dd class="digits"><CopyText text={peer.fingerprint} what="Fingerprint" /><small>On {peer.name}, <code>scuro peer id</code> shows the same digits.</small></dd>
    <dt>Paired</dt><dd>{peer.paired ? new Date(peer.paired * 1000).toLocaleString() : 'Unknown'}</dd>
  </dl>
  <h3 data-section="routes">Connections</h3>
  {#if routes.rows?.length}
    <div class="related"><table>
      <thead class="sr"><tr><th>Connection</th><th>Port</th><th>Status</th></tr></thead>
      <tbody>
        {#each routes.rows as r}
          <tr>
            <td><button class="name" data-focus={'routes ' + routeKey(r)} onclick={() => openRoute(r)}>{endName(r.from)} to {endName(r.to)}<span class="sr">{' on port ' + r.port}</span></button></td>
            <td>Port {r.port}</td>
            <td><span class={'state ' + stateTone(r.status)}>{r.status}</span></td>
          </tr>
        {/each}
      </tbody>
    </table></div>
  {/if}
  {#if routes.problem}<p class="empty">{routes.problem}</p>
  {:else if !routes.rows?.length}<p class="empty">No policy of this account has a rule for {peer.name}.</p>
  {:else}<p class="empty">Remote means that Scuro checked only the policy on this host. The policy on {peer.name} must also allow the connection.</p>{/if}
  {#if reason}<div class="news"><div class="notice warning" role="status"><p><b>Connection</b> {reason}</p></div></div>{/if}
</DetailDialog>
