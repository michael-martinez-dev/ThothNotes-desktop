<script lang="ts">
    import { createEventDispatcher } from "svelte";
    import { mdiArrowRight } from "@mdi/js";
    import Fab from "@smui/fab";

    const dispatch = createEventDispatcher();
    let value = "";

    function search() {
        dispatch("search", { search: value });
    }

    function clearIfEmpty(event: Event) {
        if (!(event.currentTarget as HTMLInputElement).value) {
            dispatch("search", { search: "" });
        }
    }
</script>

<form on:submit|preventDefault={search}>
    <input type="search" placeholder="Search" aria-label="Search notes"
        bind:value on:input={clearIfEmpty} />
    <Fab type="submit" color="primary" mini aria-label="Search">
        <svg viewBox="0 0 24 24" width="24" height="24" aria-hidden="true">
            <path fill="currentColor" d={mdiArrowRight} />
        </svg>
    </Fab>
</form>

<style>
    form {
        display: flex;
        gap: 0.4rem;
        margin: 0.4rem;
    }

    input {
        border: 1px solid currentColor;
        border-radius: 1.5rem;
        background: transparent;
        color: inherit;
        padding: 0 1rem;
        flex: 1;
        min-width: 0;
    }
</style>
