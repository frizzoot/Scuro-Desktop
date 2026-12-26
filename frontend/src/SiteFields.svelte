<script lang="ts">
  import { isRange, type Site } from './desktop'

  // One site to allow. A form also takes one that is typed but not added.
  let { site = $bindable(), add }: { site: Site, add: () => void } = $props()
  const range = $derived(isRange(site.host))
</script>

<div class="fields">
  <label class="wide">Site or Address Range<input bind:value={site.host} placeholder="example.com" autocomplete="off" spellcheck="false"></label>
  <label>Ports<input required={!!site.host.trim()} bind:value={site.ports} placeholder="80, 443" autocomplete="off"></label>
  <label>Access
    <select bind:value={() => site.read_only && !range, v => site.read_only = v} disabled={range}>
      <option value={true}>Read-only</option><option value={false}>Full</option>
    </select></label>
  <button type="button" aria-label="Add Site" disabled={!site.host.trim() || !site.ports.trim()} onclick={() => add()}>Add</button>
</div>
<small>Read-only access allows downloads only. The address of a request can still carry data.</small>
