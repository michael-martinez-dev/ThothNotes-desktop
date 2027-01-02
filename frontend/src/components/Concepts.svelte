<script lang="ts">
    import { NotesHandler, type ConceptView, type Note } from '../../bindings/ThothNotes/backend';
    import { extraction, stop } from '../semantic/concepts.svelte';
    import { conceptPanel } from '../utils/conceptScope';

    let { note }: { note: Note } = $props();
    let open = $state(false);
    let suggestions = $state.raw<ConceptView[]>([]);
    let loadError = $state(false);
    const panel = $derived(conceptPanel(note.id, extraction.scope?.id, extraction.upToDate));
    const error = $derived(extraction.error?.id === 0 || extraction.error?.id === note.id
        ? extraction.error.message : '');

    $effect(() => {
        if (!open) return;
        const current = note;
        void extraction.revision;
        let stale = false;
        loadError = false;
        NotesHandler.NoteConcepts(current.id).then(items => {
            if (!stale) suggestions = items ?? [];
        }).catch(() => { if (!stale) loadError = true; });
        return () => { stale = true; };
    });

    function enable(id: number) {
        stop();
        extraction.scope = {id, model: extraction.model.trim()};
    }
</script>

<section aria-label="Concepts">
    <button class="toggle" aria-expanded={open} onclick={() => open = !open}>
        <svg width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true">
            <path d="m7 7 10 5-10 5M5 8v8"/><circle cx="5" cy="5" r="3"/><circle cx="19" cy="12" r="3"/><circle cx="5" cy="19" r="3"/>
        </svg>
        Concepts
        <span>{open ? '−' : '+'}</span>
    </button>
    {#if open}
        <div class="details">
            {#if extraction.scope && (panel === 'running' || panel === 'watching')}
                <strong>{extraction.scope.id === 0 ? 'Whole notebook' : 'This note'} · {extraction.scope.model}</strong>
                <p><span role="status">{extraction.message}</span> <span role="timer">{extraction.elapsed}</span></p>
                {#if panel === 'watching'}
                    <small>Watching for saved changes. No analysis is running.</small>
                    <button class="quiet" onclick={stop}>Stop watching</button>
                {:else}
                    {#if extraction.elapsed}<small>Loading the model and analyzing a passage can take several minutes.</small>{/if}
                    <button class="quiet" onclick={stop}>Stop analysis</button>
                {/if}
            {:else}
                {#if panel === 'watching-other'}
                    <p>Watching <strong>“{extraction.target}”</strong> for edits. Starting here replaces that watch.</p>
                {:else if panel === 'running-other'}
                    <p>Analyzing <strong>“{extraction.target}”</strong>. Switching notes stops that job and keeps completed concepts.</p>
                {/if}
                <p>Ollama on this device will analyze saved passages and watch for changes until you stop or quit.</p>
                <label>Local model <input bind:value={extraction.model} placeholder="qwen3:4b" spellcheck={false} /></label>
                <div class="options">
                    <button class="primary" disabled={!extraction.model.trim()} onclick={() => enable(note.id)}>
                        {panel === 'running-other' ? 'Stop and analyze this note' : 'Analyze this note'}
                    </button>
                    {#if panel !== 'running-other'}
                        <button class="quiet" disabled={!extraction.model.trim()} onclick={() => enable(0)}>Analyze all notes</button>
                    {/if}
                </div>
            {/if}
            {#if error}<p role="alert">{error}</p>{/if}
            {#if loadError}<p role="alert">Could not load saved concepts.</p>
            {:else if suggestions.length}
                <p>Model suggestions · Check the quoted evidence.</p>
                {#each suggestions as item}
                    <div class="concept">
                        <strong>{item.name}</strong>
                        <p>{item.abstraction}</p>
                        {#if item.heading}<small>{item.heading}</small>{/if}
                        <blockquote>{item.evidence}</blockquote>
                        <small>{item.model} · {item.embedded ? 'Embedded' : 'Embedding pending'}</small>
                    </div>
                {/each}
            {:else if !error && panel !== 'running'}
                <p>No saved concepts for this note.</p>
            {/if}
        </div>
    {/if}
</section>

<style>
    section { margin: .6rem 0 1rem; border: 1px solid var(--line); border-radius: .75rem; background: var(--panel); overflow-wrap: anywhere; }
    .toggle { display: flex; align-items: center; gap: .5rem; width: 100%; color: var(--accent); font-size: 1rem; min-height: 44px; }
    .toggle span { margin-left: auto; font-size: 1.2rem; }
    .details { padding: 0 1rem 1rem; font-size: .94rem; }
    [role=timer] { font-variant-numeric: tabular-nums; color: var(--ink); }
    p, small, label { color: var(--muted); }
    p { margin: .5rem 0; }
    input { max-width: 22rem; }
    .options { display: flex; flex-wrap: wrap; gap: .55rem; margin: .8rem 0; }
    small + button { display: block; margin-top: .6rem; }
    .concept { margin-top: .75rem; padding: .9rem; border-radius: .55rem; background: var(--bg); }
    .concept p { color: var(--ink); }
    blockquote { margin: .4rem 0; padding-left: .8rem; border-left: 2px solid var(--accent); color: var(--muted); }
    [role=alert] { color: var(--danger); padding: 0; }
</style>
