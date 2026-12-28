<script lang="ts">
  import type { ControlAction, Controls } from './desktop'

  // What holds all machines of this account, and why. The user asks for a hold
  // here. The administrator of the host can have one too.
  let { controls, busy, ask }: { controls: Controls, busy: boolean, ask: (action: ControlAction) => void } = $props()
  const list = $derived(controls.list ?? [])
  const paused = $derived(list.filter(m => m.state === 'paused').length)
  const alone = $derived(list.filter(m => m.state === 'paused' && !m.held).length)
  const fixed = 'Scuro cannot save this setting on this host, so it accepts no change.'
  const network = $derived({
    state: controls.blocked ? 'Blocked' : 'Allowed', tone: controls.blocked ? 'warning' : 'ok',
    action: controls.network ? 'restore' as const : 'block' as const, label: controls.network ? 'Restore Networking' : 'Block Networking',
    why: [
      controls.network && 'You blocked it.',
      controls.host_network && 'The administrator of this host blocks it.',
      controls.blocked && (controls.machines || controls.host_machines) && 'It stays blocked while the machines are held.',
      controls.blocked && !controls.network && !controls.host_network && !controls.machines && !controls.host_machines && 'Scuro blocks it for safety. Review the host checks.',
    ],
    off: controls.fixed ? fixed : !controls.network && controls.host_network ? 'The administrator of this host already blocks it.' : '',
  })
  const machines = $derived({
    state: controls.releasing ? 'Resume incomplete' : controls.machines || controls.host_machines ? 'Held' : 'Allowed', tone: controls.machines || controls.host_machines ? 'warning' : 'ok',
    action: controls.machines ? 'resume' as const : 'pause' as const, label: controls.machines ? 'Resume All' : 'Pause All',
    why: [
      controls.releasing ? 'Not every machine resumed. Select Resume All to try again.' : controls.machines && 'You paused all machines. None can start.',
      controls.host_machines && 'The administrator of this host holds them.',
      (controls.machines || controls.host_machines) && list.length > 0 && `${paused} of ${list.length} ${list.length === 1 ? 'is' : 'are'} paused.`,
      alone > 0 && (alone === 1 ? '1 was paused by itself and stays paused.' : `${alone} were paused by themselves and stay paused.`),
      ...list.filter(m => m.problem).map(m => m.name + ': ' + m.problem),
    ],
    off: controls.fixed ? fixed : !controls.machines && controls.host_machines ? 'The administrator of this host already holds them.' : '',
  })
</script>

<div class="controls" role="group" aria-label="All My Machines" id="controls-title" tabindex="-1">
  {#each [{ name: 'Networking', ...network }, { name: 'Execution', ...machines }] as row (row.name)}
    <div>
      <span>{row.name}</span><span class={['state', row.tone]}>{row.state}</span>
      <small>{row.why.filter(Boolean).join(' ')}</small>
      <button class="text-button" disabled={busy || !!row.off} title={row.off || undefined} onclick={() => ask(row.action)}>{row.label}</button>
    </div>
  {/each}
  {#if controls.problem}<p class="warning">{controls.problem}</p>{/if}
</div>
