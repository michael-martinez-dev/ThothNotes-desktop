<script lang="ts">
    import type { Draft } from '../utils/notebook';
    import { tick } from 'svelte';
    import { NotesHandler } from '../../bindings/ThothNotes/backend';
    import { imageData, imageMarkdown } from '../utils/images';
    import Markdown from './Markdown.svelte';

    let { draft = $bindable(), dirty, busy = $bindable(), save, cancel }: {
        draft: Draft, dirty: boolean, busy: boolean,
        save: () => void, cancel: () => void
    } = $props();
    let preview = $state(false);
    let editor = $state<HTMLTextAreaElement>();
    let picker = $state<HTMLInputElement>();
    let width = $state(0);
    let importing = $state(false);
    let imageError = $state('');

    async function attach(files: File[]) {
        if (!files.length || busy || preview || !editor) return;
        const { selectionStart, selectionEnd } = editor;
        imageError = '';
        importing = busy = true;
        const links: string[] = [];
        const failures: string[] = [];
        for (const file of files) {
            try {
                const id = await NotesHandler.StageImage(file.name, await imageData(file));
                links.push(imageMarkdown(file.name, id, width));
            } catch (err) {
                failures.push(file.name + ' — ' + err);
            }
        }
        imageError = failures.join(' · ');
        if (links.length) {
            editor.setRangeText(links.join('\n') + '\n', selectionStart, selectionEnd, 'end');
            draft.content = editor.value;
        }
        importing = busy = false;
        await tick();
        editor.focus();
    }

    function paste(event: ClipboardEvent) {
        const files = Array.from(event.clipboardData?.files ?? []);
        if (files.length) {
            event.preventDefault();
            void attach(files);
        }
    }

    function drop(event: DragEvent) {
        const files = Array.from(event.dataTransfer?.files ?? []);
        if (files.length) {
            event.preventDefault();
            void attach(files);
        }
    }
</script>

<form onsubmit={e => { e.preventDefault(); save(); }}>
    <div class="actions">
        <span class="status">{dirty ? 'Unsaved changes' : ''}</span>
        <button type="button" class="quiet" disabled={busy} onclick={cancel}>Cancel</button>
        <button type="submit" class="primary" disabled={busy}>{busy && !importing ? 'Saving…' : 'Save'} <kbd>Ctrl S</kbd></button>
    </div>
    <label>Title<input id="title" disabled={busy} bind:value={draft.title} placeholder="Untitled" /></label>
    <label>Tags<input disabled={busy} bind:value={draft.tags} placeholder="Separate with commas" /></label>
    <label>Summary<textarea disabled={busy} rows="2" maxlength="500" bind:value={draft.summary}></textarea></label>
    <label class="important"><input type="checkbox" disabled={busy} bind:checked={draft.important} /> Important</label>
    <div class="filters">
        <button type="button" disabled={busy} aria-pressed={!preview} onclick={() => preview = false}>Write</button>
        <button type="button" disabled={busy} aria-pressed={preview} onclick={() => preview = true}>Preview</button>
        {#if !preview}
            <button type="button" class="quiet attach" disabled={busy} onclick={() => picker?.click()}>
                <svg aria-hidden="true" viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.7">
                    <rect x="3" y="3" width="18" height="18" rx="3"/><circle cx="9" cy="9" r="2"/><path d="m4 18 6-5 3 3 4-6 4 5"/>
                </svg>
                {importing ? 'Adding…' : 'Add image'}
            </button>
            <select aria-label="Image width" bind:value={width} disabled={busy}>
                <option value={0}>Fit</option>
                {#each [240, 480, 720] as size}<option value={size}>{size} px</option>{/each}
            </select>
            <input type="file" accept="image/png,image/jpeg,image/gif,image/webp" multiple
                bind:this={picker} aria-label="Choose images"
                onchange={({currentTarget}) => { void attach(Array.from(currentTarget.files ?? [])); currentTarget.value = ''; }} />
        {/if}
    </div>
    {#if imageError}<div role="alert">{imageError}</div>{/if}
    {#if preview}
        <Markdown content={draft.content} preview />
    {:else}
        <textarea class="content" aria-label="Content" disabled={busy} bind:this={editor}
            onpaste={paste} ondrop={drop}
            ondragover={event => { if (event.dataTransfer?.types.includes('Files')) event.preventDefault(); }}
            bind:value={draft.content} placeholder="Write Markdown, paste a screenshot or drop an image…"></textarea>
    {/if}
</form>

<style>
    input[type="file"] { display: none; }
    .filters { flex-wrap: wrap; }
    .attach { margin-left: auto; display: inline-flex; align-items: center; gap: .35rem; color: var(--ink); }
    select { color: var(--muted); background: var(--field); padding: .35rem; border: 1px solid var(--line); border-radius: .5rem; }
</style>
