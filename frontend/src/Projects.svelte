<script lang="ts">
  import Icon from './Icon.svelte'
  import { projectSummary, projectTone, projectsByAttention, type Overview, type Project } from './desktop'

  // The projects of this account. Those that need attention come first.
  let { data, open, create, collapsed = false, toggle }: {
    data: Overview, open: (p: Project) => void, create: () => void, collapsed?: boolean, toggle?: () => void
  } = $props()
  const short = 5
  let all = $state(false)
  const projects = $derived(projectsByAttention(data.projects?.list ?? []))
  const issues = $derived(data.projects?.issues ?? [])
</script>

<section class={['panel', 'projects', { collapsed: collapsed && !!data.projects }]} aria-labelledby="projects-title">
  <div class="panel-heading">
    <h2 id="projects-title" data-section="projects">Projects</h2>
    {#if data.projects && !issues.length}<small class="value">{projects.length} total</small>{/if}
    {#if data.projects}<button class="text-button" onclick={create}><Icon name="Add" size={14}/>New Project</button>{/if}
    {#if toggle}
      <button type="button" class="section-toggle" aria-expanded={!collapsed} aria-controls="home-projects-body"
        aria-label={(collapsed ? 'Expand ' : 'Collapse ') + 'Projects'} title={(collapsed ? 'Expand ' : 'Collapse ') + 'Projects'} onclick={toggle}>
        <Icon name={collapsed ? 'Next' : 'Down'} size={14}/>
      </button>
    {/if}
  </div>
  {#if !data.projects}
    <div id="home-projects-body" class="empty"><strong>Projects unavailable</strong><p>{data.projectError || 'Scuro did not return this list.'}</p></div>
  {:else}
    <div id="home-projects-body" hidden={collapsed}>
      {#if issues.length}
        <div class="empty" role="note"><strong>Incomplete list</strong>{#each issues as text}<p>{text}</p>{/each}</div>
      {/if}
      {#if projects.length}
        <table class="quick">
          <thead><tr><th>Name</th><th>Check</th><th class="number">Members</th><th class="number">Routes</th><th>Details</th><th><span class="sr">Open</span></th></tr></thead>
          <tbody>
            {#each all ? projects : projects.slice(0, short) as p (p.ref)}
              <tr>
                <td><button class="name" data-focus={'projects ' + p.ref} onclick={() => open(p)}>{p.name}</button></td>
                <td><span class={'state ' + projectTone(p.status)}>{p.status}</span></td>
                <td class="number">{p.status === 'Invalid' ? '—' : p.members.length}</td>
                <td class="number">{p.status === 'Invalid' ? '—' : p.routes}</td>
                <td>{projectSummary(p)}</td>
                <td class="more"><Icon name="Next" size={14}/></td>
              </tr>
            {/each}
          </tbody>
        </table>
        {#if projects.length > short}
          <button class="text-button" onclick={() => all = !all}>{all ? 'Show Fewer Projects' : 'Show All ' + projects.length + ' Projects'}</button>
        {/if}
      {:else if !issues.length}
        <div class="empty"><strong>No projects for this account</strong><p>A project groups machines and lists the routes that are allowed between them.</p></div>
      {/if}
    </div>
  {/if}
</section>
