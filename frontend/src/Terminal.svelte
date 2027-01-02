<script lang="ts">
  import { onMount, tick } from 'svelte'
  import Icon from './Icon.svelte'
  import { fromClipboard, toClipboard } from './desktop'
  import { asksFirst, joined, keyOf, pasteLimit, pieces, systemOf } from './terminal'
  import type { LiveTerminal } from './liveTerminal.svelte'

  // The terminal in Live View. While it is active, all keys go to the machine. Ctrl+]
  // gives them back, and the mouse does too.
  let { terminal, name, ask, close }: {
    terminal: LiveTerminal, name: string,
    ask: (text: string, paste: () => void) => void, // the question for more than one line
    close: () => void,
  } = $props()
  const system = systemOf(navigator.userAgent)
  const row = 17 // the height of a line, as in the style sheet
  let screen: HTMLElement
  let area = $state<HTMLElement>()
  let sample: HTMLElement
  let input: HTMLTextAreaElement
  let use = $state<HTMLButtonElement>()
  let cell = $state(0)
  let focused = $state(false)
  const active = $derived(focused && terminal.runs)
  const title = $derived(terminal.ssh ? 'SSH' : 'Shell')
  // A login can take some time before its first text.
  const waits = $derived(terminal.runs && !terminal.started)

  // The size of the terminal follows its place. The font can come later.
  onMount(() => {
    let timer = 0
    const measure = () => {
      cell = sample.getBoundingClientRect().width / 50
      const box = screen.getBoundingClientRect()
      const cols = Math.floor((box.width - 24) / cell), rows = Math.floor((box.height - 8) / row)
      if (cols > 1 && rows > 1) terminal.resize(Math.min(500, cols), Math.min(200, rows))
    }
    const sizes = new ResizeObserver(() => {
      clearTimeout(timer)
      timer = window.setTimeout(measure, terminal.cols ? 60 : 0)
    })
    sizes.observe(screen)
    sizes.observe(sample)
    type()
    return () => {
      clearTimeout(timer)
      sizes.disconnect()
    }
  })

  // The machine gets the keys. The caller can be a question that closes.
  export function type() { input.focus({ preventScroll: true }) }

  // Pressed twice, the key goes to the machine.
  let left = 0
  function leave() {
    left = Date.now()
    input.blur()
    void tick().then(() => use?.focus({ preventScroll: true }))
  }
  function again(event: KeyboardEvent) {
    if (keyOf(event, system, false) !== 'leave') return
    event.preventDefault()
    if (Date.now() - left < 1000) terminal.send({ key: ']', ctrl: true })
    type()
  }

  const chosen = () => {
    const range = getSelection()?.rangeCount ? getSelection()!.getRangeAt(0) : undefined
    return range && !range.collapsed && area?.contains(range.commonAncestorContainer) ? range : undefined
  }
  function copied() {
    const range = chosen()
    if (!range) return ''
    const rows = [...area!.children].map((el, i) => ({ el, wraps: terminal.lines[i]?.wraps })).filter(r => range.intersectsNode(r.el)).map(({ el, wraps }) => {
      const part = document.createRange()
      part.selectNodeContents(el)
      if (el.contains(range.startContainer)) part.setStart(range.startContainer, range.startOffset)
      if (el.contains(range.endContainer)) part.setEnd(range.endContainer, range.endOffset)
      return { text: part.toString(), wraps }
    })
    return joined(rows)
  }
  function paste(text: string) {
    if (!text || !terminal.runs) return
    if (text.length > pasteLimit) terminal.note = 'The text is longer than ' + pasteLimit / 1024 + ' KiB. Nothing was pasted.'
    else if (asksFirst(text)) ask(text, () => terminal.send({ paste: text }))
    else terminal.send({ paste: text })
  }

  function key(event: KeyboardEvent) {
    const does = keyOf(event, system, !!chosen())
    if (!does || !terminal.runs && does !== 'copy') return
    // After a selection, the text of the next key still has to arrive here.
    if (does !== 'copy' && document.activeElement !== input) type()
    if (does === 'type') return
    event.preventDefault()
    const page = Math.max(1, terminal.lines.length - 1)
    if (does === 'copy') {
      const text = copied()
      if (text) void toClipboard(text).then(ok => { if (ok) getSelection()?.removeAllRanges(); else terminal.note = 'The text was not copied.' })
    } else if (does === 'paste') void fromClipboard().then(paste)
    else if (does === 'leave') leave()
    else if (does === 'older') terminal.send(terminal.fullScreen ? { key: 'PageUp', shift: true } : { scroll: page })
    else if (does === 'newer') terminal.send(terminal.fullScreen ? { key: 'PageDown', shift: true } : { scroll: -page })
    else terminal.send(does)
  }
  // The text of a key, of an input method or of the emoji panel.
  let composing = $state(false)
  function typed() {
    if (composing || !input.value) return
    terminal.send({ text: input.value })
    input.value = ''
  }

  let turned = 0
  function wheel(event: WheelEvent) {
    if (event.ctrlKey || terminal.fullScreen && !active) return
    event.preventDefault()
    turned += event.deltaMode ? event.deltaY : event.deltaY / row
    const lines = Math.trunc(turned)
    turned -= lines
    if (lines) terminal.send({ scroll: -lines })
  }
