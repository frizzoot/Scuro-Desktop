<script lang="ts">
  import { remote } from './remote.svelte'
</script>

{#if remote.host}<small class="remote-tag" title={remote.host}><span class="sr">on </span><bdi>{remote.host}</bdi></small>{/if}
