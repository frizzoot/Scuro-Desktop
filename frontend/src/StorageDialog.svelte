<script lang="ts">
  import { onMount, tick } from 'svelte'
  import DetailDialog from './DetailDialog.svelte'
  import Icon from './Icon.svelte'
  import Notice from './Notice.svelte'
  import { bytes, desktop, diskState, imageState, memory, renewable, sentence, stateTone, storageName, translated, upgradeState, upgradeSteps, vaultState, type Deletion, type Disk, type Image, type Machine, type Operation, type Outcome, type Overview, type StorageKind, type Vault } from './desktop'
  import type { Trail } from './navigation'
  import type { Relations } from './relations'

  // One vault, disk or image. The hostname connects storage to a machine. A
  // machine names its image.
  let { vault, disk, image, trail, data, relations, op, remove, inspect, backupVault, rebuild }: {
    vault?: Vault, disk?: Disk, image?: Image, trail: Trail, data: Overview, relations: Relations, op?: Operation,
    remove: (kind: StorageKind, name: string, token: string) => Promise<Outcome | undefined>,
    inspect: (m: Machine) => void,
    backupVault?: () => void,
    rebuild?: (image: string) => void, // opens the review of a new build
  } = $props()
  let alive = true
  let review = $state<Deletion>()
  let button = $state<HTMLElement>()
  let reviewing = $state(false)
  let sent = $state(false) // the operation on screen started here
  const row = $derived((vault ?? disk ?? image)!)
  const kind = $derived(vault ? 'vault' : disk ? 'disk' : 'image')
  const title = $derived(vault ? 'Vault' : disk ? 'Disk' : 'Image')
  const status = $derived(vault ? vaultState(vault) : disk ? diskState(disk) : imageState(image!))
  const machines = $derived(data.machines?.filter(m => image ? m.image === image.name : m.name === row.name))
  const busy = $derived(!!op && !op.outcome)
  const old = $derived(image && data.upgrades?.items.find(u => u.component === 'images' && u.name === image.name && u.state === 'outdated'))
  const renew = $derived(image && !image.error && rebuild && renewable(data, image.name) ? () => rebuild(image.name) : undefined)

  onMount(() => () => { alive = false })
  function owner(uid: number | null) {
    if (uid == null || uid < 0) return 'Unknown'
    if (uid === data.target?.uid) return data.target.user
    return uid === 0 ? 'root' : 'UID ' + uid
  }
  async function preview() {
    reviewing = true
    sent = false
    review = undefined
    const next = await desktop().PreviewDelete(row.ref).catch(() => ({ error: 'Desktop could not read the review. Try again.' }) as Deletion)
    if (!alive) return
    review = next
    reviewing = false
  }
  function cancel() {
    review = undefined
    void tick().then(() => button?.focus())
  }
  async function confirm() {
    const token = review!.token
    review = undefined
    sent = true
    const outcome = await remove(kind, row.name, token)
    if (alive && outcome?.deletion) review = outcome.deletion
  }
</script>