</script>

<section class="log terminal">
  <div class="heading"><h4>{title}</h4>
    {#if active}<span class="state ok">Active</span><small>Ctrl+] leaves the terminal</small>
    {:else if terminal.runs}<button class="more-rows use" bind:this={use} onclick={type} onkeydown={again}>Use Terminal</button>{/if}
    <!-- The heading changes with the focus. So this button does not take it, and stays under the mouse. -->
    {#if terminal.back}<button class="more-rows" onmousedown={e => e.preventDefault()} onclick={() => { terminal.send({ scroll: -terminal.back }); type() }}><Icon name="Down" size={12}/>Latest</button>{/if}
    <button class="close" aria-label="Close Terminal" title="Close Terminal" onclick={close}><Icon name="Close" size={14}/></button></div>
  {#if terminal.state === 'failed' || terminal.note}<p class="warning" role="alert">{terminal.state === 'failed' ? terminal.message : terminal.note}</p>{/if}
  <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
  <div class={['screen', { active, ended: !terminal.runs }]} role="group" aria-label={title + ' of ' + name} tabindex="-1" bind:this={screen} style:--cell={cell + 'px'}
    onkeydown={key} onwheel={wheel} onfocusin={() => focused = true} onfocusout={() => focused = false}
    onpointerup={() => { if (terminal.runs && !chosen()) type() }}
    oncopy={e => { const text = copied(); if (text) { e.preventDefault(); e.clipboardData?.setData('text/plain', text) } }}
    onpaste={e => { e.preventDefault(); paste(e.clipboardData?.getData('text/plain') ?? '') }}>
    <span class="sample" aria-hidden="true" bind:this={sample}>{'0'.repeat(50)}</span>
    {#if waits}<p class="empty" role="status">{terminal.ssh ? 'Opening SSH…' : 'Opening a shell…'}</p>{/if}
    <div class="lines" role="log" aria-live={terminal.fullScreen || !active ? 'off' : 'polite'} bind:this={area}>
      {#each terminal.lines as l (l.row)}<div>{#each pieces(l.runs) as p, i (i)}<span class={p.look} style:width={'calc(' + p.cols + ' * var(--cell))'} style:color={p.fg} style:background-color={p.bg}>{p.text}</span>{/each}</div>{/each}
    </div>
    {#if terminal.at.visible && !terminal.back && !waits}<i class="cursor" style:left={'calc(' + terminal.at.col + ' * var(--cell) + var(--inset))'} style:top={terminal.at.row * row + 4 + 'px'}></i>{/if}
    <textarea class={{ composing }} aria-label={'Type in ' + title + ' of ' + name} tabindex="-1" autocapitalize="off" autocomplete="off" spellcheck="false" rows="1" bind:this={input}
      style:left={'calc(' + terminal.at.col + ' * var(--cell) + var(--inset))'} style:top={terminal.at.row * row + 4 + 'px'}
      oninput={typed} oncompositionstart={() => composing = true} oncompositionend={() => { composing = false; typed() }}></textarea>
  </div>
</section>
