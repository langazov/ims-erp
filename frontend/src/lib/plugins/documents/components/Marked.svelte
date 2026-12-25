<script lang="ts">
  import { matches } from '../format';

  export let text: string;
  export let query = '';
</script>

{#each matches(text, query) as part}{#if part.match}<mark>{part.text}</mark>{:else}{part.text}{/if}{/each}
