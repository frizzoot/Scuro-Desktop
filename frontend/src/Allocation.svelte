<script lang="ts">
  import Icon from './Icon.svelte'
  import { memory, type Overview } from './desktop'

  // What the running and paused machines have. A limit of the host counts the
  // machines of all users, so then Scuro's own sums are shown. No search or
  // group on the screen changes these numbers.
  let { data }: { data: Overview } = $props()
  const machines = $derived(data.machines ?? [])
  const active = $derived(machines.filter(m => m.state === 'running' || m.state === 'paused'))
  const limits = $derived(data.inventory?.limits)
  // A partial sum would understate the configured amount.
  function total(field: 'vcpus' | 'memory_mib') {
    if (!data.machines || machines.some(m => m.state === 'unknown') || active.some(m => !m.spec?.[field])) return undefined
    return active.reduce((sum, m) => sum + m.spec![field], 0)
  }
  const size = (mib?: number) => mib === 0 ? '0 MiB' : memory(mib)
  function amount(used: number | undefined, max: number | undefined, text: (n?: number) => string) {
    if (!max) return { used, max: 0, text: text(used), full: false }
    const [a, b] = [text(used), text(max)]
    const unit = b.replace(/^[\d.,]+/, '')
    return { used, max, text: (unit && a.endsWith(unit) ? a.slice(0, -unit.length) : a) + ' / ' + b, full: used !== undefined && used >= max }
  }
  const rows = $derived([
    { name: 'vCPUs', ...amount(limits?.vcpu_limit ? limits.vcpus_allocated : total('vcpus'), limits?.vcpu_limit, n => n === undefined ? '—' : String(n)) },
    { name: 'RAM', ...amount(limits?.memory_mib_limit ? limits.memory_mib_allocated : total('memory_mib'), limits?.memory_mib_limit, size) },
  ])
</script>

<div class="allocation" role="group" aria-label="Allocation">
  <Icon name="Chip" size={16}/>
  <span>Running and paused</span>
  {#each rows as r (r.name)}
    <span class="amount"><strong>{r.text} {r.name}</strong>
      {#if r.max && r.used !== undefined}<meter aria-label={r.name + ' of the host limit'} min="0" max={r.max} high={r.max * 0.85} optimum="0" value={Math.min(r.used, r.max)}></meter>{/if}
      {#if r.full}<b class="warning">At limit</b>{/if}</span>
  {/each}
  {#if rows.some(r => r.max)}<small>Host limits cover all users.</small>{/if}
</div>
