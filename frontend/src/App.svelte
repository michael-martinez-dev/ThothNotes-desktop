<script lang="ts">
    import { onMount, tick } from 'svelte';
    import { MediaQuery } from 'svelte/reactivity';
    import { follow, type Visit } from './utils/navigation';
    import Icon from './components/Icon.svelte';
    import { NotesHandler, type Note } from '../bindings/ThothNotes/backend';
    import { draftFor, parseTags, type Draft } from './utils/notebook';
    import NotebookTransfer from './components/NotebookTransfer.svelte';
    import NotesList from './components/NotesList.svelte';
    import NotesPage from './components/NotesPage.svelte';
    import Concepts from './components/Concepts.svelte';
    import NoteForm from './components/NoteForm.svelte';
    import RelatedNotes from './components/RelatedNotes.svelte';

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
    const phone = new MediaQuery('(max-width: 700px), (max-width: 960px) and (pointer: coarse)');
    let reader: HTMLElement;
    let trail = $state<Visit[]>([]);
    let expanded = $state(false);
    let discovery = $state(false);
    let restorePosition: number | undefined;

    function discoveryLoaded() {
        // A returning mobile visit may have been taller than the loading state.
        if (restorePosition !== undefined) reader.scrollTop = restorePosition;
        restorePosition = undefined;
    }
    let editPosition = 0;
    let previous = $derived(notes.find(note => note.id === trail.at(-1)?.id));
    let reading = $derived(!!selected || !!draft);
    let confirmation: HTMLDialogElement;
    let pending = $state<{message: string, action: string, run: () => void}>();
    let dark = $state(true);
    const themeAction = $derived(dark ? 'Switch to light mode' : 'Switch to dark mode');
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
    onMount(() => {
        void load();
        window.addEventListener('thoth:back', deviceBack);
        return () => window.removeEventListener('thoth:back', deviceBack);
    });

    function deviceBack(event: Event) {
        const dialog = document.querySelector<HTMLDialogElement>('dialog[open]');
        if (!dialog && !reading && !busy) return;
        event.preventDefault();
        if (dialog) dialog.close();
        else if (!busy) back();
    }

    function back() {
        if (draft) navigate(selected);
        else if (previous) navigate(previous, false, 'back');
        else navigate();
    }

    async function toggleImportant(note: Note) {
        if (busy) return;
        busy = true;
        error = '';
        try {
            const saved = await NotesHandler.UpdateNoteByID(note.id, note.title, note.summary,
                note.content, !note.important, note.tags ?? []);
            notes = notes.map(item => item.id === saved.id ? saved : item);
        } catch (err) {
            error = 'Could not update importance: ' + err;
        } finally {
            busy = false;
        }
    }

    function confirmAction(message: string, action: string, run: () => void) {
        pending = { message, action, run };
        confirmation.showModal();
    }

    function navigate(note?: Note, edit = false, route: 'open' | 'follow' | 'back' = 'open') {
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
            let scroll = 0;
            if (route === 'follow' && selected && note) {
                const result = follow(trail, {id: selected.id, scroll: reader.scrollTop, expanded, discovery}, note.id);
                trail = result.trail;
                expanded = result.next.expanded;
                discovery = result.next.discovery;
                scroll = result.next.scroll;
            } else if (route === 'back') {
                const visit = trail.pop();
                expanded = visit?.expanded ?? false;
                discovery = visit?.discovery ?? false;
                scroll = visit?.scroll ?? 0;
            } else if (selected && note?.id === selected.id && (draft || edit)) {
                if (edit) editPosition = reader.scrollTop;
                else scroll = editPosition;
            } else {
                trail = [];
                expanded = false;
                discovery = false;
                editPosition = 0;
            }
            restorePosition = discovery && scroll ? scroll : undefined;
            selectedID = note?.id;
            draft = edit ? draftFor(note) : undefined;
            await tick();
            reader.scrollTop = scroll;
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
            await tick();
            reader.scrollTop = editPosition;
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
            trail = trail.filter(item => item.id !== note.id);
            if (selectedID === note.id) {
                selectedID = undefined;
                trail = [];
                expanded = false;
                discovery = false;
            }
        } catch (err) {
            error = 'Could not delete note: ' + err;
        } finally {
            busy = false;
        }
    }

    function shortcut(event: KeyboardEvent) {
        if (event.key === 'Escape' && phone.current && reading && !document.querySelector('dialog[open]')) {
            event.preventDefault();
            back();
            return;
        }
        if (!(event.ctrlKey || event.metaKey) || event.altKey || event.isComposing || document.querySelector('dialog[open]')) return;
        switch (event.key.toLowerCase()) {
            case 's': event.preventDefault(); void save(); break;
            case 'k': event.preventDefault(); search?.focus(); search?.select(); break;
            case 'n': event.preventDefault(); navigate(undefined, true); break;
        }
    }
