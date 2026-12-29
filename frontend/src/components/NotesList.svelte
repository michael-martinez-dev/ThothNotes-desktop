<script lang="ts">
    import Drawer, { AppContent, Content } from "@smui/drawer";
    import List, { Item, Text, Separator, Meta } from "@smui/list";
    import IconButton from "@smui/icon-button";
    import { mdiDeleteOutline } from "@mdi/js";
    import { createEventDispatcher } from "svelte";
    import type { backend } from "../../wailsjs/go/models";
    import NoteSearch from "./NoteSearch.svelte";

    export let notes: backend.Note[];
    export let page: number | "welcome" | "new";
    export let busy: boolean;

    const dispatch = createEventDispatcher();
    let search = "";
    $: query = search.trim().toLowerCase();
    $: displayNotes = notes.filter(note => !query ||
        [note.title, note.summary, ...note.tags.map(tag => tag.name)]
            .some(value => value.toLowerCase().includes(query)));

    function remove(event: Event, id: number) {
        event.stopPropagation();
        dispatch("delete", id);
    }
</script>

<div class="drawer-container">
    <Drawer variant="dismissible" open>
        <Content>
            <List>
                <Item on:click={() => dispatch("new")} activated={page === "new"}>
                    <Text>New Note</Text>
                </Item>
                <Separator />
                <NoteSearch on:search={event => search = event.detail.search} />
                {#each displayNotes as item (item.id)}
                    <Item on:click={() => dispatch("activate", item.id)} activated={page === item.id}>
                        <Text>{item.title}</Text>
                        <Meta>
                            <IconButton aria-label={"Delete " + item.title}
                                disabled={busy} on:click={event => remove(event, item.id)}>
                                <svg viewBox="0 0 24 24" width="22" height="22" aria-hidden="true">
                                    <path fill="currentColor" d={mdiDeleteOutline} />
                                </svg>
                            </IconButton>
                        </Meta>
                    </Item>
                {/each}
            </List>
        </Content>
    </Drawer>
    <AppContent class="app-content">
        <slot />
    </AppContent>
</div>

<style>
    .drawer-container {
        display: flex;
        height: 100%;
    }

    .drawer-container :global(.app-content) {
        flex: 1;
        min-width: 0;
        padding: 1rem;
        overflow: auto;
    }
</style>
