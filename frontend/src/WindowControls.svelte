<script lang="ts">
  import { onMount } from 'svelte'

  // These calls go to the window manager through Wails, independently of Scuro.
  interface WindowRuntime {
    Environment(): Promise<{ platform: string }>
    WindowIsMaximised(): Promise<boolean>
    WindowToggleMaximise(): void
    WindowMinimise(): void
    Quit(): void
  }
  const runtime = (window as Window & { runtime?: WindowRuntime }).runtime
  let windows = $state(false)
  let maximized = $state(false)
  let label = $derived(maximized ? 'Restore' : 'Maximize')

  onMount(() => {
    if (!runtime) return
    let closed = false
    let timer: number
    async function readState() {
      maximized = await runtime!.WindowIsMaximised()
    }
    function resize() {
      clearTimeout(timer)
      timer = window.setTimeout(readState, 80)
    }
    function doubleClick(event: MouseEvent) {
      if (event.target instanceof Element && event.target.closest('header') && !event.target.closest('.tools, .caption, button')) {
        runtime!.WindowToggleMaximise()
      }
    }
    runtime.Environment().then(({ platform }) => {
      if (closed || platform !== 'windows') return
      windows = true
      void readState()
      window.addEventListener('resize', resize)
      window.addEventListener('dblclick', doubleClick)
    })
    return () => {
      closed = true
      clearTimeout(timer)
      window.removeEventListener('resize', resize)
      window.removeEventListener('dblclick', doubleClick)
    }
  })
</script>

{#if windows && runtime}
  <div class="caption">
    <button aria-label="Minimize" title="Minimize" onclick={() => runtime.WindowMinimise()}>
      <svg viewBox="0 0 16 16" aria-hidden="true"><path d="M2 8.5h12"/></svg>
    </button>
    <button aria-label={label} title={label} onclick={() => runtime.WindowToggleMaximise()}>
      <svg viewBox="0 0 16 16" aria-hidden="true">
        {#if maximized}
          <path d="M2.5 5.5h8v8h-8z M5.5 5V2.5h8v8H11"/>
        {:else}
          <path d="M2.5 2.5h11v11h-11z"/>
        {/if}
      </svg>
    </button>
    <button aria-label="Close" title="Close" class="close" onclick={() => runtime.Quit()}>
      <svg viewBox="0 0 16 16" aria-hidden="true"><path d="m2.5 2.5 11 11m0-11-11 11"/></svg>
    </button>
  </div>
{/if}
