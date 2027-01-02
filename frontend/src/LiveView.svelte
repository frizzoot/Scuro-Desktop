<script lang="ts">
  import { tick, untrack } from 'svelte'
  import Icon from './Icon.svelte'
  import LiveRows from './LiveRows.svelte'
  import Terminal from './Terminal.svelte'
  import { clock, type Mark, type NetworkActivityRow, type Seek } from './desktop'
  import { counterText, evidence, gauges, logState, noCounters, resets, scopeName, standing } from './live'
  import type { LiveTerminal } from './liveTerminal.svelte'
  import { arrangement as view, type Watch } from './watch.svelte'

  // One running machine while it works. This only looks: it starts nothing in the
  // machine by itself, and the machine keeps running when the view closes. A
  // terminal has the place of the log.
  let { watch, terminal, shell = $bindable(), ask, close, name, host, busy, mark, seek = $bindable(), review, refresh }: {
    watch: Watch, terminal: LiveTerminal, shell?: Terminal, // the one on screen
    ask: (text: string, paste: () => void) => void, close: () => void, name: string, host: string, busy: boolean,
    mark?: Mark, // a rule was reviewed and applied here
    seek?: Seek, // the row that gets the focus after a review
    review: (row: NetworkActivityRow) => void, refresh: () => void,
  } = $props()
  const now = $derived(standing({ state: watch.state, reason: watch.reason, again: watch.again, vm: watch.vm, use: watch.use, budget: watch.budget, blocks: watch.blocks ?? [] }, name))
  const meters = $derived(gauges(watch.use, watch.budget))
  const rows = $derived(watch.network?.rows ?? [])
  const blocked = $derived(rows.filter(r => r.tone === 'warning'))
  const other = $derived(rows.filter(r => r.tone !== 'warning'))
  const budget = $derived(watch.budget?.limited ? watch.budget : undefined)
  const proof = $derived(evidence(mark, watch.network))
  const waits = $derived(watch.state !== 'live' ? 'Available when Live View is connected' : busy ? 'Wait for the change that is running' : '')
  const logNote = $derived(logState(watch.logProblem || watch.error, watch.log.length > 0))
  const layouts = $derived([{ id: 'both', label: 'Balanced', icon: 'Split' }, { id: 'network', label: 'Network Only', icon: 'Network' },
    { id: 'log', ...terminal.shown ? { label: 'Terminal Only', icon: 'Terminal' } as const : { label: 'Console Log Only', icon: 'Logs' } as const }] as const)

  // The log follows its end until the user scrolls up.
  let log = $state<HTMLElement>()
  let follows = $state(true)
  const end = () => { if (log) log.scrollTop = log.scrollHeight }
  const scrolled = () => { if (log) follows = log.scrollHeight - log.scrollTop - log.clientHeight < 24 }
  $effect(() => {
    void watch.log
    void view.layout
    void view.split
    if (log && untrack(() => follows)) void tick().then(end)
  })
  function latest() {
    follows = true
    end()
    log?.focus({ preventScroll: true })
  }

  let panes = $state<HTMLElement>()
  let width = $state(0)
  const limit = (n: number) => Math.round(Math.max(25, Math.min(75, n)))
  const split = $derived(!terminal.shown ? view.split : view.terminal || limit(Math.max(50, 652 / width * 100)))
  function divide(part: number) {
    if (terminal.shown) view.terminal = limit(part)
    else view.split = limit(part)
  }
  function drag(event: PointerEvent) {
    const bar = event.currentTarget as HTMLElement
    if (!bar.hasPointerCapture(event.pointerId)) return
    const box = panes!.getBoundingClientRect()
    divide((event.clientX - box.left) / box.width * 100)
  }
  function nudge(event: KeyboardEvent) {
    const to = { ArrowLeft: split - 5, ArrowRight: split + 5, Home: 25, End: 75 }[event.key]
    if (to === undefined) return
    event.preventDefault()
    divide(to)
  }
</script>

