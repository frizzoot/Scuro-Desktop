<script lang="ts">
  import { untrack } from 'svelte'

  // One amount: a common one, the one that the policy has, or another that
  // the user types.
  let { label, other, value = $bindable(), common, text, scale = 1, whole = false }: {
    label: string, other: string, value: number, common: number[], text: (n: number) => string, scale?: number,
    whole?: boolean, // at least 1, and no part of one
  } = $props()
  const first = untrack(() => value)
  const options = $derived([...new Set([...common, first])].sort((a, b) => a - b))
  let typed = $state<number>()
  let typing = $state(false)
  function pick(choice: number | 'other') {
    typing = choice === 'other'
    if (choice === 'other') typed = value / scale
    else value = choice
  }
  function type(n?: number | null) {
    typed = n ?? undefined
    if (typeof n === 'number') value = Math.round(n * scale)
  }
</script>

<label>{label}
  <select bind:value={() => typing ? 'other' : value, pick}>
    {#each options as n}<option value={n}>{text(n)}</option>{/each}
    <option value="other">Other…</option>
  </select>
</label>
{#if typing}<label>{other}<input type="number" min={whole ? 1 : 0} step={whole ? 1 : 'any'} required bind:value={() => typed, type}></label>{/if}
