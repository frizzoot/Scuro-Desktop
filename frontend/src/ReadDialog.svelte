<script lang="ts">
  import { onMount } from 'svelte'
  import Icon from './Icon.svelte'
  import { visible } from './desktop'
  import type { Destination } from './activity'
  import type { ReadStatus, Section } from './readStatus'

  // What the latest read returned. Everything here only reads.
  let { read, loading, attempted, usable, go, retry, chooseHost, close }: {
    read: ReadStatus, loading: boolean, attempted: string, usable: string,
    go: (to: Destination) => void, retry: () => void, chooseHost?: () => void, close: () => void,
  } = $props()
  let dialog: HTMLDialogElement
  onMount(() => dialog.showModal())

  const labels = { complete: 'Complete', partial: 'Partial Read', failed: 'Read Failed' }
  const tones = { complete: 'ok', partial: 'warning', failed: 'error' }
  const anchors: Record<string, string> = { Projects: 'projects-title', Inventory: 'inventory-title', 'Block and Pause': 'controls-title' }
  function open(s: Section) {
    dialog.close()
    go({ page: s.page, section: s.tab, label: s.label, anchor: anchors[s.label] })
  }
</script>

<dialog class="inspector" bind:this={dialog} aria-labelledby="read-title" aria-busy={loading} onclose={close}>
  <div class="dialog-title">
    <h2 id="read-title">Read Details</h2>
    <button aria-label="Close" onclick={() => dialog.close()}><Icon name="Close"/></button>
  </div>
  <dl>
    <dt>Status</dt><dd role="status">{#if loading}Reading Host…{:else}<span class={'state ' + tones[read.state]}>{labels[read.state]}</span>{/if}</dd>
    {#if attempted}<dt>Last Attempt</dt><dd>{attempted}</dd>{/if}
    {#if read.state !== 'complete'}<dt>Last Usable Read</dt><dd>{usable || 'None on this host'}</dd>{/if}
  </dl>
  {#if read.state === 'failed'}
    <div class="notice error"><strong>Desktop has no current data from this host</strong><p>{read.cause}</p></div>
  {:else if read.state === 'partial'}
    <p class="empty">Desktop shows everything that Scuro returned. These sections are missing or incomplete.</p>
    {#each read.gaps as gap}
      <div class="gap">
        <p>{gap.reason}</p>
        <div class="sections">
          {#each gap.sections as s}
            <button class="text-button" onclick={() => open(s)}>{s.label}</button>
          {/each}
        </div>
        {#each new Set(gap.sections.map(s => visible(s.scope)).filter(Boolean)) as text}<small>{text}</small>{/each}
      </div>
    {/each}
  {:else}
    <p class="empty">Scuro returned every section. An empty list means that there are no entries.</p>
  {/if}
  <div class="actions sticky">
    {#if chooseHost && read.state === 'failed'}<button onclick={() => { dialog.close(); chooseHost() }}>Change Host</button>{/if}
    <button class="primary" aria-disabled={loading} onclick={() => { if (!loading) retry() }}>Retry</button>
  </div>
</dialog>
