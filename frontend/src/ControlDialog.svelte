<script lang="ts">
  import { onMount } from 'svelte'
  import Icon from './Icon.svelte'
  import RemoteTag from './RemoteTag.svelte'
  import type { ControlAction, Controls } from './desktop'

  // The question before a change to all machines of this account.
  let { action, controls, busy, confirm, close }: {
    action: ControlAction, controls: Controls, busy: boolean, confirm: () => void, close: () => void,
  } = $props()
  const questions: Record<ControlAction, { title: string, label: string, text: string[] }> = {
    block: { title: 'Block the network of all your machines?', label: 'Block Networking', text: [
      'All connections of the machines close, including SSH, port forwards and connections to other machines. New connections are refused until you restore the network.',
      'The machines keep running. They can still be inspected and stopped from this host.'] },
    restore: { title: 'Restore the network of all your machines?', label: 'Restore Networking', text: [
      'The machines can then open all connections that their policies allow.'] },
    pause: { title: 'Pause all your machines?', label: 'Pause All', text: [
      'All connections of the machines close, and their network stays blocked until they resume. No machine can start until then.',
      'The machines keep their memory, disks and GPUs, so their memory stays in use on the host. A pause is not a backup or a snapshot.'] },
    resume: { title: 'Resume your machines?', label: 'Resume All', text: [
      'The machines that ran before this pause continue without a restart. Machines that were already paused stay paused.'] },
  }
  const q = $derived(questions[action])
  // Other holds do not end with this one.
  const stays = $derived(action === 'restore' ? [
    (controls.machines || controls.host_machines) && 'The network stays blocked while the machines are paused.',
    controls.host_network && 'Root also blocked the network of all machines on this host. That block stays active.',
  ] : action === 'resume' ? [
    controls.network && 'You also blocked the network. That block stays active.',
    controls.host_network && 'Root blocked the network of all machines on this host. That block stays active.',
    controls.host_machines && 'Root also paused all machines on this host. That pause stays active.',
  ] : [])
  // A picture of the last read. The change is for all machines, also new ones.
  const names = $derived((controls.list ?? []).map(m => m.name))
  const live = $derived(names.length)
  const some = $derived(live > 6 ? names.slice(0, 5).join(', ') + ' and ' + (live - 5) + ' more' : names.join(', '))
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
    <RemoteTag/>
    <button aria-label="Close" onclick={() => dialog.close()}><Icon name="Close"/></button>
  </div>
  <div class="dialog-body">
    <div id="control-text">
      {#each q.text as text}<p>{text}</p>{/each}
      {#each stays.filter(Boolean) as text}<p>{text}</p>{/each}
      {#if action === 'pause' && controls.list?.some(m => m.state === 'running' && m.gpu)}<p>A GPU can finish work that it has already received.</p>{/if}
      <p>{#if controls.problem && !live}This applies to all running and paused machines of this account, and to each machine that starts later. Scuro could not list the machines now.
      {:else if controls.problem}This applies to all running and paused machines of this account, and to each machine that starts later.
      {:else}This is for {live === 1 ? 'the 1 machine' : `the ${live} machines`} of this account that {live === 1 ? 'runs or is' : 'run or are'} paused, and for each one that starts later.{/if}</p>
      {#if live}<p>{controls.problem ? 'Scuro could not list every machine. The known ones are' : 'At the last read, these were'} <b>{some}</b>.</p>{/if}
    </div>
    <div class="actions">
      <button class="primary" data-action={action === 'block' || action === 'pause' ? 'pause' : 'resume'} disabled={busy} onclick={() => { dialog.close(); confirm() }}>{q.label}</button>
      <button bind:this={safe} onclick={() => dialog.close()}>Cancel</button>
    </div>
  </div>
</dialog>
