<script lang="ts">
  import { endName, routeKey, stateTone, type Route } from './desktop'

  // A picture of the rows in the table. The table stays on the page. Each
  // connection has its own line on the right, so the labels never overlap.
  let { routes, open }: { routes: Route[], open: (key: string) => void } = $props()
  const head = 38, slot = 50, gap = 14, box = 40

  function group<T>(list: T[], key: (item: T) => string) {
    const groups = new Map<string, T[]>()
    for (const item of list) groups.set(key(item), [...groups.get(key(item)) ?? [], item])
    return [...groups]
  }
  const layout = $derived.by(() => {
    let y = 0
    const lines: { route: Route, y: number }[] = []
    const targets = group(routes, r => r.to).map(([name, list]) => {
      const top = y
      list.forEach((route, i) => lines.push({ route, y: top + head + slot * (i + .5) }))
      y += head + slot * list.length + gap
      return { name, top, list }
    })
    // Put each caller next to the middle of its lines, without an overlap.
    let bottom = 0
    const callers = group(lines, l => l.route.from).map(([name, list]) => ({ name, list, middle: list.reduce((n, l) => n + l.y, 0) / list.length }))
      .sort((a, b) => a.middle - b.middle)
      .map(c => {
        const top = Math.max(bottom, c.middle - box / 2)
        bottom = top + box + gap
        return { ...c, top }
      })
    return { targets, callers, height: Math.max(y, bottom) - gap }
  })
</script>

<div class="panel connections" role="group" aria-label="Diagram of the routes" data-section="diagram">
  <div class="map" style:height={layout.height + 'px'}>
    <svg aria-hidden="true" viewBox={'0 0 100 ' + layout.height} preserveAspectRatio="none">
      {#each layout.callers as c}
        {#each c.list as l}
          {const from = $derived(c.top + box / 2)}
          <path class={['line', stateTone(l.route.status)]} d={`M0 ${from} C50 ${from} 50 ${l.y} 100 ${l.y}`} />
        {/each}
      {/each}
    </svg>
    {#each layout.callers as c}
      <div class="caller" style:top={c.top + 'px'} style:height={box + 'px'} title={c.name}><b>{endName(c.name)}</b></div>
    {/each}
    {#each layout.targets as t}
      <div class="target" style:top={t.top + 'px'}>
        <div class="to" style:height={head + 'px'} title={t.name}><b>{endName(t.name)}</b></div>
        {#each t.list as r}
          <button data-focus={'diagram ' + routeKey(r)} style:height={slot + 'px'} title={r.note} onclick={() => open(routeKey(r))}>
            <span>Port {r.port} from {endName(r.from)}</span><span class={'state ' + stateTone(r.status)}>{r.status || 'Unknown'}</span>
            {#if r.note}<small>{r.note}</small>{/if}
          </button>
        {/each}
      </div>
    {/each}
  </div>
</div>
