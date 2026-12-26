<script lang="ts">
  import { onMount } from 'svelte'
  import Icon from './Icon.svelte'
  import { toClipboard } from './desktop'

  // A value with a button that copies it. The icon shows that it worked, so
  // the text beside the button does not move.
  let { text, what = text }: { text: string, what?: string } = $props()
  let result = $state('')
  let timer: number
  async function copy() {
    clearTimeout(timer)
    result = await toClipboard(text) ? 'Copied' : 'Not Copied'
    timer = window.setTimeout(() => result = '', 2000)
  }
  onMount(() => () => clearTimeout(timer))
</script>

<span class="copy-text">
  <bdi>{text}</bdi><button aria-label={'Copy ' + what} title={'Copy ' + what} onclick={copy}><Icon name={result === 'Copied' ? 'Check' : 'Copy'} size={14}/></button>
  <small role="status" class={result === 'Copied' ? 'sr' : 'warning'}>{result}</small>
</span>
