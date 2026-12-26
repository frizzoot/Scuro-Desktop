<script lang="ts">
  import { untrack } from 'svelte'
  import { byAttention, endName, projectSummary, projectTone, projectsByAttention, routeKey, stateTone, type Machine, type Project, type Route } from './desktop'
  import type { Related, Relations } from './relations'

  // The projects and connections of one machine, from the read on screen.
  let { m, relations, view, openProject, openRoute }: {
    m: Machine, relations: Relations, view: Record<string, boolean>, // kept for a return to this machine
    openProject: (p: Project) => void, openRoute: (r: Route) => void,
  } = $props()
  const short = 3
  const projects = $derived(relations.projects(m))
  const routes = $derived(relations.routes(m))
  const kept = untrack(() => view)
  let all = $state({ projects: !!kept.projects, routes: !!kept.routes })
  type Section = keyof typeof all
  const peer = (r: Route) => r.from === r.to ? 'To itself' : r.from === m.name ? 'To ' + endName(r.to) : 'From ' + endName(r.from)
  function more(key: Section) {
    all[key] = kept[key] = !all[key]
  }
</script>

{#snippet head(key: Section, title: string, list: Related<unknown>)}
  <summary data-section={key}>{title} <small class="value">{!list.rows ? 'Unavailable' : list.problem ? 'Incomplete list' : list.rows.length}</small></summary>
{/snippet}
{#snippet foot(key: Section, title: string, list: Related<unknown>, none: string)}
  {#if (list.rows?.length ?? 0) > short}
    <button class="text-button" onclick={() => more(key)}>{all[key] ? 'Show Fewer ' + title : 'Show All ' + list.rows!.length + ' ' + title}</button>
  {/if}
  {#if list.problem}<p class="empty">{list.problem}</p>
  {:else if !list.rows?.length}<p class="empty">{none}</p>{/if}
{/snippet}

<details class="related" open={!kept.closedProjects} ontoggle={e => kept.closedProjects = !e.currentTarget.open}>
  {@render head('projects', 'Projects', projects)}
  {#if projects.rows?.length}
    <table>
      <thead class="sr"><tr><th>Project</th><th>Check</th></tr></thead>
      <tbody>
        {#each projectsByAttention(projects.rows).slice(0, all.projects ? undefined : short) as p (p.ref)}
          <tr>
            <td><button class="name" data-focus={'projects ' + p.ref} onclick={() => openProject(p)}>{p.name}</button><small>{projectSummary(p)}</small></td>
            <td><span class={'state ' + projectTone(p.status)}>{p.status}</span></td>
          </tr>
        {/each}
      </tbody>
    </table>
  {/if}
  {@render foot('projects', 'Projects', projects, 'No project of this account has this machine.')}
</details>
<details class="related" open={!kept.closedRoutes} ontoggle={e => kept.closedRoutes = !e.currentTarget.open}>
  {@render head('routes', 'Connections', routes)}
  {#if routes.rows?.length}
    <table>
      <thead class="sr"><tr><th>Connection</th><th>Port</th><th>Status</th></tr></thead>
      <tbody>
        {#each byAttention(routes.rows).slice(0, all.routes ? undefined : short) as r}
          <tr>
            <td><button class="name" data-focus={'routes ' + routeKey(r)} onclick={() => openRoute(r)}>{peer(r)}<span class="sr">{' on port ' + r.port}</span></button>{#if r.note}<small>{r.note}</small>{/if}</td>
            <td>Port {r.port}</td>
            <td><span class={'state ' + stateTone(r.status)}>{r.status || 'Unknown'}</span></td>
          </tr>
        {/each}
      </tbody>
    </table>
  {/if}
  {@render foot('routes', 'Connections', routes, 'No route of this host uses this machine.')}
  {#if routes.rows?.length}<p class="empty">Scuro has not tested these connections.</p>{/if}
</details>
