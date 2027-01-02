<script lang="ts">
  import { onMount, untrack } from 'svelte'
  import Icon from './Icon.svelte'
  import Notice from './Notice.svelte'
  import RemoteTag from './RemoteTag.svelte'
  import { forwardPorts, type Machine, type Operation, type Outcome, type Target } from './desktop'

  // A background forward from a port on the host to a port in a machine.
  let { machines, target, op, add, close }: {
    machines: Machine[], target: Target | null, op?: Operation, add: (m: Machine, port: number, local: number) => Promise<Outcome | undefined>, close: () => void,
  } = $props()
  const lowest = 1024 // the first port that an ordinary account can use
  const near = (port: number) => port < lowest ? port + 8000 : port
  let dialog: HTMLDialogElement
  let name = $state(untrack(() => machines[0]?.name ?? ''))
  let port = $state(untrack(() => forwardPorts(machines[0])[0]))
  let local = $state<number | null>(untrack(() => near(port)))
  let sent = $state(false) // the operation on screen started here
  const host = $derived(target?.kind === 'ssh' ? target.name : 'this host') // 127.0.0.1 is the one there
  const machine = $derived(machines.find(m => m.name === name))
  const ports = $derived(forwardPorts(machine))
  const busy = $derived(!!op && !op.outcome)
  const valid = $derived(!!machine && ports.includes(port) && Number.isInteger(local) && local! >= lowest && local! <= 65535)

  onMount(() => dialog.showModal())
  function choose(next: number) {
    port = next
    local = near(next)
  }
  async function save(event: SubmitEvent) {
    event.preventDefault()
    if (busy || !valid) return
    sent = true
    await add(machine!, port, local!)
  }
</script>

<dialog bind:this={dialog} aria-labelledby="add-forward" aria-busy={sent && busy} onclose={close}>
  <div class="dialog-title">
    <h2 id="add-forward">Add Forward</h2>
    <RemoteTag/>
    <button aria-label="Close" onclick={() => dialog.close()}><Icon name="Close"/></button>
  </div>
  <form onsubmit={save}>
    <div class="dialog-body">
      <label class="field">Machine
        <select bind:value={() => name, v => { name = v; choose(forwardPorts(machine)[0]) }} disabled={busy}>
          {#each machines as m (m.name)}<option value={m.name}>{m.label || m.name}</option>{/each}
        </select></label>
      <label class="field">Port in the Machine
        <select bind:value={() => port, choose} disabled={busy}>
          {#each ports as p}<option value={p}>{p}</option>{/each}
        </select></label>
      <label class="field">Port on This Host<input type="number" min={lowest} max="65535" step="1" required bind:value={local} readonly={busy}></label>
      <p>Programs on {host} reach the service at <code>127.0.0.1:{local ?? 'PORT'}</code>. The forward supports only HTTP. Each request needs a key, which Scuro saves in a file. A browser cannot send this key.</p>
      <p>The forward continues after you close Desktop. It ends when you stop it or sign out of {host}.</p>
    </div>
    <div class="actions sticky">
      {#if sent && op}<Notice {op} />{/if}
      <button class="primary" disabled={busy || !valid}>Add Forward</button>
      <button type="button" onclick={() => dialog.close()}>Cancel</button>
    </div>
  </form>
</dialog>