{#snippet question(review: Deletion)}
  <div class="notice error removal" role="alertdialog" aria-label={'Delete ' + title} tabindex="-1" {@attach box => box.focus({ preventScroll: true })}>
    <strong>Delete the {storageName(kind, review.name)}?</strong>
    {#if vault}
      <p>Scuro deletes the vault ({memory(review.mib)}){review.sealed ? ' and its key' : ''}. You cannot undo this. Without a backup, the data cannot be recovered.</p>
      {#if review.use === 'yes'}
        <p><strong>{review.machine} uses this vault.</strong> The machine stays, but everything it saved in the vault is lost. Its next start makes a new, empty vault.</p>
      {:else if review.use === 'no'}
        <p>{review.machine} has the same hostname, but its policy has no vault.</p>
      {:else if review.machine}
        <p>{review.machine} has the same hostname. If its policy has a vault, its next start makes a new, empty one.</p>
      {/if}
    {:else if image}
      <p>Scuro deletes the image{review.bytes ? ` (${bytes(review.bytes)})` : ''} from this host. You cannot undo this. {review.imported ? 'To use it again, import the original disk.' : 'To use it again, build or install it.'}</p>
      {#if review.vaults?.length}
        <p><strong>{review.vaults.length > 1 ? 'These vaults' : 'This vault'} last started with the image: {review.vaults.join(', ')}.</strong> Vaults stay, but a sealed vault opens only with the build that it last started with.</p>
      {/if}
      {#if review.disks?.length}
        <p><strong>{review.disks.length > 1 ? 'These disks are copies' : 'This disk is a copy'} of the image: {review.disks.join(', ')}.</strong> Disks stay, but a machine cannot start from one without the image.</p>
      {/if}
      {#if review.unknown?.length}
        <p>Scuro could not read {review.unknown.join(', ')}, which can need this image too.</p>
      {/if}
    {:else}
      <p>Scuro deletes the disk ({bytes(review.bytes)}). You cannot undo this. All data on it is lost.</p>
      {#if review.machine}
        <p>{review.machine} has the same hostname. The machine stays. If it uses this disk, its next start copies the image again.</p>
      {/if}
    {/if}
    {#if !image && !review.machine}<p>This account has no machine with the hostname {review.name}.</p>{/if}
    <div class="actions">
      <button class="danger" disabled={busy} onclick={confirm}>Delete {title}</button>
      <button onclick={cancel}>Cancel</button>
    </div>
  </div>
{/snippet}

<DetailDialog {...trail} title={trail.frame.label} busy={reviewing || (sent && busy)}>
  <dl>
    <dt>State</dt><dd><span class={'state ' + stateTone(status)}>{status}</span></dd>
    {#if vault}
      <dt>Capacity</dt><dd>{memory(vault.mib)}</dd>
      <dt>Protection</dt><dd>{vault.mode === 'sealed' ? 'Encrypted. The key is sealed to the virtual TPM.' : vault.mode === 'plain' ? 'Not encrypted' : vault.mode || 'Unknown'}</dd>
    {:else if disk && !disk.unreadable}
      <dt>Size</dt><dd>{disk.bytes ? bytes(disk.bytes) : '—'}</dd>
      <dt>Image</dt><dd>{disk.image || '—'}</dd>
      <dt>Kept</dt><dd>{disk.ephemeral ? 'Until the machine stops' : 'Yes'}</dd>
      {#if disk.created}<dt>Created</dt><dd>{new Date(disk.created * 1000).toLocaleString()}</dd>{/if}
    {:else if image}
      <dt>Size</dt><dd>{image.stored_bytes ? bytes(image.stored_bytes) : '—'}</dd>
      <dt>Release</dt><dd>{image.release || '—'}</dd>
      <dt>Tier</dt><dd>{sentence(image.tier) || '—'}</dd>
      {#if image.programs}<dt>Programs</dt><dd>{translated(image.programs)}</dd>{/if}
      <dt>Signed By</dt><dd>{image.owner || '—'}</dd>
      {#if old}<dt>Scuro Versions</dt><dd><span class="state warning">{upgradeState.outdated}</span><small>{upgradeSteps(old, data.upgrades!.items, data.machines).join(' ')}</small></dd>{/if}
    {/if}
    {#if vault || disk}<dt>Owner</dt><dd>{disk?.unreadable ? 'Unknown' : owner((vault ?? disk)!.owner_uid)}</dd>{/if}
    <dt>{image ? 'Machines' : 'Machine'}</dt>
    <dd>
      {#each machines as m}
        {const machine = $derived(relations.machine(m.name))}
        <div class="user">
          {#if machine}
            <button class="text-button" data-focus={'machine ' + machine.name} onclick={() => inspect(machine)}>{machine.label || machine.name}</button>
            <small class="value">{sentence(machine.state)}</small>
          {:else}Unknown{/if}
        </div>
      {:else}{!machines ? 'Unknown' : image ? 'None use this image' : 'None with this hostname'}{/each}
    </dd>
  </dl>
  {#if vault?.error || image?.error}<div class="notice warning">{vault?.error || image?.error}</div>{/if}
  {#if row.keep}<p class="empty">Desktop cannot delete this {kind}. {row.keep}</p>{/if}
  {#if !row.keep || (sent && op) || backupVault || renew}
    <div class="actions sticky">
      {#if sent && op}<Notice {op} />{/if}
      {#if backupVault && !review?.token}<button data-focus="backup vault" disabled={busy || reviewing} onclick={backupVault}>Back Up Vault</button>{/if}
      {#if renew && !review?.token}<button data-focus="rebuild image" disabled={busy || reviewing} onclick={renew}>Review Rebuild</button>{/if}
      {#if review?.error}<div class="notice warning" role="alert">{review.error}</div>{/if}
      {#if review && !review.error}{@render question(review)}
      {:else if !row.keep}<button data-action="remove" bind:this={button} disabled={busy || reviewing} onclick={preview}><Icon name="Remove" size={16}/>{reviewing ? 'Reviewing…' : 'Delete ' + title}</button>{/if}
    </div>
  {/if}
</DetailDialog>
