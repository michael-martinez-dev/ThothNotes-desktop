<script lang="ts">
    import { onMount, tick } from 'svelte';
    import { NotesHandler, type Note } from '../bindings/ThothNotes/backend';
    import { draftFor, parseTags, searchableBody, type Draft } from './utils/notebook';
    import NotesList from './components/NotesList.svelte';
    import NotesPage from './components/NotesPage.svelte';
    import NoteForm from './components/NoteForm.svelte';
    import Recall from './components/Recall.svelte';

    let notes = $state.raw<Note[]>([]);
    let selectedID = $state<number>();
    let selected = $derived(notes.find(note => note.id === selectedID));
    let important = $derived(notes.filter(note => note.important)
        .sort((a, b) => Date.parse(b.updated_date) - Date.parse(a.updated_date)));
    let busy = $state(true);
    let error = $state('');
    let loaded = $state(false);
    let draft = $state<Draft>();
    let original = $derived(draftFor(selected));
    let dirty = $derived(!!draft && (Object.keys(original) as (keyof Draft)[])
        .some(key => draft?.[key] !== original[key]));
    let query = $state('');
    let search = $state<HTMLInputElement>();
    let reader: HTMLElement;
    let confirmation: HTMLDialogElement;
    let pending = $state<{message: string, action: string, run: () => void}>();
    let dark = $state(true);
    try {
        dark = localStorage.getItem('thoth.theme') !== 'light';
    } catch { /* Keep the default if storage is unavailable. */ }
    $effect(() => {
        const theme = dark ? 'dark' : 'light';
        document.documentElement.dataset.theme = theme;
        try {
            localStorage.setItem('thoth.theme', theme);
        } catch { /* The selected theme still applies for this session. */ }
    });

    async function load() {
        busy = true;
        error = '';
        try {
            notes = (await NotesHandler.GetNotes()) ?? [];
            loaded = true;
        } catch (err) {
            error = 'Could not load notes: ' + err;
        } finally {
            busy = false;
        }
    }
    onMount(() => { void load(); });

    function confirmAction(message: string, action: string, run: () => void) {
        pending = { message, action, run };
        confirmation.showModal();
    }

    function navigate(note?: Note, edit = false) {
        if (busy || !loaded || confirmation.open) return;
        const change = async () => {
            error = '';
            if (draft) {
                busy = true;
                try {
                    await NotesHandler.DiscardImages();
                } catch (err) {
                    error = 'Could not close draft: ' + err;
                    return;
                } finally {
                    busy = false;
                }
            }
            selectedID = note?.id;
            draft = edit ? draftFor(note) : undefined;
            await tick();
            reader.scrollTop = 0;
            if (edit) reader.querySelector<HTMLInputElement>('#title')?.focus();
        };
        if (dirty) confirmAction('Discard unsaved changes?', 'Discard', change);
        else void change();
    }

    async function save() {
        if (!draft || busy || confirmation.open) return;
        busy = true;
        error = '';
        const { title, summary, content, important, tags } = draft;
        const args = [title, summary, content, important, parseTags(tags)] as const;
        try {
            const saved = selected
                ? await NotesHandler.UpdateNoteByID(selected.id, ...args)
                : await NotesHandler.CreateNoteWithTags(...args);
            notes = selected
                ? notes.map(note => note.id === saved.id ? saved : note)
                : [saved, ...notes];
            selectedID = saved.id;
            draft = undefined;
            reader.scrollTop = 0;
        } catch (err) {
            error = 'Could not save note: ' + err;
        } finally {
            busy = false;
        }
    }

    async function remove(note: Note) {
        busy = true;
        error = '';
        try {
            await NotesHandler.DeleteNoteByID(note.id);
            notes = notes.filter(item => item.id !== note.id);
            if (selectedID === note.id) selectedID = undefined;
        } catch (err) {
            error = 'Could not delete note: ' + err;
        } finally {
            busy = false;
        }
    }

    function shortcut(event: KeyboardEvent) {
        if (!(event.ctrlKey || event.metaKey) || event.altKey || event.isComposing || document.querySelector('dialog[open]')) return;
        switch (event.key.toLowerCase()) {
            case 's': event.preventDefault(); void save(); break;
            case 'k': event.preventDefault(); search?.focus(); search?.select(); break;
            case 'n': event.preventDefault(); navigate(undefined, true); break;
        }
    }
</script>

<svelte:window onkeydown={shortcut} />
<header>
    <button class="brand" onclick={() => navigate()}>Thoth <span>Notes</span></button>
    <button class="quiet" onclick={() => dark = !dark}>{dark ? 'Light' : 'Dark'} mode</button>
</header>
{#if error}
    <div role="alert">{error}
        {#if !loaded}<button onclick={load} disabled={busy}>Retry</button>{/if}
    </div>
{/if}
<div class="workspace">
    <nav aria-label="Notebook">
        <button class="primary new" disabled={!loaded || busy} onclick={() => navigate(undefined, true)}>
            + New note <kbd>Ctrl N</kbd>
        </button>
        <NotesList {notes} {important} {selectedID} {busy} bind:query bind:search
            open={navigate} remove={note => confirmAction('Delete “' + (note.title || 'Untitled') + '” permanently?', 'Delete', () => remove(note))}
            editing={!!draft}/>
    </nav>
    <main bind:this={reader}>
        {#if draft}
            <NoteForm bind:draft bind:busy {dirty} {save} cancel={() => navigate(selected)} />
        {:else if selected}
            <NotesPage note={selected} {busy} edit={() => navigate(selected, true)} />
        {:else if loaded}
            <div class="welcome">
                <h1>{notes.length ? 'Open a note' : 'Start your notebook'}</h1>
                <p>Search titles, tags, summaries and Markdown with <kbd>Ctrl K</kbd>.</p>
                <button class="primary" onclick={() => navigate(undefined, true)}>Write a note</button>
            </div>
        {:else if busy}
            <p role="status">Loading notes…</p>
        {/if}
    </main>
    <aside>
        <Recall {notes} {selected} {draft} {busy} />
        <h2>Important notes <span>{important.length}</span></h2>
        {#each important as note (note.id)}
            <button class="row" disabled={busy} onclick={() => navigate(note)}>
                <strong>{note.title || 'Untitled'}</strong>
                <small>{note.summary || searchableBody(note.content).slice(0,100)}</small>
            </button>
        {:else}
            <p>Mark a note as important in the editor to keep it here.</p>
        {/each}
    </aside>
</div>
<dialog bind:this={confirmation} aria-labelledby="confirm-message" onclose={() => pending = undefined}>
    <p id="confirm-message">{pending?.message}</p>
    <div class="actions">
        <button onclick={() => confirmation.close()}>Cancel</button>
        <button class="danger" onclick={() => { confirmation.close(); pending?.run(); }}>{pending?.action}</button>
    </div>
</dialog>
