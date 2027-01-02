<script lang="ts">
    import { tick } from 'svelte';
    import { MediaQuery } from 'svelte/reactivity';
    import { NotesHandler, type DiscoveryResult, type Note } from '../../bindings/ThothNotes/backend';
    import { extraction } from '../semantic/concepts.svelte';
    import DiscoveryCard from './DiscoveryCard.svelte';

    let { notes, selected, busy, inline, expanded = $bindable(), follow, discoveryLoaded }: {
        notes: Note[], selected: Note, busy: boolean, inline: boolean, expanded?: boolean,
        follow: (note: Note) => void, discoveryLoaded?: () => void
    } = $props();
    const wide = new MediaQuery('(min-width: 961px)');
    const showing = $derived(expanded ?? (!inline && wide.current));
    let result = $state.raw<DiscoveryResult>();
    let failed = $state(false);
    let retry = $state(0);
    const matches = $derived((result?.matches ?? []).flatMap(pair => {
        const target = notes.find(n => n.id === pair.note_id);
        return target ? [{pair, target}] : [];
    }));

    $effect(() => {
        const id = selected.id;
        void notes;
        void retry;
        void extraction.revision;
        let stale = false;
        let timer: ReturnType<typeof setTimeout> | undefined;
        let request: ReturnType<typeof NotesHandler.Discover> | undefined;
        async function refresh() {
            try {
                request = NotesHandler.Discover(id);
                const next = await request;
                if (stale) return;
                result = next;
                failed = false;
                // Saving invalidates old passages immediately. Check again once
                // the local index has had time to reattach unchanged concepts.
                if (next.indexing) timer = setTimeout(refresh, 800);
            } catch {
                if (stale) return;
                failed = true;
                result = undefined;
            }
            await tick();
            if (!stale) discoveryLoaded?.();
        }
        void refresh();
        return () => {
            stale = true;
            clearTimeout(timer);
            void request?.cancel();
        };
    });
</script>

<section class={{inline}} aria-label="Discovery">
    <button class="toggle" aria-expanded={showing} onclick={() => expanded = !showing}>
        <svg aria-hidden="true" width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="currentColor"
            stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
            <path d="M9 17c0-4-4-4-4-9a7 7 0 1 1 14 0c0 5-4 5-4 9zM9 20h6m-5 3h4"/>
        </svg>
        <strong>Discovery</strong>
        {#if result}<span>{matches.length}</span>{/if}
        <svg aria-hidden="true" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor">
            <path d={showing ? 'M3 10l5-5 5 5' : 'M3 6l5 5 5-5'} />
        </svg>
    </button>
    {#if showing}
        {#if failed}
            <p role="alert">Could not load connections.</p>
            <button class="quiet" onclick={() => retry++}>Retry</button>
        {:else if !result || (result.indexing && !matches.length)}
            <p role="status">Checking saved concepts…</p>
        {:else if !result.ready}
            <p>No embedded concepts here yet. Open Concepts and analyze this note to look for connections.</p>
        {:else if !result.others}
            <p>Analyze another note in Concepts so Thoth can compare the two.</p>
        {:else if !matches.length}
            <p>No close connections among the concepts analyzed so far.</p>
        {:else}
            <p>Possible connections between concepts</p>
            {#each matches as {pair, target} (JSON.stringify(pair))}
                <DiscoveryCard {pair} {target} {busy} {follow} {inline} />
            {/each}
        {/if}
    {/if}
</section>

<style>
    section { overflow-wrap: anywhere; }
    .toggle { display: flex; align-items: center; gap: .5rem; padding: .4rem; width: 100%; font-size: 1rem; }
    svg { color: var(--accent); }
    svg:last-child { margin-left: auto; color: inherit; }
    span, p { font-size: .85rem; color: var(--muted); font-weight: normal; }
    p { margin: .25rem .4rem .65rem; }
    @media (max-width: 960px) { section { padding: .35rem 0; } }
    .inline { padding: .3rem; margin: 1rem 0 0; border: 1px solid var(--line); border-radius: .75rem; background: var(--panel); }
    .inline .toggle { min-height: 44px; color: var(--accent); }
</style>
