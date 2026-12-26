<script lang="ts">
  import Icon from './Icon.svelte'
  import CopyText from './CopyText.svelte'
  import { desktop, tabs, type Launch, type Overview, type Navigate } from './desktop'

  let { data, initial, navigate }: { data: Overview, initial: string, navigate: Navigate } = $props()
  let issuesOnly = $state(false)
  let query = $state('')
  let launch = $state<Launch>()
  $effect(() => { issuesOnly = initial === 'Issues' })
  const checks = $derived(data.doctor?.findings ?? [])
  const errors = $derived(checks.filter(f => f.level === 'error').length)
  const warnings = $derived(checks.filter(f => f.level === 'warning').length)
  const visible = $derived(checks.filter(f => (!issuesOnly || f.level !== 'ok') &&
    [f.message, f.hint, f.group, f.level].join(' ').toLowerCase().includes(query.trim().toLowerCase())))
</script>

<div class="title">
  <h1>Host</h1>
  <button onclick={async () => launch = await desktop().OpenDashboard().catch(() => ({ error: 'The terminal did not open.', command: '' }))}><Icon name="Terminal" size={16}/>Open Dashboard</button>
</div>
{#if launch?.error}
  <div class="notice warning" role="alert">{launch.error}{#if launch.command}<br><CopyText text={launch.command} what="Command" />{/if}</div>
{/if}
<div class="tabs">
  {#each tabs.Host as tab}
    <button aria-pressed={tab === 'Host Checks'} onclick={() => {
      if (tab === 'Host Checks') { query = ''; issuesOnly = false }
      else navigate('Host', tab)
    }}>{tab}</button>
  {/each}
</div>
{#if data.doctor}
  <div class="host-line">
    <strong>{data.doctor.os}</strong> <small class="value">{data.doctor.kernel}</small>
    <small class="value check-counts">{checks.length - warnings - errors} passed · {warnings} {warnings === 1 ? 'warning' : 'warnings'} · {errors} {errors === 1 ? 'error' : 'errors'}</small>
  </div>
  <div class="filters">
    <div class="search"><Icon name="Search"/><input type="search" placeholder="Search checks" aria-label="Search Host Checks" bind:value={query}></div>
    <label class="check"><input type="checkbox" bind:checked={issuesOnly}> Show Only Warnings and Errors</label>
  </div>
  <div class="panel">
    {#each visible as check}
      <div class="finding">
        <span class={'state ' + check.level}>{check.level === 'ok' ? 'OK' : check.level}</span>
        <div>{check.message}
          {#if check.hint}<p>{check.hint}</p>{/if}
        </div>
        <small class="value">{check.group === 'image-builds' ? 'Image Builds' : check.group}</small>
      </div>
    {:else}
      <p class="empty">{query ? 'No checks match the search.' : issuesOnly ? 'No warnings or errors.' : 'Scuro returned no checks.'}</p>
    {/each}
  </div>
{:else}
  <div class="notice"><h2>Host checks unavailable</h2><p>{data.hostError}</p></div>
{/if}
