<script lang="ts">
    import { onDestroy } from 'svelte';
    import { NotesHandler, type DiscoveryMatch, type Note } from '../../bindings/ThothNotes/backend';
    import type { Comparison } from '../../bindings/ThothNotes/backend/knowledge/models';
    import { extraction } from '../semantic/concepts.svelte';

    let { pair, target, busy, inline, follow }: {
        pair: DiscoveryMatch, target: Note, busy: boolean, inline: boolean, follow: (note: Note) => void
    } = $props();
    let request = $state.raw<ReturnType<typeof NotesHandler.ExplainDiscovery>>();
    let answer = $state.raw<Comparison>();
    let error = $state('');
    const model = $derived(extraction.model.trim());
    const title = $derived(target.title || 'Untitled');

    function cancel() {
        const pending = request;
        request = undefined;
        void pending?.cancel();
    }
    onDestroy(cancel);

    async function compare() {
        error = '';
        const pending = NotesHandler.ExplainDiscovery(model, pair.here.evidence, pair.there.evidence);
        request = pending;
        try {
            const response = await pending;
            if (request === pending) answer = response;
        } catch (err) {
            if (request === pending) error = String(err).replace(/^.*Bound method returned an error: /, '');
        } finally {
            if (request === pending) request = undefined;
        }
    }
</script>

<div class="card">
    <button class="match" disabled={busy} onclick={() => follow(target)} aria-haspopup={inline ? undefined : 'dialog'}>
        <strong>{title}</strong>
        <span class="link">{pair.here.name} ↔ {pair.there.name}</span>
        <span><b>Here</b> {pair.here.abstraction}</span>
        <span><b>There</b> {pair.there.abstraction}</span>
    </button>
    <details ontoggle={event => { if (!event.currentTarget.open) cancel(); }}>
        <summary>Compare passages</summary>
        <small>This note{pair.here.heading ? ' · ' + pair.here.heading : ''}</small>
        <blockquote>{pair.here.evidence}</blockquote>
        <small>{title}{pair.there.heading ? ' · ' + pair.there.heading : ''}</small>
        <blockquote>{pair.there.evidence}</blockquote>
        {#if answer}
            {#if answer.explanation}
                <strong>Possible link</strong>
                <p>{answer.explanation}</p>
                <strong>Where it differs</strong>
                <p>{answer.limitation}</p>
                <small>Model suggestion · Check both quotes.</small>
            {:else}
                <p>Ollama found too little evidence for a shared mechanism.</p>
            {/if}
        {:else if request}
            <p role="status">Comparing quotes locally… This may take several minutes.</p>
            <button class="quiet" onclick={cancel}>Cancel</button>
        {:else}
            {#if error}<p role="alert">{error}</p>{/if}
            <small>{model ? 'Send both quotes to ' + model + ' on this device.' : 'Choose a local model in Concepts.'}</small>
            <button class="quiet" disabled={!model} onclick={compare}>Explain with Ollama</button>
        {/if}
    </details>
</div>

<style>
    .card { background: var(--bg); border: 1px solid var(--line); border-radius: .6rem; margin: .6rem 0; }
    .match { display: grid; gap: .5rem; text-align: left; width: 100%; padding: .75rem; font-weight: normal; }
    .link { font-weight: 600; color: var(--accent); }
    b { font-size: .82rem; color: var(--muted); margin-right: .2rem; }
    details { border-top: 1px solid var(--line); padding-inline: .75rem; font-size: .91rem; }
    details[open] { padding-bottom: .75rem; }
    summary { cursor: pointer; padding: .65rem 0; font-weight: 600; color: var(--accent); }
    small { color: var(--muted); display: block; font-size: .84rem; }
    blockquote { margin: .25rem 0 .9rem; padding-left: .6rem; border-left: 2px solid var(--accent); }
    .quiet { margin-top: .65rem; }
    p { margin: .25rem 0 .65rem; padding: 0; }
</style>
