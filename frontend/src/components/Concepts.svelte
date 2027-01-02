<script lang="ts">
    import { tick } from 'svelte';
    import { NotesHandler, type ConceptView, type Note } from '../../bindings/ThothNotes/backend';
    import { extraction, stop } from '../semantic/concepts.svelte';
    import { conceptPanel } from '../utils/conceptScope';
    import Icon from './Icon.svelte';

    let { note, docked = false }: { note: Note, docked?: boolean } = $props();
    let glossary = $state<HTMLDialogElement>();
    let toggle: HTMLButtonElement;
    let revealOnLoad = false;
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
            if (!stale) suggestions = (items ?? []).sort((a, b) => a.name.localeCompare(b.name));
        }).catch(() => { if (!stale) loadError = true; }).finally(async () => {
            // Wait for the saved entries to take up space below a long note.
            // Background analysis must never pull the reader back down.
            if (stale || !revealOnLoad) return;
            await tick();
            if (stale) return;
            revealOnLoad = false;
            toggle.scrollIntoView({block: 'start'});
        });
        return () => { stale = true; };
    });

    function toggleGlossary() {
        if (docked) {
            glossary?.showModal();
            open = true;
            return;
        }
        open = !open;
        revealOnLoad = open;
    }

    function enable(id: number) {
        stop();
        extraction.scope = {id, model: extraction.model.trim()};
    }
</script>

<section class={['note-glossary', {docked}]} aria-label="Concepts">
    <button class="toggle" bind:this={toggle} aria-expanded={docked ? undefined : open}
        aria-haspopup={docked ? 'dialog' : undefined} onclick={toggleGlossary}>
        <svg width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true">
            <path d="m7 7 10 5-10 5M5 8v8"/><circle cx="5" cy="5" r="3"/><circle cx="19" cy="12" r="3"/><circle cx="5" cy="19" r="3"/>
        </svg>
        Concepts
        <span aria-hidden="true">{docked ? '↗' : open ? '−' : '+'}</span>
    </button>
    {#if docked}
        <dialog bind:this={glossary} aria-label="Concepts for {note.title || 'Untitled'}" onclose={() => open = false}>
            <header>
                <strong>Concepts</strong>
                <span>{note.title || 'Untitled'}</span>
                <button aria-label="Close concepts" onclick={() => glossary?.close()}><Icon name="close" /></button>
            </header>
            {#if open}{@render details()}{/if}
        </dialog>
    {:else if open}
        {@render details()}
    {/if}

    {#snippet details()}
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
                <dl>
                    {#each suggestions as item}
                        <div class="concept">
                            <dt>{item.name}</dt>
                            <dd>
                                <p>{item.abstraction}</p>
                                {#if item.heading}<small>{item.heading}</small>{/if}
                                <blockquote>{item.evidence}</blockquote>
                                <small>{item.model} · {item.embedded ? 'Embedded' : 'Embedding pending'}</small>
                            </dd>
                        </div>
                    {/each}
                </dl>
            {:else if !error && panel !== 'running'}
                <p>No saved concepts for this note.</p>
            {/if}
        </div>
    {/snippet}
</section>

<style>
    section { margin-block: 1.75rem 1rem; border: 1px solid var(--line); border-radius: .75rem; background: var(--panel); }
    .docked { grid-column: 2; grid-row: -2; margin: 0; max-width: none; border: 0; border-top: 1px solid var(--line); border-radius: 0; padding: .3rem 1rem; }
    .docked .toggle { max-width: 49rem; margin: auto; }
    dialog { width: 100%; height: 100%; max-width: none; max-height: none; border: 0; border-radius: 0; padding: 0; }
    dialog[open] { display: flex; flex-direction: column; }
    header { justify-content: flex-start; }
    header strong { color: var(--accent); font-size: 1.2rem; }
    header span { white-space: nowrap; text-overflow: ellipsis; overflow: hidden; color: var(--muted); }
    header button { margin-left: auto; display: flex; }
    dialog .details { overflow-y: auto; padding: 1.25rem clamp(1.5rem, 5vw, 5rem) 2rem; width: 100%; max-width: 84rem; margin-inline: auto; font-size: 1rem; }
    dialog dl { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 30rem), 1fr)); column-gap: 1rem; }
    .toggle { display: flex; align-items: center; gap: .5rem; width: 100%; color: var(--accent); font-size: 1rem; min-height: 44px; scroll-margin-top: 1rem; }
    :global(dialog) .toggle { scroll-margin-top: 5rem; }
    .toggle span { margin-left: auto; font-size: 1.2rem; }
    .details { padding: 0 1rem 1rem; font-size: .94rem; }
    [role=timer] { font-variant-numeric: tabular-nums; color: var(--ink); }
    p, small, label { color: var(--muted); }
    p { margin: .5rem 0; }
    input { max-width: 22rem; }
    .options { display: flex; flex-wrap: wrap; gap: .55rem; margin: .8rem 0; }
    small + button { display: block; margin-top: .6rem; }
    dl, dd { margin: 0; }
    dt { font-weight: 700; }
    .concept { margin-top: .75rem; padding: .9rem; border-radius: .55rem; background: var(--bg); }
    .concept p { color: var(--ink); }
    blockquote { margin: .4rem 0; padding-left: .8rem; border-left: 2px solid var(--accent); color: var(--muted); }
    [role=alert] { color: var(--danger); padding: 0; }
</style>
