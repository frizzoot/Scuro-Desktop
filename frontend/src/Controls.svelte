<script lang="ts">
  import { held, type ControlAction, type Overview } from './desktop'

  // What holds all machines of this account, and why. The user asks for a hold
  // here. Root can have one too. Without a hold or a
  // problem there are only the two actions, on one line.
  let { data, part, busy, loading, ask, retry }: {
    data: Overview, part: 'banner' | 'quick', // where this is: above the lists, or beside the amounts
    busy: boolean, loading: boolean, ask: (action: ControlAction) => void, retry: () => void,
  } = $props()
  const controls = $derived(data.controls)
  const banner = $derived(held(data))
  const list = $derived(controls?.list ?? [])
  const paused = $derived(list.filter(m => m.state === 'paused').length)
  const alone = $derived(list.filter(m => m.state === 'paused' && !m.held).length)
  const fixed = 'Scuro cannot save this setting on this host, so it cannot be changed.'
  const rows = $derived.by(() => {
    if (!controls) return []
    const c = controls
    const stays = c.host_network || c.machines || c.host_machines
    return [{
      name: 'Network', state: c.blocked ? 'Blocked' : 'Allowed', tone: c.blocked ? 'warning' : 'ok',
      action: c.network ? 'restore' as const : 'block' as const, label: c.network ? 'Restore Networking' : 'Block Networking',
      why: [
        c.network && 'You blocked it.',
        c.host_network && 'Root blocked it for all machines on this host.',
        c.blocked && (c.machines || c.host_machines) && 'It stays blocked while the machines are paused.',
        c.network && stays && 'Another block or pause is active, so it stays blocked after Restore Networking.',
        c.blocked && !c.network && !stays && 'Scuro blocked it because of a problem on this host. Review the host checks.',
      ],
      off: c.fixed || !c.network && c.host_network,
    }, {
      name: 'Machines', state: c.releasing ? 'Resume Incomplete' : c.machines || c.host_machines ? 'Paused' : 'Not Paused', tone: c.releasing || c.machines || c.host_machines ? 'warning' : 'ok',
      action: c.machines ? 'resume' as const : 'pause' as const, label: c.machines ? 'Resume All' : 'Pause All',
      why: [
        c.releasing ? 'Not every machine resumed. Select Resume All to try again.' : c.machines && 'You paused all machines. None can start.',
        c.host_machines && 'Root paused all machines on this host.',
        c.machines && c.host_machines && 'That pause stays active after Resume All.',
        (c.machines || c.host_machines) && list.length > 0 && `${paused} of ${list.length} ${list.length === 1 ? 'is' : 'are'} paused.`,
        alone > 0 && (alone === 1 ? '1 machine was already paused and stays paused.' : `${alone} machines were already paused and stay paused.`),
        ...list.filter(m => m.problem).map(m => m.name + ': ' + m.problem),
      ],
      off: c.fixed || !c.machines && c.host_machines,
    }]
  })
  const tones = { block: 'pause', pause: 'pause', restore: 'resume', resume: 'resume' }
</script>

{#snippet act(row: typeof rows[number])}
  <button data-action={tones[row.action]} disabled={busy || row.off} title={controls?.fixed ? fixed : undefined} onclick={() => ask(row.action)}>{row.label}</button>
{/snippet}
{#if part === 'banner' && banner}
  <section class="panel controls" role="group" aria-label="All My Machines" id="controls-title" tabindex="-1">
    {#if controls}
      <h2>All My Machines</h2>
      {#each rows as row (row.name)}
        <div>
          <span>{row.name}</span><span class={['state', row.tone]}>{row.state}</span>
          <small>{row.why.filter(Boolean).join(' ')}</small>
          {@render act(row)}
        </div>
      {/each}
      {#if controls.problem}<p class="warning">{controls.problem}{#if !list.length} The number of affected machines is not available.{/if}</p>{/if}
      {#if controls.fixed}<p>{fixed}</p>{/if}
    {:else}
      <div class="lost"><span class="state warning">Control status unavailable</span><small>{data.controlError}</small>
        <button disabled={loading} onclick={retry}>Retry</button></div>
    {/if}
  </section>
{:else if part === 'quick' && !banner && list.length}
  <div class="controls quick" role="group" aria-label="All My Machines" id="controls-title" tabindex="-1">
    <div><span>All my machines</span>{#each rows as row (row.name)}{@render act(row)}{/each}</div>
    {#if controls?.fixed}<p>{fixed}</p>{/if}
  </div>
{/if}
