<script lang="ts">
  import { onMount } from 'svelte'
  import type { Check } from './desktop'

  // One check that changes nothing. The answer has its own line below the name,
  // so nothing moves when it changes. The window shows the reason of a failure.
  // Without a word for a pass, the answer itself is on the line.
  let { subject, passed, label, run, tell }: {
    subject: string, passed?: string, label: string, run: () => Promise<Check>, tell: (subject: string, reason: string) => void,
  } = $props()
  let alive = true
  let checking = $state(false)
  let result = $state<Check>()
  onMount(() => () => { alive = false })
  async function check() {
    if (checking) return
    checking = true
    tell(subject, '')
    const next = await run().catch(() => ({ ok: false, message: 'Desktop could not run this check. Try again.' }))
    if (!alive) return
    result = next
    checking = false
    if (!next.ok) tell(subject, next.message)
  }
</script>

<div class="probe" role="status" aria-busy={checking}>
  <div class="ssh">
    <span>{subject} {#if checking}<span class="state">Checking…</span>
      {:else if !result}<span class="state">not checked</span>
      {:else if result.ok}<span class={['state ok', { answer: !passed }]} title={result.message}>{passed ?? result.message}</span>
      {:else}<span class="state error">failed</span>{/if}</span>
    <button aria-label={label} aria-disabled={checking} onclick={check}>Check</button>
  </div>
</div>
