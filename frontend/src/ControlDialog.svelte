<script lang="ts">
  import { onMount } from 'svelte'
  import Icon from './Icon.svelte'
  import type { ControlAction, Controls } from './desktop'

  // The question before a change to all machines of this account.
  let { action, controls, busy, confirm, close }: {
    action: ControlAction, controls: Controls, busy: boolean, confirm: () => void, close: () => void,
  } = $props()
  const questions: Record<ControlAction, { title: string, label: string, text: string[] }> = {
    block: { title: 'Block the networking of all your machines?', label: 'Block Networking', text: [
      'All their connections close, also SSH, forwards and the ones to other machines. New ones are refused until you restore networking.',
      'The machines keep running, and management from this host stays available.'] },
    restore: { title: 'Restore the networking of all your machines?', label: 'Restore Networking', text: [
      'Their policies still decide which connections are allowed. Every other hold stays.'] },
    pause: { title: 'Pause all your machines?', label: 'Pause All', text: [
      'All their connections close, and networking stays blocked until they resume. No machine can start until then.',
      'They keep their memory, disks and graphics cards, and the memory stays in use. This is not a backup or a snapshot.'] },
    resume: { title: 'Resume your machines?', label: 'Resume All', text: [
      'The machines that ran before the pause continue. Machines that were paused before stay paused, and nothing is restarted.',
      'If you also blocked networking, it stays blocked.'] },
  }
  const q = $derived(questions[action])
  const live = $derived(controls.list?.length ?? 0)
  let dialog: HTMLDialogElement
  let safe: HTMLButtonElement
  onMount(() => {
    dialog.showModal()
    safe.focus()
  })
</script>

<dialog bind:this={dialog} role="alertdialog" aria-labelledby="control-title" aria-describedby="control-text" onclose={close}>
  <div class="dialog-title">
    <h2 id="control-title">{q.title}</h2>
    <button aria-label="Close" onclick={() => dialog.close()}><Icon name="Close"/></button>
  </div>
  <div class="dialog-body">
    <div id="control-text">
      {#each q.text as text}<p>{text}</p>{/each}
      {#if action === 'pause' && controls.list?.some(m => m.state === 'running' && m.gpu)}<p>Work that a graphics card already has can continue.</p>{/if}
      <p>{#if controls.problem && !live}This is for all machines of this account that run or are paused, and for each one that starts later. Scuro could not list them now.
      {:else}This is for {live === 1 ? 'the 1 machine' : `the ${live} machines`} of this account that {live === 1 ? 'runs or is' : 'run or are'} paused, and for each one that starts later.{/if}</p>
    </div>
    <div class="actions">
      <button class="primary" disabled={busy} onclick={() => { dialog.close(); confirm() }}>{q.label}</button>
      <button bind:this={safe} onclick={() => dialog.close()}>Cancel</button>
    </div>
  </div>
</dialog>
