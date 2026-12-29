<script lang="ts">
    import { onMount } from "svelte";
    import type { backend } from "../wailsjs/go/models";
    import { getNotes, addNote, updateNote, deleteNote, type Draft } from "./utils/Notes";
    import NotesFeed from "./components/NotesFeed.svelte";
    import NotesList from "./components/NotesList.svelte";
    import NotesPage from "./components/NotesPage.svelte";
    import NoteForm from "./components/NoteForm.svelte";
    import Welcome from "./pages/Welcome.svx";
    import LayoutGrid, { Cell } from "@smui/layout-grid";

    type Page = "welcome" | "new" | number;
    let page: Page = "welcome";
    let notes: backend.Note[] = [];
    let busy = true;
    let error = "";

    $: selected = notes.find(note => note.id === page);
    $: importantNotes = notes.filter(note => note.important)
        .sort((a, b) => Date.parse(b.updated_date) - Date.parse(a.updated_date));

    function navigate(next: Page) {
        if (busy) return;
        error = "";
        page = next;
    }

    async function loadNotes() {
        busy = true;
        try {
            notes = await getNotes();
        } catch (err) {
            error = "Could not load notes: " + err;
        } finally {
            busy = false;
        }
    }

    onMount(() => { loadNotes(); });

    async function save(draft: Draft) {
        if (busy) return;
        busy = true;
        error = "";
        try {
            const saved = selected ? await updateNote(selected.id, draft) : await addNote(draft);
            notes = selected
                ? notes.map(note => note.id === saved.id ? saved : note)
                : [saved, ...notes];
            page = saved.id;
        } catch (err) {
            error = "Could not save note: " + err;
        } finally {
            busy = false;
        }
    }

    async function remove(id: number) {
        if (busy) return;
        busy = true;
        error = "";
        try {
            await deleteNote(id);
            notes = notes.filter(note => note.id !== id);
            if (page === id) page = "welcome";
        } catch (err) {
            error = "Could not delete note: " + err;
        } finally {
            busy = false;
        }
    }
</script>

<main>
    <div class="notes-header">
        <button class="app-header-title" on:click={() => navigate("welcome")}>Thoth Notes</button>
        {#if error}<span role="alert">{error}</span>{/if}
    </div>
    <LayoutGrid class="notes-container">
        <Cell span={9}>
            <div class="notes-list">
                <NotesList {notes} {page} {busy} on:new={() => navigate("new")}
                    on:activate={event => navigate(event.detail)} on:delete={event => remove(event.detail)}>
                    {#if page === "new"}
                        <NoteForm {busy} on:save={event => save(event.detail)}
                            on:cancel={() => navigate("welcome")} />
                    {:else if selected}
                        {#key selected}
                            <NotesPage note={selected} {busy} on:save={event => save(event.detail)} />
                        {/key}
                    {:else}
                        <Welcome />
                    {/if}
                </NotesList>
            </div>
        </Cell>
        <Cell span={3}>
            <div class="notes-feed">
                <NotesFeed notes={importantNotes} on:activate={event => navigate(event.detail.page.id)} />
            </div>
        </Cell>
    </LayoutGrid>
</main>

<style>
.notes-header {
    position: fixed;
    top: 0;
    width: 100%;
    padding: 0.1rem;
}

.app-header-title {
    background: transparent;
    color: inherit;
    border: 0;
    font-size: 3rem;
    font-weight: 500;
    margin: 0;
    display: inline-block;
    padding: 0.5rem;
    cursor: pointer;
}

:global(.notes-container) {
    position: fixed;
    top: 6rem;
    left: 0;
    width: 100%;
    height: 100%;
}

.notes-list {
    height: 85vh;
    position: fixed;
    left: 0;
    width: 75vw;
    overflow-y: scroll;
}

.notes-feed {
    height: 85vh;
    position: fixed;
    right: 0;
    width: 25vw;
    overflow-y: scroll;
}

.notes-list::-webkit-scrollbar {
    width: 1em;
}

.notes-list::-webkit-scrollbar-track {
    box-shadow: inset 0 0 6px rgba(0, 0, 0, 0.3);
}

.notes-list::-webkit-scrollbar-thumb {
    background-color: darkgrey;
    outline: 1px solid slategrey;
}

.notes-feed::-webkit-scrollbar {
    width: 1em;
}

.notes-feed::-webkit-scrollbar-track {
    box-shadow: inset 0 0 6px rgba(0, 0, 0, 0.3);
}

.notes-feed::-webkit-scrollbar-thumb {
    background-color: darkgrey;
    outline: 1px solid slategrey;
}
</style>
