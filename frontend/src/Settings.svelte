<script lang="ts">
  import { tick, untrack } from 'svelte'
  import CopyText from './CopyText.svelte'
  import Icon from './Icon.svelte'
  import { applyPreset, defaultPreferences, detectPreset, homeSectionLabels, moveHomeSection, normalizeHomeOrder, samePreferences, withFlag, type HideableHomeSection, type HomeSection, type NamedPreset, type Preferences } from './preferences'
  import { desktop, hostName, tabs, type About, type Overview } from './desktop'
  import { mac, shown } from './keys'

  let { settings = $bindable(), saved, data, pending, chooseHost, initial = '', turned }: {
    settings: Preferences, saved: boolean, data?: Overview, pending: boolean, chooseHost: () => void,
    initial?: string, turned?: (tab: string) => void,
  } = $props()
  const sections = tabs.Settings
  const pick = (name: string) => sections.includes(name) ? name : sections[0]
  let active = $state(untrack(() => pick(initial)))
  $effect(() => { active = pick(initial) })
  function selectTab(next: string) {
    active = next
    turned?.(next)
  }
  let about = $state<About>()
  let asking = $state(false)
  let button = $state<HTMLElement>()
  // The open screen is saved with the settings, but it is not one of them.
  const reset = $derived({ ...defaultPreferences(), page: settings.page, tab: settings.tab })
  const changed = $derived(!samePreferences(settings, reset))
  const preset = $derived(detectPreset(settings))
  const order = $derived(normalizeHomeOrder(settings.homeOrder))
  function setHidden(id: HideableHomeSection, hide: boolean) {
    settings.hidden = withFlag(settings.hidden, id, hide)
  }
  function move(id: HomeSection, delta: -1 | 1) {
    settings.homeOrder = moveHomeSection(order, id, delta)
  }
  function choosePreset(value: string) {
    if (value === 'overview' || value === 'focus' || value === 'compact') {
      settings = applyPreset(settings, value as NamedPreset)
    }
  }
  function answer(yes: boolean) {
    if (yes) settings = reset
    asking = false
    void tick().then(() => button?.focus())
  }
  Promise.resolve().then(() => desktop().About()).then(a => about = a, () => { /* The rows say so. */ })
</script>

<div class="title">
  <h1>Settings</h1>
