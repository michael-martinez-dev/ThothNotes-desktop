<script lang="ts">
    import Icon from './Icon.svelte';
    import type { Note, SemanticMatch } from '../../bindings/ThothNotes/backend';
    import { searchNotes } from '../utils/notebook';
    import { watchedSource } from '../utils/conceptScope';
    import { analyze, extraction, stop } from '../semantic/concepts.svelte';
    import { semanticClient } from '../semantic/client';

    let { notes, important, selectedID, busy, editing, open, remove,
        compact, create, loaded, query = $bindable(), search = $bindable() }: {
        notes: Note[], important: Note[], selectedID?: number, busy: boolean, editing: boolean,
        compact: boolean, create: () => void, loaded: boolean,
        open: (note: Note) => void, remove: (note: Note) => void, query: string, search: HTMLInputElement | undefined
    } = $props();
    let pinnedOnly = $state(false);
    let semantic = $state(false);
    let client = $state.raw<ReturnType<typeof semanticClient>>();
    let matches = $state.raw<SemanticMatch[]>([]);
    let indexing = $state(false);
    let processed = $state(0);
    let searching = $state(false);
    let failed = $state(false);
    let retry = $state(0);
    const source = $derived(watchedSource(notes, extraction.scope?.id));
    $effect(() => {
        const scope = extraction.scope;
        const active = client;
        if (!active || !scope) return;
        if (!source) {
            stop();
            return;
        }
        extraction.target = Array.isArray(source) ? 'Whole notebook' : source.title.trim() || 'Untitled';
        const job = new AbortController();
        void analyze(active, scope, job.signal);
        return () => job.abort();
    });
    const byID = $derived(new Map(notes.map(note => [note.id, note])));
    const useMatches = $derived(semantic && !!query.trim());
    const results: {note: Note, heading?: string, snippet: string}[] = $derived(useMatches ? matches.flatMap(match => {
        const note = byID.get(match.note_id);
        if (!note || (pinnedOnly && !note.important)) return [];
        return [{note, snippet: match.snippet, heading: match.heading}];
    }) : searchNotes(pinnedOnly ? important : notes, query));

    const needsEncoder = $derived(loaded && (semantic || !!extraction.scope));
    try { semantic = localStorage.getItem('thoth.search') === 'semantic'; } catch { /* session only */ }
    $effect(() => {
        try { localStorage.setItem('thoth.search', semantic ? 'semantic' : 'keyword'); } catch { /* session only */ }
    });
    $effect(() => {
        void retry;
        failed = false;
        const active = needsEncoder ? semanticClient() : undefined;
        client = active;
        return () => active?.close();
    });

    $effect(() => {
        const active = semantic ? client : undefined;
        const job = new AbortController();
        processed = 0;
        indexing = !!active && notes.length > 0;
        if (active && notes.length) {
            active.index(job.signal, n => processed = n).catch(() => {
                if (!job.signal.aborted) failed = true;
            }).finally(() => {
                if (!job.signal.aborted) indexing = false;
            });
        }
        return () => job.abort();
    });

    $effect(() => {
        const active = semantic ? client : undefined;
        const text = query.trim();
        const onlyImportant = pinnedOnly;
        // Refresh partial results once the current notebook revision is indexed.
        void notes;
        void indexing;
        matches = [];
        searching = false;
        if (!active || !text || failed) return;
        let stale = false;
        searching = true;
        const timer = setTimeout(async () => {
            try {
                const hits = await active.search(text, onlyImportant);
                if (!stale) matches = hits;
            } catch {
                if (!stale) failed = true;
            } finally {
                if (!stale) searching = false;
            }
        }, 300);
        return () => { stale = true; clearTimeout(timer); };
    });
</script>

<input type="search" aria-label="Search notes" placeholder={semantic ? "Search by meaning…" : "Search notes…"} bind:this={search} bind:value={query}
    onkeydown={e => { if (e.key === 'Escape') query = ''; }}/>
<div class="modes" role="group" aria-label="Search mode">
    <button aria-pressed={!semantic} onclick={() => semantic = false}>Keyword</button>
    <button aria-pressed={semantic} onclick={() => semantic = true}>Semantic</button>
