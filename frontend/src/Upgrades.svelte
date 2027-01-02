<script lang="ts">
  import Icon from './Icon.svelte'
  import CopyText from './CopyText.svelte'
  import { archiveDate, desktop, renewable, tabs, upgradeName, upgradeRows, upgradeState, upgradeSteps, type Launch, type Overview, type Navigate, type Upgrade } from './desktop'

  let { data, navigate, open, rebuild }: {
    data: Overview, navigate: Navigate, open: (section: string, ref: string) => void,
    rebuild: (image: string) => void, // opens the review of a new build
  } = $props()
  let launch = $state<Launch>()
  const rows = $derived(data.upgrades && upgradeRows(data.upgrades.items).map(u => ({ u, name: upgradeName(u, data.machines), steps: upgradeSteps(u, data.upgrades!.items, data.machines) })))
  const unknown = $derived(rows?.filter(r => r.u.state === 'unknown').length ?? 0)

  // The list that shows the details of a component, and its reference there.
  function details(u: Upgrade): [string, string] | undefined {
    if (u.component === 'machines') return data.machines?.some(m => m.name === u.name) ? ['Machine Rules', u.name] : undefined
    const image = u.component === 'images' && data.inventory?.images?.find(x => x.name === u.name)
    return image && image.ref ? ['Images', image.ref] : undefined
  }
</script>

<div class="title">
  <h1>Host</h1>
  <button onclick={async () => launch = await desktop().OpenUpgrade().catch(() => ({ error: 'The terminal did not open.', command: '' }))}><Icon name="Terminal" size={16}/>Open Upgrade</button>
</div>
{#if launch?.error}
  <div class="notice warning" role="alert">{launch.error}{#if launch.command}<br><CopyText text={launch.command} what="Command" />{/if}</div>
{/if}
<div class="tabs">
  {#each tabs.Host as tab}<button aria-pressed={tab === 'Upgrades'} onclick={() => navigate('Host', tab)}>{tab}</button>{/each}
</div>
{#if rows}
  <div class="host-line">
    <strong>{data.upgrades!.outdated ? data.upgrades!.outdated + ' of ' + rows.length + (rows.length === 1 ? ' component is outdated' : ' components are outdated') : 'No component is outdated'}</strong>
    {#if unknown}<small class="value check-counts">{unknown} not compared</small>{/if}
  </div>
  <div class="panel upgrades">
    {#each rows as { u, name, steps }}
      {const link = $derived(details(u))}
      <div class="finding">
        <span class={['state', { outdated: 'warning', current: 'ok', unknown: '' }[u.state]]}>{upgradeState[u.state]}</span>
        <div>
          <div class="part">
            {#if link}<button class="name" data-focus={'upgrades ' + u.component + ' ' + u.name} onclick={() => open(...link!)}>{name}</button>{:else}<strong>{name}</strong>{/if}
            {#if u.installed || u.available}
              <span class="versions">
                {#if u.installed}<span class="sr">Installed</span><span>{u.installed}</span>{/if}
                {#if u.state === 'outdated' && u.available}<Icon name="Arrow" size={14}/><span class="sr">Available</span><span>{u.available}</span>{/if}
              </span>
            {/if}
          </div>
          {#if steps.length}<p>{steps.join(' ')}</p>{/if}
          {#if u.component === 'images' && renewable(data, u.name)}
            {#if u.rebuild!.newer_snapshot}<p>Scuro has newer packages of {archiveDate(u.rebuild!.newer_snapshot)} for it.</p>{/if}
            <div class="actions"><button data-focus={'rebuild ' + u.name} aria-label={'Review Rebuild of ' + u.name} onclick={() => rebuild(u.name)}>Review Rebuild</button></div>
          {:else if u.command}<CopyText text={u.command} what="Command" />{/if}
        </div>
      </div>
    {:else}
      <p class="empty">Scuro returned no components.</p>
    {/each}
  </div>
  <p class="footnote">The upgrade opens in a terminal. It shows its steps and asks before it changes anything. It also asks kernel.org for newer Linux versions, which this list does not.</p>
{:else}
  <div class="notice"><h2>Upgrades unavailable</h2><p>{data.upgradeError || 'Scuro did not return this list.'}</p></div>
{/if}
