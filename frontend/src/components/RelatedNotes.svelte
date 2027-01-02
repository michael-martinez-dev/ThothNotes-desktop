<script lang="ts">
    import { tick } from 'svelte';
    import type { Note } from '../../bindings/ThothNotes/backend';
    import type { Draft } from '../utils/notebook';
    import { buildRecall } from '../utils/recall';
    import Discovery from './Discovery.svelte';
    import Icon from './Icon.svelte';
    import NotesPage from './NotesPage.svelte';

    let { notes, selected, draft, busy, open, inline = false, expanded = $bindable(), discovery = $bindable(), discoveryLoaded }: {
        notes: Note[], selected?: Note, draft?: Draft, busy: boolean,
        open?: (note: Note) => void, inline?: boolean, expanded?: boolean, discovery?: boolean, discoveryLoaded?: () => void
    } = $props();

    const recall = $derived(buildRecall(notes));
    let settled = $state.raw<{ source: Draft, value: Draft }>();
    let opened = $state.raw<Note>();
    let reader: HTMLDialogElement;
    let width = $state(window.innerWidth);
    const showing = $derived(expanded ?? (!inline && width > 960));

    $effect(() => {
        const source = draft;
        if (!source) {
            settled = undefined;
            return;
        }
        const value = { ...source };
        const timer = setTimeout(() => { settled = { source, value }; }, 350);
        return () => clearTimeout(timer);
    });
    const subject = $derived(draft ? (settled?.source === draft ? settled.value : undefined) : selected);
    const matches = $derived(subject ? recall(subject, selected?.id) : []);

    let previewFrom = $state('Recall');
    async function preview(note: Note, from = 'Recall') {
        previewFrom = from;
        opened = note;
        await tick();
        reader.showModal();
        reader.scrollTop = 0;
    }

    function dateLabel(value: string) {
        if (!value || value.startsWith('0001-') || !Number.isFinite(Date.parse(value))) return '';
        return new Date(value).toLocaleDateString(undefined, { month: 'short', day: 'numeric', year: 'numeric' });
    }
</script>

<svelte:window bind:innerWidth={width} />
{#if matches.length}
    <section class={{inline}} aria-label="Recall">
        <button class="toggle" aria-expanded={showing} onclick={() => expanded = !showing}>
            {#if inline}<Icon name="history" size={19}/>{/if}<strong>Recall</strong>
            <span>{matches.length}</span>
            {#if !showing && !inline}<small>{matches[0].note.title || 'Untitled'}</small>{/if}
            <svg aria-hidden="true" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor">
                <path d={showing ? 'M3 10l5-5 5 5' : 'M3 6l5 5 5-5'} />
            </svg>
        </button>
        {#if showing}
            {#each matches as {note, shared, excerpt} (note.id)}
                <button class="match" disabled={busy} onclick={() => open ? open(note) : preview(note)} aria-haspopup={open ? undefined : 'dialog'}>
                    <strong>{note.title || 'Untitled'}</strong>
                    <small>{dateLabel(note.created_date)}</small>
                    {#if excerpt}<span>{excerpt}</span>{/if}
                    <small class="shared">Shared terms · {shared.join(' · ')}</small>
                </button>
            {/each}
        {/if}
    </section>
{/if}

{#if selected && !draft}
    {#key selected.id}
        <Discovery {notes} {selected} {busy} {inline} bind:expanded={discovery} {discoveryLoaded}
            follow={open ?? (note => preview(note, 'Discovery'))} />
    {/key}
{/if}

<dialog class={{phone: inline}} bind:this={reader} aria-label={previewFrom === 'Recall' ? 'Recalled note' : 'Discovered note'} onclose={() => opened = undefined}>
    <div class="actions">
        <strong>{previewFrom}</strong>
        <button class="quiet" onclick={() => reader.close()}>{draft ? 'Back to draft' : 'Back to note'}</button>
    </div>
    {#if opened}<NotesPage note={opened} {busy} />{/if}
</dialog>

<style>
    section { padding-bottom: .9rem; margin-bottom: 1rem; border-bottom: 1px solid var(--line); }
    .toggle, .match { display: flex; width: 100%; text-align: left; }
    .toggle { align-items: center; gap: .5rem; padding: .4rem; font-size: 1rem; }
    .toggle span, small { color: var(--muted); font-size: .8rem; font-weight: 450; }
    .toggle small { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    .toggle svg { margin-left: auto; flex: none; }
    .match { flex-direction: column; padding: .65rem; margin-top: .55rem; overflow-wrap: anywhere;
        border-color: var(--line); background: var(--bg); }
    .match span { margin: .42rem 0; font-weight: 400; font-size: .88rem; }
    .shared, .actions strong { color: var(--accent); }
    dialog { width: min(46rem, 90vw); max-height: 85vh; background: var(--bg); padding-top: 0; }
    dialog .actions { position: sticky; top: 0; background: var(--bg); padding: .8rem 0;
        z-index: 1; border-bottom: 1px solid var(--line); margin-bottom: 1.2rem; }
    @media (max-width: 960px) {
        section { padding: .35rem 0; margin: 0; }
    }
    section.inline { display: block; padding: .3rem; max-height: none; margin: 1rem 0 0;
        border: 1px solid var(--line); background: var(--panel); border-radius: .75rem; }
    .inline .toggle { min-height: 44px; color: var(--accent); }
    .inline .match { margin-top: .25rem; }
    dialog.phone { width: 100%; height: 100%; max-width: none; max-height: none; border-radius: 0; }
</style>