</div>
{#if semantic && failed}
    <div class="feedback" role="alert">Local search unavailable. Use Keyword or
        <button class="quiet" onclick={() => retry++}>Retry</button>
    </div>
{:else if semantic && indexing}
    <div class="feedback" role="status">Indexing on this device…{processed ? ' ' + processed + ' passages' : ''}</div>
{:else if semantic && searching}
    <div class="feedback" role="status">Searching by meaning…</div>
{/if}
{#if extraction.scope}
    <div class="feedback">
        <strong class="target" title={extraction.target}>Concepts · {extraction.target}</strong>
        {#if extraction.upToDate}
            Watching for changes <button class="quiet" onclick={stop}>Stop watching</button>
        {:else}
            {extraction.message} {extraction.elapsed} <button class="quiet" onclick={stop}>Stop analysis</button>
        {/if}
    </div>
{:else if extraction.error}
    <div class="feedback">
        <strong class="target" title={extraction.target}>Concepts · {extraction.target}</strong>
        Analysis failed. Open Concepts to retry. <button onclick={stop}>Dismiss</button>
    </div>
{/if}
<div class="filters">
    {#if compact}
        <strong>{pinnedOnly ? 'Important' : 'All notes'}</strong>
    {:else}
    <button aria-pressed={!pinnedOnly} onclick={() => pinnedOnly = false}>All</button>
    <button aria-pressed={pinnedOnly} onclick={() => pinnedOnly = true}>Important</button>
    {/if}
    <span role="status">{results.length} {results.length === 1 ? 'note' : 'notes'}</span>
</div>
<div class="results">
    {#each results as {note, snippet, heading} (note.id)}
        <div class={["result", {selected: note.id === selectedID}]}>
            <button class="row" disabled={busy} aria-current={note.id === selectedID ? 'true' : undefined}
                onclick={() => open(note)}>
                <strong>{#if compact && note.important}<span class="pinned"><Icon name="star" filled size={14}/></span>{/if}{note.title || 'Untitled'}</strong>
                {#if heading && heading !== snippet}
                    <small class="heading">{heading}</small>
                {/if}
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
        {#if !busy && !(useMatches && (failed || indexing || searching))}<p>{useMatches ? 'No close matches. Try different wording or Keyword.' : query.trim() ? 'No matching notes.' : pinnedOnly ? 'No important notes.' : 'No notes yet.'}</p>{/if}
    {/each}
</div>

{#if compact}
    <div class="tabs">
        <button aria-pressed={!pinnedOnly} onclick={() => pinnedOnly = false}>
            <Icon name="notes"/>Notes
        </button>
        <button class="primary" aria-label="New note" disabled={!loaded || busy} onclick={create}>
            <Icon name="plus" size={28}/>
        </button>
        <button aria-pressed={pinnedOnly} onclick={() => pinnedOnly = true}>
            <Icon name="star" filled={pinnedOnly}/>Important
        </button>
    </div>
{/if}

<style>
    .modes { display: grid; grid-template-columns: 1fr 1fr; background: var(--field);
        padding: .18rem; border: 1px solid var(--line); border-radius: .65rem; }
    .modes button { font-size: .86rem; color: var(--muted); padding: .35rem .25rem; }
    .modes button[aria-pressed="true"] { background: var(--selected); color: var(--accent); }
    .feedback { color: var(--muted); font-size: .84rem; }
    .target { display: block; white-space: nowrap; text-overflow: ellipsis; overflow: hidden; color: var(--ink); }
    .result .heading { color: var(--accent); -webkit-line-clamp: 1; line-clamp: 1; }

    .tabs { display: grid; grid-template-columns: repeat(3, 1fr); justify-items: center;
        border-top: 1px solid var(--line); padding: .5rem 0; margin: auto -1rem 0; background: var(--panel); }
    .tabs button { display: flex; flex-direction: column; justify-content: center; align-items: center;
        font-size: .78rem; padding: 0; gap: .15rem; color: var(--muted); min-width: 4.5rem; }
    .tabs button[aria-pressed="true"], .pinned { color: var(--accent); }
    .pinned { margin-right: .45rem; }
    .tabs .primary { color: #25160f; border-radius: 1rem; width: 48px; height: 48px; min-width: 0; }
</style>