</div>
<div class="tabs">
  {#each sections as item}
    <button aria-pressed={active === item} onclick={() => selectTab(item)}>{item}</button>
  {/each}
</div>
<div class="settings-section">
  {#if active === 'Display'}
    <section class="panel preferences">
      <div class="panel-heading"><h2>Display</h2></div>
      <label>Theme<select bind:value={settings.theme} onchange={() => { if (settings.theme === 'dark' || settings.theme === 'soft') settings.night = settings.theme }}>
        <option value="system">Use System Theme</option><option value="dark">Dark</option><option value="soft">Soft Dark</option><option value="light">Light</option>
      </select></label>
      <label>Table Spacing<select bind:value={settings.compact}><option value={false}>Standard</option><option value={true}>Compact</option></select></label>
      <label>Sidebar<select bind:value={settings.sidebar}><option value={true}>Icons and Labels</option><option value={false}>Icons Only</option></select></label>
      <label>Host Panel<select bind:value={settings.hostPanel}><option value={true}>Icons and Labels</option><option value={false}>Icons Only</option></select></label>
      <label>Background<select bind:value={settings.glass}><option value={true}>Glass</option><option value={false}>Solid</option></select></label>
      <label>Animations<select bind:value={settings.motion}><option value={true}>Follow System</option><option value={false}>Off</option></select></label>
      <label>Machines on Home<select bind:value={settings.homeRows}>
        {#each [3, 5, 10] as count}<option value={count}>{count}</option>{/each}
      </select></label>
      <label>Refresh on Return<select bind:value={settings.readOnReturn}><option value={false}>Off</option><option value={true}>On</option></select></label>
      {#if asking}
        <div class="notice" role="alertdialog" aria-label="Reset Display Settings" tabindex="-1" {@attach box => box.focus()}>
          <strong>Reset the display settings?</strong>
          <p>They return to their defaults. Your host and your machines do not change.</p>
          <div class="actions">
            <button class="primary" onclick={() => answer(true)}>Reset</button>
            <button onclick={() => answer(false)}>Cancel</button>
          </div>
        </div>
      {/if}
      <div class="actions">
        <small role="status">{saved ? 'Display settings are saved on this device.' : 'Local storage is unavailable. Changes apply until you close the window.'}</small>
        {#if !asking}<button bind:this={button} aria-disabled={!changed} onclick={() => asking = changed}><Icon name="Restart" size={16}/>Reset Display Settings</button>{/if}
      </div>
    </section>
  {:else if active === 'Home Panels'}
    <section class="panel preferences">
      <div class="panel-heading"><h2>Home Panels</h2></div>
      <label>Layout Preset<select value={preset} onchange={e => choosePreset(e.currentTarget.value)}>
        <option value="overview">Overview</option>
        <option value="focus">Focus</option>
        <option value="compact">Compact</option>
        {#if preset === 'custom'}<option value="custom">Custom</option>{/if}
      </select></label>
      <div class="panel-order" role="list" aria-label="Home panel order">
        {#each order as id, i (id)}
          <div class="panel-order-row" role="listitem">
            <span class="panel-order-name">{homeSectionLabels[id]}</span>
            {#if id === 'machines'}
              <span class="panel-order-fixed">Always shown</span>
            {:else}
              <label class="panel-order-show">
                <input type="checkbox" aria-label={'Show ' + homeSectionLabels[id]} checked={!settings.hidden[id]} onchange={e => setHidden(id, !e.currentTarget.checked)}>
                <span>Show</span>
              </label>
            {/if}
            <div class="panel-order-move">
              <button type="button" class="section-toggle" disabled={i === 0} aria-label={'Move ' + homeSectionLabels[id] + ' up'} title={'Move ' + homeSectionLabels[id] + ' up'} onclick={() => move(id, -1)}><Icon name="Ascending" size={14}/></button>
              <button type="button" class="section-toggle" disabled={i === order.length - 1} aria-label={'Move ' + homeSectionLabels[id] + ' down'} title={'Move ' + homeSectionLabels[id] + ' down'} onclick={() => move(id, 1)}><Icon name="Down" size={14}/></button>
            </div>
          </div>
        {/each}
      </div>
      <p class="hint">Machines stays on Home and can be collapsed from its heading.</p>
    </section>
  {:else if active === 'Host'}
    <section class="panel">
      <div class="panel-heading">
        <h2>Host</h2>
        <button class="text-button" disabled={pending} onclick={chooseHost}>Change Host</button>
      </div>
      <dl>
        <dt>{data?.target?.kind === 'wsl' ? 'Distribution' : data?.target?.kind === 'ssh' ? 'Remote Host' : 'Location'}</dt><dd>{data?.target ? hostName(data.target) : 'Not selected'}</dd>
        {#if data?.target?.kind === 'ssh'}
          <dt>Address</dt><dd>{data.target.address}{data.target.port === 22 ? '' : ' port ' + data.target.port}</dd>
          <dt>Host Key</dt><dd><CopyText text={data.target.fingerprint} what="Fingerprint" /></dd>
        {/if}
        <dt>Linux Account</dt><dd>{data?.target ? data.target.user + ' (UID ' + data.target.uid + ')' : 'Not verified'}</dd>
        {#if data?.inventory?.host}<dt>Hostname</dt><dd>{data.inventory.host}</dd>{/if}
        {#if data?.doctor?.kernel}<dt>Kernel</dt><dd>{data.doctor.kernel}</dd>{/if}
        <dt>Scuro Version</dt><dd>{data?.version || 'Unavailable'}</dd>
      </dl>
    </section>
  {:else if active === 'Shortcuts'}
    <section class="panel">
      <div class="panel-heading"><h2>Keyboard Shortcuts</h2></div>
      <dl>
        <dt>1 – 7</dt><dd>Open a screen in the sidebar</dd>
        <dt>/</dt><dd>Focus the search field</dd>
        <dt>{shown('K')}</dt><dd>Find a machine, project, route, screen or action</dd>
        <dt>{shown('B')}</dt><dd>Collapse or expand the sidebar</dd>
        <dt>{shown('I')}</dt><dd>Collapse or expand the host panel</dd>
        <dt>{shown('N')}</dt><dd>Create a machine</dd>
        <dt>{shown('R')}, F5</dt><dd>Read the host again</dd>
        {#if mac}<dt>{shown(',')}</dt><dd>Open Settings</dd>{/if}
        <dt>Esc</dt><dd>Go back or close a dialog</dd>
      </dl>
    </section>
  {:else}
    <section class="panel">
      <div class="panel-heading"><h2>About</h2></div>
      <dl>
        <dt>Desktop Version</dt><dd>{about?.version || 'Unavailable'}</dd>
        <dt>Revision</dt><dd>{about?.revision || 'Unavailable'}</dd>
        <dt>License</dt><dd>Apache License 2.0</dd>
      </dl>
    </section>
  {/if}
</div>
