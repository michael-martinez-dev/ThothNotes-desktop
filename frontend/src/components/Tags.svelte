<script lang="ts">
    import type { backend } from "../../wailsjs/go/models";
    export let tags: backend.Tag[];
    $: names = [...new Set(tags.map(tag => tag.name.trim()).filter(Boolean))];
</script>

{#if names.length}
    <div class="tags">
        {#each names as name}
            <span>{name}</span>
        {/each}
    </div>
{/if}

<style>
    .tags {
        display: flex;
        flex-wrap: wrap;
        gap: 0.35rem;
    }

    span {
        padding: 0.15rem 0.65rem;
        border: 1px solid currentColor;
        border-radius: 1rem;
        max-width: 100%;
        overflow-wrap: anywhere;
    }
</style>