</script>

<svelte:window onkeydown={shortcut} />
{#if phone.current && selected && !draft}
<header class="phone">
    {#if previous}
        <button class="back" disabled={busy} onclick={back}>
            <Icon name="back"/><span>{previous.title || 'Untitled'}</span>
        </button>
    {:else}
        <span class="brand">Thoth <span>Notes</span></span>
    {/if}
    <button class="close" aria-label="Close to notebook" disabled={busy} onclick={() => navigate()}>
        <Icon name="close"/>
    </button>
</header>
{:else if !phone.current || !draft}
<header class={{phone: phone.current}}>
    <button class="brand" onclick={() => navigate()}>Thoth <span>Notes</span></button>
    <NotebookTransfer disabled={!loaded || busy || !!draft} reload={load} />
    <button class="theme-toggle" aria-label={themeAction} title={themeAction} onclick={() => dark = !dark}>
        <Icon name={dark ? 'sun' : 'moon'} />
    </button>
</header>
{/if}
{#if error}
    <div role="alert">{error}
        {#if !loaded}<button onclick={load} disabled={busy}>Retry</button>{/if}
    </div>
{/if}
<div class={["workspace", {phone: phone.current, reading}]}>
    <nav aria-label="Notebook">
        <button class="primary new" disabled={!loaded || busy} onclick={() => navigate(undefined, true)}>
            + New note <kbd>Ctrl N</kbd>
        </button>
        <NotesList compact={phone.current} create={() => navigate(undefined, true)} {loaded} {notes} {important} {selectedID} {busy} bind:query bind:search
            open={navigate} remove={note => confirmAction('Delete “' + (note.title || 'Untitled') + '” permanently?', 'Delete', () => remove(note))}
            editing={!!draft}/>
    </nav>
    <main bind:this={reader}>
        {#if draft}
            <NoteForm bind:draft bind:busy {dirty} {save} cancel={() => navigate(selected)} />
            {#if phone.current}
                <RelatedNotes {notes} {selected} {draft} {busy} inline />
            {/if}
        {:else if selected && phone.current}
            <NotesPage note={selected} {busy}>
                <RelatedNotes {notes} {selected} {busy} inline bind:expanded bind:discovery {discoveryLoaded} open={note => navigate(note, false, 'follow')} />
            </NotesPage>
        {:else if selected}
            <NotesPage note={selected} {busy} inlineGlossary={false} edit={() => navigate(selected, true)} />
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
    {#if phone.current}
        {#if selected && !draft}
            <div class="reader-controls">
                <button class="quiet" aria-label="Important" aria-pressed={selected.important}
                    disabled={busy} onclick={() => selected && toggleImportant(selected)}>
                    <Icon name="star" filled={selected.important}/>
                </button>
                <button class="primary" disabled={busy} onclick={() => navigate(selected, true)}>
                    <Icon name="edit" size={19}/> Edit note
                </button>
            </div>
        {/if}
    {:else}
    {#if selected && !draft}
        {#key selected.id}<Concepts note={selected} docked />{/key}
    {/if}
    <aside>
        <RelatedNotes {notes} {selected} {draft} {busy} />
        {#if !selected && !draft}
            <p class="hint">Open a note to explore Recall and Discovery.</p>
        {/if}
    </aside>
    {/if}
</div>
<dialog bind:this={confirmation} aria-labelledby="confirm-message" onclose={() => pending = undefined}>
    <p id="confirm-message">{pending?.message}</p>
    <div class="actions">
        <button onclick={() => confirmation.close()}>Cancel</button>
        <button class="danger" onclick={() => { confirmation.close(); pending?.run(); }}>{pending?.action}</button>
    </div>
</dialog>
