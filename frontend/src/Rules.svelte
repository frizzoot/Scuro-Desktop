<script lang="ts">
  import { fullInternet, type Rules } from './desktop'
  // A machine report has no fields for the rows that are optional here.
  let { rules }: { rules: Partial<Rules> } = $props()
</script>

{#snippet list(rows: string[] | null | undefined, none: string)}
  {#each rows ?? [] as row}<div>{row}</div>{:else}{none}{/each}
{/snippet}
{#snippet optional(name: string, rows: string[] | null | undefined, note = '')}
  {#if rows?.length}<dt>{name}</dt><dd>{@render list(rows, '')}{#if note}<small>{note}</small>{/if}</dd>{/if}
{/snippet}

<dl>
  <dt>Internet</dt><dd>{#if rules.full_internet}<strong>{fullInternet}</strong>{/if}{@render list(rules.egress, 'No access')}</dd>
  <dt>Routes</dt><dd>{@render list(rules.routes, 'None')}</dd>
  <dt>Accepts</dt><dd>{@render list(rules.listen, 'No connections')}</dd>
  <dt>Host Commands</dt><dd>{rules.host_exec ? 'Allowed' : 'Not allowed'}</dd>
  {@render optional('Local Ports', rules.local_ports)}
  {@render optional('Credentials', rules.credentials, 'The names are not shown here')}
  {@render optional('Limits', rules.limits)}
  {@render optional('Required', rules.required, 'The machine does not start without these protections')}
  {@render optional('Turned Off', rules.turned_off, 'Insecure')}
  {@render optional('Not Explained', rules.unlisted, 'Desktop does not know these fields. Review them in the policy file.')}
</dl>
