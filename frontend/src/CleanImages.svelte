<script lang="ts">
  import { onMount, untrack } from 'svelte'
  import Icon from './Icon.svelte'
  import RemoteTag from './RemoteTag.svelte'
  import { results } from './activity'
  import { bytes, desktop, type Deletion, type Image, type Outcome } from './desktop'

  // Deletes the images that no machine can start from, one after the other.
  // Each one has its own review, its own request and its own result.
  let { images, epoch, busy, remove, finished, close }: {
    images: Image[], epoch: number, busy: boolean, remove: (name: string, token: string) => Promise<Outcome | undefined>, finished: (epoch: number) => void, close: () => void,
  } = $props()
  interface Row { image: Image, review?: Deletion, outcome?: Pick<Outcome, 'status' | 'message'> }
  const list = untrack(() => images)
  const mine = untrack(() => epoch) // the host of these images
  let rows = $state<Row[]>(list.map(image => ({ image })))
  let step = $state<'reading' | 'review' | 'deleting' | 'done'>('reading')
  let dialog: HTMLDialogElement
  let alive = true
  const open = () => alive && dialog.open // the close event comes a moment later
  const ready = $derived(rows.filter(r => r.review?.token))
  const total = $derived(ready.reduce((sum, r) => sum + r.review!.bytes, 0))
  const count = (n: number) => n === 1 ? '1 Image' : n + ' Images'

  const preview = (image: Image) => desktop().PreviewDelete(image.ref).catch(() => ({ error: 'Desktop could not read the review.', token: '' }) as Deletion)
  onMount(() => {
    dialog.showModal()
    void read()
    return () => { alive = false }
  })
  async function read() {
    for (const row of rows) {
      const review = await preview(row.image)
      if (!alive) return
      row.review = review
    }
    step = 'review'
  }
  // Go keeps one review at a time, so each image is reviewed again first. It is
  // deleted only if that review is still the one on screen.
  async function confirm() {
    step = 'deleting'
    for (const row of ready) {
      const now = await preview(row.image)
      if (!open()) break
      if (now.error) row.outcome = { status: 'rejected', message: now.error }
      else if (now.token !== row.review!.token) row.outcome = { status: 'changed', message: 'What needs the image changed since the review, so it was not deleted.' }
      else row.outcome = await remove(row.image.name, now.token) ?? { status: 'rejected', message: 'Another change runs, so nothing was sent.' }
      if (!open()) break
    }
    step = 'done'
    finished(mine)
  }
</script>

<dialog class="wide" bind:this={dialog} aria-labelledby="clean-title" aria-busy={step === 'reading' || step === 'deleting'} onclose={close}>
  <div class="dialog-title">
    <h2 id="clean-title">Delete Unusable Images</h2>
    <RemoteTag/>
    <button aria-label="Close" onclick={() => dialog.close()}><Icon name="Close"/></button>
  </div>
  <p class="empty">No machine can start from these images. Scuro deletes them one after the other. You cannot undo this. To use an image again, build or install it, or import the original disk.</p>
  <div class="related"><table>
    <thead class="sr"><tr><th>Image</th><th>Size</th><th>Result</th></tr></thead>
    <tbody>
      {#each rows as { image, review, outcome } (image.ref)}
        <tr>
          <td><strong>{image.name}</strong>
            <small>{image.error}</small>
            {#if review?.vaults?.length}<small>Vaults that last started with it: {review.vaults.join(', ')}. A sealed vault opens only with this build.</small>{/if}
            {#if review?.disks?.length}<small>Disks that are copies of it: {review.disks.join(', ')}. They cannot start without it.</small>{/if}
            {#if review?.unknown?.length}<small class="warning">Scuro could not read {review.unknown.join(', ')}, which can need this image.</small>{/if}
            {#if review?.error}<small class="warning">This image stays. {review.error}</small>{/if}
            {#if outcome && outcome.status !== 'done'}<small class="warning">{outcome.message}</small>{/if}
          </td>
          <td>{image.stored_bytes ? bytes(image.stored_bytes) : '—'}</td>
          <td>{#if outcome}<span class={'state ' + results[outcome.status].tone}>{outcome.status === 'done' ? 'Deleted' : results[outcome.status].label}</span>
            {:else if review?.error}<span class="state">Stays</span>
            {:else if !review}<span class="state">Reading</span>
            {:else if step === 'deleting'}<span class="state">Waiting</span>{/if}</td>
        </tr>
      {/each}
    </tbody>
  </table></div>
  <div class="actions sticky">
    <small class="value" role="status">{step === 'reading' ? 'Reading what needs the images…' : step === 'deleting' ? 'Deleting… If you close this, the rest of the images stay.' : step === 'done' ? rows.filter(r => r.outcome?.status === 'done').length + ' of ' + rows.length + ' deleted' : ready.length + ' of ' + rows.length + ' can be deleted' + (total ? ', ' + bytes(total) : '')}</small>
    {#if step !== 'done'}<button class="danger" disabled={busy || step !== 'review' || !ready.length} onclick={confirm}>Delete {count(ready.length || rows.length)}</button>{/if}
    <button onclick={() => dialog.close()}>{step === 'done' ? 'Close' : 'Cancel'}</button>
  </div>
</dialog>
