<script lang="ts">
  import { bytes, memory, type Removal } from './desktop'
  let { review, save, busy, confirm, cancel }: { review: Removal, save?: () => void, busy: boolean, confirm: () => void, cancel: () => void } = $props()
  const unread = (part: string) => review.unknown?.includes(part)
  const kept = $derived(review.vault_mib || review.disk_bytes || unread('vaults') || unread('disks'))
</script>

{#snippet row(name: string, rows: string[], part: string)}
  <dt>{name}</dt>
  <dd>{#each rows as text}<div>{text}</div>{/each}
    {#if unread(part)}{rows.length ? 'There can be more. ' : ''}Unknown. Scuro could not read this.{:else if !rows.length}None{/if}</dd>
{/snippet}

<div class="notice error removal" role="alertdialog" aria-label={'Remove ' + review.label} tabindex="-1" {@attach box => box.focus({ preventScroll: true })}>
  <strong>Remove {review.label}?</strong>
  <p>Scuro removes the saved machine and its policy. You cannot undo this. The vault and the disk are not deleted.</p>
  <dl>
    {@render row('Leaves Projects', review.projects ?? [], 'projects')}
    {@render row('Vault That Stays', review.vault_mib ? [memory(review.vault_mib)] : [], 'vaults')}
    {@render row('Disk That Stays', review.disk_bytes ? [bytes(review.disk_bytes)] : [], 'disks')}
    {@render row('Rules That Stay', review.rules ?? [], 'network')}
  </dl>
  {#each review.issues ?? [] as text}<p>{text}</p>{/each}
  {#if review.rules?.length}
    <p>A new machine with the hostname {review.name} would be reached by these rules.</p>
  {/if}
  {#if kept}
    <p>To use the storage again, you need this policy. Save it before you continue.</p>
  {/if}
  <div class="actions">
    {#if save && kept}<button onclick={save}>Save Policy</button>{/if}
    <button class="danger" disabled={busy} onclick={confirm}>Remove Machine</button>
    <button onclick={cancel}>Cancel</button>
  </div>
</div>
