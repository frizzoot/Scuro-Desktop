<script lang="ts">
  import { tick } from 'svelte'
  import Icon from './Icon.svelte'
  import { defaultPreferences, samePreferences, withFlag, type HideableHomeSection, type Preferences } from './preferences'
  import { desktop, type About, type Overview } from './desktop'

  let { settings = $bindable(), saved, data, pending, chooseHost }: {
    settings: Preferences, saved: boolean, data?: Overview, pending: boolean, chooseHost: () => void
  } = $props()
  let about = $state<About>()
  let asking = $state(false)
  let button = $state<HTMLElement>()
  // The open screen is saved with the settings, but it is not one of them.
  const reset = $derived({ ...defaultPreferences(), page: settings.page, tab: settings.tab })
  const changed = $derived(!samePreferences(settings, reset))
  function setHidden(id: HideableHomeSection, hide: boolean) {
    settings.hidden = withFlag(settings.hidden, id, hide)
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
<div class="settings-grid">
  <div class="stack">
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
    <section class="panel preferences">
      <div class="panel-heading"><h2>Home Panels</h2></div>
      <label>Show Projects<input type="checkbox" checked={!settings.hidden.projects} onchange={e => setHidden('projects', !e.currentTarget.checked)}></label>
      <label>Show Connections<input type="checkbox" checked={!settings.hidden.routes} onchange={e => setHidden('routes', !e.currentTarget.checked)}></label>
      <label>Show Network Activity<input type="checkbox" checked={!settings.hidden.activity} onchange={e => setHidden('activity', !e.currentTarget.checked)}></label>
      <p class="hint">Machines stays on Home and can be collapsed from its heading.</p>
    </section>
    <section class="panel">
      <div class="panel-heading"><h2>About</h2></div>
      <dl>
        <dt>Desktop Version</dt><dd>{about?.version || 'Unavailable'}</dd>
        <dt>Revision</dt><dd>{about?.revision || 'Unavailable'}</dd>
        <dt>License</dt><dd>Apache License 2.0</dd>
      </dl>
    </section>
  </div>
  <div class="stack">
    <section class="panel">
      <div class="panel-heading">
        <h2>Host</h2>
        {#if data?.selectable}<button class="text-button" disabled={pending} onclick={chooseHost}>Change Host</button>{/if}
      </div>
      <dl>
        {#if data?.selectable}<dt>Distribution</dt><dd>{data.target?.distribution ?? 'Not selected'}</dd>{/if}
        <dt>Linux Account</dt><dd>{data?.target ? data.target.user + ' (UID ' + data.target.uid + ')' : 'Not verified'}</dd>
        {#if data?.inventory?.host}<dt>Hostname</dt><dd>{data.inventory.host}</dd>{/if}
        {#if data?.doctor?.kernel}<dt>Kernel</dt><dd>{data.doctor.kernel}</dd>{/if}
        <dt>Scuro Version</dt><dd>{data?.version || 'Unavailable'}</dd>
      </dl>
    </section>
    <section class="panel">
      <div class="panel-heading"><h2>Keyboard Shortcuts</h2></div>
      <dl>
        <dt>1 – 7</dt><dd>Open a screen in the sidebar</dd>
        <dt>/</dt><dd>Focus the search field</dd>
        <dt>Ctrl + K</dt><dd>Find a machine, project, route, screen or action</dd>
        <dt>Ctrl + B</dt><dd>Collapse or expand the sidebar</dd>
        <dt>Ctrl + I</dt><dd>Collapse or expand the host panel</dd>
        <dt>Ctrl + N</dt><dd>Create a machine</dd>
        <dt>Ctrl + R, F5</dt><dd>Read the host again</dd>
        <dt>Esc</dt><dd>Go back or close a dialog</dd>
      </dl>
    </section>
  </div>
</div>
