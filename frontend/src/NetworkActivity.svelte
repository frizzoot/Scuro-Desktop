<script lang="ts">
  import { onMount } from 'svelte'
  import { desktop, type Details, type NetworkActivity } from './desktop'

  // What this boot of the machine did on the network. It is read when the user
  // opens it and on Refresh, never by itself.
  let { ref, denied }: { ref: string, denied: Details['denied'] } = $props()
  let alive = true
  let reading = $state(false)
  let read = $state.raw<NetworkActivity>()
  onMount(() => () => { alive = false })

  async function refresh() {
    if (reading) return
    reading = true
    const next = await desktop().NetworkActivity(ref).catch(() => ({ error: { kind: 'retry', message: 'Desktop could not read the network activity.' } }) as NetworkActivity)
    if (!alive) return
    read = next
    reading = false
  }
  const time = (seconds: number) => {
    const at = new Date(seconds * 1000)
    return at.toLocaleString(undefined, { dateStyle: at.toDateString() === new Date().toDateString() ? undefined : 'short', timeStyle: 'medium' })
  }
  const lists = $derived([
    { name: 'Site', rows: read?.rows?.filter(r => !r.request) ?? [] },
    { name: 'Refused Requests on Open Connections', rows: read?.rows?.filter(r => r.request) ?? [] },
  ])
</script>

{#snippet again()}<button class="text-button" aria-label="Refresh Network Activity" aria-disabled={reading} onclick={refresh}>{reading ? 'Reading…' : 'Refresh'}</button>{/snippet}

<details class="network" ontoggle={event => { if (event.currentTarget.open && !read) void refresh() }}>
  <summary>Network Activity</summary>
  <div aria-busy={reading}>
  {#if !read}
    <p class="empty" role="status">Reading the network activity…</p>
  {:else if read.error}
    <div class="lead"><div class="empty" role="alert"><strong>Network activity unavailable</strong><p>{read.error.message}</p></div>{@render again()}</div>
  {:else if read.missing}
    <p class="empty">{read.missing} {denied?.length ? 'These are the recent refusals.' : 'There are no recent refusals.'}</p>
    {#if denied?.length}
      <dl>
        {#each denied as d}
          <dt>{time(d.at)}</dt><dd>{d.dest}<small>{[d.kind, d.reason].filter(Boolean).join(' · ')}</small></dd>
        {/each}
      </dl>
    {/if}
  {:else}
    <div class="lead"><p class="empty">Connections to sites outside since {time(read.since)}. An open connection does not confirm that a download or a login worked.</p>{@render again()}</div>
    {#each lists as { name, rows } (name)}
      {#if rows.length}
        <div class="table-scroll"><table>
          <thead><tr><th>{name}</th><th>Result</th><th class="number">Count</th><th>Last Seen</th></tr></thead>
          <tbody>
            {#each rows as r}
              <tr><td>{r.dest}</td><td><span class={['state', r.tone]}>{r.result}</span>{#if r.note}<small>{r.note}</small>{/if}</td>
                <td class="number">{r.count.toLocaleString()}</td><td>{time(r.last)}</td></tr>
            {/each}
          </tbody>
        </table></div>
      {/if}
    {/each}
    {#if !read.rows?.length}<p class="empty">No connections yet.</p>{/if}
    {#if read.events?.length}
      <p class="empty">Scuro also refused these without a destination: {read.events.map(e => `${e.text.toLowerCase()} (${e.count.toLocaleString()})`).join(', ')}.</p>
    {/if}
    {#if read.dropped}<p class="empty">The list was full, so Scuro removed {read.dropped === 1 ? '1 old row' : read.dropped.toLocaleString() + ' old rows'}.</p>{/if}
  {/if}
  </div>
</details>
