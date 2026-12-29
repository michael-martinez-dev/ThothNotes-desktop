<script lang="ts">
    import type { Note } from '../../bindings/ThothNotes/backend';
    import { searchNotes } from '../utils/notebook';

    let { notes, important, selectedID, busy, editing, open, remove,
        query = $bindable(), search = $bindable() }: {
        notes: Note[], important: Note[], selectedID?: number, busy: boolean, editing: boolean,
        open: (note: Note) => void, remove: (note: Note) => void, query: string, search: HTMLInputElement | undefined
    } = $props();
    let pinnedOnly = $state(false);
    let results = $derived(searchNotes(pinnedOnly ? important : notes, query));
</script>

<input type="search" aria-label="Search notes" placeholder="Search notes…" bind:this={search} bind:value={query}
    onkeydown={e => { if (e.key === 'Escape') query = ''; }}/>
<div class="filters">
    <button aria-pressed={!pinnedOnly} onclick={() => pinnedOnly = false}>All</button>
    <button aria-pressed={pinnedOnly} onclick={() => pinnedOnly = true}>Important</button>
    <span role="status">{results.length} {results.length === 1 ? 'note' : 'notes'}</span>
</div>
<div class="results">
    {#each results as {note, snippet} (note.id)}
        <div class={["result", {selected: note.id === selectedID}]}>
            <button class="row" disabled={busy} aria-current={note.id === selectedID ? 'true' : undefined}
                onclick={() => open(note)}>
                <strong>{note.title || 'Untitled'}</strong>
                <small>{snippet}</small>
            </button>
            <button class="delete" aria-label={'Delete ' + (note.title || 'Untitled')}
                disabled={busy || (editing && note.id === selectedID)} onclick={() => remove(note)}>
                <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" width="18" height="18">
                    <path d="M3 6h18M9 6V3h6v3M6 6l1 15h10l1-15M10 10v7m4-7v7"/>
                </svg>
            </button>
        </div>
    {:else}
        {#if !busy}<p>{query.trim() ? 'No matching notes.' : pinnedOnly ? 'No important notes.' : 'No notes yet.'}</p>{/if}
    {/each}
</div>