<svelte:window onresize={() => { if (follows) end() }} />
<div class={['live', { old: watch.state !== 'live' }]}>
  <div class="standing">
    <span class={['state', now.tone]}>{now.mark}</span>
    <p role="status" class={{ warning: watch.error || now.limited }}>{watch.error || now.text}</p>
    {#if watch.error}<button class="text-button" onclick={() => watch.start()}>Try Again</button>
    {:else if watch.state === 'ended'}<button class="text-button" onclick={refresh}>{watch.again ? 'Watch New Start' : 'Refresh'}</button>{/if}
    <small title="Host">{host}{#if watch.at && watch.state !== 'live'}<br>{clock(watch.at)}{/if}</small>
    <div class="layouts" role="group" aria-label="Layout">
      {#each layouts as l (l.id)}<button aria-pressed={view.layout === l.id} aria-label={l.label} title={l.label} onclick={() => view.layout = l.id}><Icon name={l.icon} size={15}/></button>{/each}
    </div>
  </div>
  {#if meters.length}
    <div class="gauges" role="group" aria-label="Use">
      {#each meters as g (g.name)}
        <div><span>{g.name}</span><b class={g.tone}>{g.text}</b>
          <progress class={g.tone} aria-label={g.name} max="1" value={g.part ?? 0} hidden={g.part === undefined}></progress></div>
      {/each}
    </div>
  {/if}
  <div class={['panes', view.layout]} bind:this={panes} bind:clientWidth={width} style:--split={split + '%'}>
    {#if view.layout !== 'network' && terminal.shown}
      <Terminal {terminal} {name} {ask} {close} bind:this={shell} />
    {:else if view.layout !== 'network'}
      <section class="log">
        <div class="heading"><h4>Console Log</h4>
          {#if terminal.message}<small role="status" title={terminal.message}>{terminal.message}</small>{/if}
          {#if logNote}<small class="warning" role="status" title={logNote}>{logNote}</small>{/if}
          {#if !follows}<button class="more-rows" onclick={latest}><Icon name="Down" size={12}/>Latest</button>{/if}</div>
        <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
        <div class="text" role="region" aria-label="Console Log" tabindex="0" bind:this={log} onscroll={scrolled}>
          {#each watch.log as b (b.id)}<div>{b.text}</div>{:else}<p class="empty">{logNote ? 'The log could not be read.' : watch.state === 'opening' || !watch.state ? 'Reading the log…' : 'No output yet.'}</p>{/each}
        </div>
      </section>
    {/if}
    {#if view.layout === 'both'}
      <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
      <div class="divider" role="separator" aria-orientation="vertical" aria-label="Divider" aria-valuemin="25" aria-valuemax="75" aria-valuenow={split} tabindex="0"
        title="Drag to change the width. Double-click to reset it."
        onpointerdown={e => e.currentTarget.setPointerCapture(e.pointerId)} onpointermove={drag} onkeydown={nudge} ondblclick={() => { if (terminal.shown) view.terminal = 0; else view.split = 50 }}></div>
    {/if}
    {#if view.layout !== 'log'}
      <div class="network">
        {#if proof}<p class="since" role="status"><span class={['state', proof.tone]}>{proof.text}</span> {proof.more}</p>{/if}
        <LiveRows title="Blocked Requests" rows={blocked} empty={watch.network ? 'No blocked requests.' : 'Reading the network…'} blocked={waits} {review} bind:seek />
        <LiveRows title="Recent Activity" rows={other} empty={watch.network ? 'No connections yet.' : ''} blocked={waits} {review} />
        {#if budget}
          <section class="budget">
            <div class="heading"><h4>Data Budget</h4><small>Begins again {resets(budget)}</small></div>
            <div class="list" role="region" aria-label="Data Budget">
              <ul>
                {#each budget.counters as c, i (i)}
                  <li><span>{scopeName(c.scope)} · {c.direction === 'upload' ? 'Upload' : 'Download'}</span><span>{counterText(c.used_bytes, c.limit_bytes)}</span></li>
                {:else}
                  <li class={{ warning: budget.state === 'unknown' }}>{noCounters(budget)}</li>
                {/each}
              </ul>
              {#if budget.more}<p class="empty">{budget.more === 1 ? '1 more site has' : budget.more.toLocaleString() + ' more sites have'} a limit.</p>{/if}
            </div>
          </section>
        {/if}
      </div>
    {/if}
  </div>
</div>
