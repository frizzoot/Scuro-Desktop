<script lang="ts">
  import { onMount } from 'svelte'
  import Icon from './Icon.svelte'
  import { destination, guidance, limit, results, titles, type ActivityEntry, type Attempt, type Destination } from './activity'
  import { hostName, type Overview, type Target } from './desktop'

  // The changes that Desktop submitted to one host. Nothing here submits one.
  let { entries, current, owner, data, go, clear, close }: {
    entries: ActivityEntry[], current: Attempt[], owner?: Target, data?: Overview,
    go: (to: Destination) => void, clear: () => void, close: () => void,
  } = $props()
  let dialog: HTMLDialogElement
  let closer: HTMLButtonElement
  onMount(() => dialog.showModal())

  // Why a list cannot be opened now, or empty.
  function blocked(to: Destination) {
    if (!data?.target) return 'The host is not verified. Close this dialog and refresh.'
    const list = to.section === 'Vaults' ? data.inventory?.vaults : to.section === 'Disks' ? data.inventory?.disks : to.section === 'Images' ? data.inventory?.images : to.section === 'Forwards' ? data.inventory?.forwards : to.page === 'Home' ? data.projects : data.machines
    return list ? '' : 'The last read did not return this list. Close this dialog and refresh.'
  }
  function open(to: Destination) {
    if (blocked(to)) return
    dialog.close()
    go(to)
  }
  function empty() {
    clear()
    closer.focus()
  }
  // The date is left out for today.
  function time(ms: number) {
    const at = new Date(ms)
    return at.toLocaleString(undefined, { dateStyle: at.toDateString() === new Date().toDateString() ? undefined : 'medium', timeStyle: 'medium' })
  }
</script>

{#snippet title(a: Attempt)}<strong id={'activity-' + a.id}>{titles[a.action]}{#if a.subject}{' '}<bdi>{a.subject}</bdi>{/if}</strong>{/snippet}

<dialog class="wide activity" bind:this={dialog} aria-labelledby="activity-title" aria-busy={!!current.length} onclose={close}>
  <div class="dialog-title">
    <h2 id="activity-title">Activity</h2>
    <button aria-label="Close" bind:this={closer} onclick={() => dialog.close()}><Icon name="Close"/></button>
  </div>
  <dl>
    <dt>Host</dt><dd>{owner ? hostName(owner) : 'Not verified'}{#if owner && !data?.target}<small>Not verified now</small>{/if}</dd>
    {#if owner}<dt>Linux Account</dt><dd>{owner.user} (UID {owner.uid})</dd>{/if}
  </dl>
  {#if current.length}
    <h3>In Progress</h3>
    {#each current as attempt (attempt.id)}
      <div class="attempt">
        {@render title(attempt)}
        <small>Submitted {time(attempt.startedAt)}</small>
        <span class="state">Waiting for Result</span>
      </div>
    {/each}
  {/if}
  <h3>Recent Results</h3>
  {#if entries.length}
    <ol>
      {#each entries as entry (entry.id)}
        {const to = $derived(destination(entry.action))}
        {const reason = $derived(blocked(to))}
        <li class="attempt">
          <div>
            {@render title(entry)}
            <p>{guidance(entry)}</p>
            {#if reason}<small id={'blocked-' + entry.id}>{reason}</small>{/if}
          </div>
          <div>
            <small>Submitted {time(entry.startedAt)}</small>
            <small>Received {time(entry.receivedAt)}</small>
          </div>
          <div>
            <span class={'state ' + results[entry.status].tone}>{results[entry.status].label}</span>
            <button class="text-button" aria-disabled={!!reason} aria-describedby={'activity-' + entry.id + (reason ? ' blocked-' + entry.id : '')} onclick={() => open(to)}>{to.label}</button>
          </div>
        </li>
      {/each}
    </ol>
  {:else}
    <p class="empty">No results yet. Changes that you make in Desktop are listed here after Scuro replies.</p>
  {/if}
  <div class="actions sticky">
    <small>Desktop keeps the last {limit} results until you close it or change the host.</small>
    <button disabled={!entries.length} onclick={empty}>Clear History</button>
  </div>
</dialog>
