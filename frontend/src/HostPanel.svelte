<script lang="ts">
  import Icon from './Icon.svelte'
  import { listed, resources, type Navigate, type Overview } from './desktop'
  import { shown, spoken } from './keys'

  // The inventory and the host checks, beside every screen. It mirrors the
  // sidebar. Closed, it keeps the icons, the counts and the marks for a problem.
  let { data, open, narrow, navigate, toggle }: {
    data?: Overview, open: boolean, narrow: boolean, // too narrow to open it
    navigate: Navigate, toggle: () => void,
  } = $props()
  const looks = {
    routes: ['Network'], host_access: ['Access'], forwards: ['Forwards'], peers: ['Peers'], images: ['Assets'], kernels: ['Kernel', 'Guest '], // no room for this part
    vaults: ['Vaults'], disks: ['Disks'], policies: ['Policies'], gpus: ['Chip'],
  } as const
  const rows = $derived(resources.map(({ name, key, label, page }) => {
    const list = data && listed(data, name)
    const bad = !list ? 0 : key === 'routes' ? data!.inventory!.routes!.filter(r => r.status === 'Blocked').length
      : key === 'policies' ? data!.inventory!.policies!.filter(p => p.valid === false).length : 0
    const [icon, hidden = ''] = looks[key]
    return { name, label, hidden, page, icon, count: list?.length, bad: bad ? bad + (key === 'routes' ? ' blocked' : ' invalid') : '' }
  }))
  const checks = $derived((['error', 'warning'] as const).map(level => ({
    level, count: data?.doctor?.findings.filter(f => f.level === level).length,
    ...(level === 'error' ? { label: 'Errors', icon: 'Error' } as const : { label: 'Warnings', icon: 'Warning' } as const),
  })))
  const fold = $derived(open ? 'Collapse' : 'Expand')
</script>

{#snippet count(n: number | undefined)}<span class="count">{#if n === undefined}<span aria-hidden="true">—</span><span class="sr">Unknown</span>{:else}{n}{/if}</span>{/snippet}

<aside class={['side', 'host-panel', { closed: !open }]} aria-label="Inventory and host checks">
  <div role="group" aria-label="Inventory" id="inventory-title" tabindex="-1">
    {#each rows as row}
      <button data-page={row.page} title={row.label + ': ' + (row.count ?? 'Unknown') + (row.bad ? ', ' + row.bad : '')} onclick={() => navigate(row.page, row.name)}>
        <Icon name={row.icon}/><span class={{ sr: !open }}>{#if row.hidden}<span class="sr">{row.hidden}</span>{/if}{row.label.slice(row.hidden.length)}</span>
        {#if row.bad}<span class="alert-dot"></span>{/if}
        {@render count(row.count)}
        {#if row.bad}<span class="sr">{row.bad}</span>{/if}
      </button>
    {/each}
  </div>
  <div role="group" aria-label="Host Checks" class="checks">
    {#each checks as check}
      <button class={check.count ? check.level : ''} title={'Host Checks: ' + (check.count ?? 'Unknown') + ' ' + (check.count === 1 ? check.level : check.level + 's')}
        onclick={() => navigate('Host', check.count ? 'Issues' : '')}>
        <Icon name={check.icon}/><span class={{ sr: !open }}>{check.label}</span>
        {@render count(check.count)}
      </button>
    {/each}
    <button class={data?.upgrades?.outdated ? 'warning' : ''} title={'Upgrades: ' + (data?.upgrades?.outdated ?? 'Unknown') + ' outdated'} onclick={() => navigate('Host', 'Upgrades')}>
      <Icon name="Upgrade"/><span class={{ sr: !open }}>Upgrades</span>
      {@render count(data?.upgrades?.outdated)}
    </button>
  </div>
  <button class="fold" aria-label={fold + ' Host Panel'} aria-keyshortcuts={spoken('I')} aria-disabled={narrow}
    title={narrow ? 'Make the window wider to expand this panel' : `${fold} Host Panel (${shown('I')})`} onclick={toggle}>
    <Icon name={open ? 'CollapseRight' : 'ExpandRight'}/><span class={{ sr: !open }}>{fold}</span>
  </button>
</aside>
