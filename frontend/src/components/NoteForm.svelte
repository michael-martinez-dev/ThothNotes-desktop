<script lang="ts">
    import type { Draft } from '../utils/notebook';
    import { Events } from '@wailsio/runtime';
    import { onMount, tick } from 'svelte';
    import { NotesHandler } from '../../bindings/ThothNotes/backend';
    import { imageData, imageMarkdown, transferFiles } from '../utils/images';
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

    type ImageResult = {name: string, id: string, error?: string};
    let windowsClipboard = $state(false);
    let pasteTimer: ReturnType<typeof setTimeout> | undefined;

    onMount(() => {
        void NotesHandler.WindowsClipboardAvailable().then(enabled => { windowsClipboard = enabled; }).catch(() => {});
        const off = Events.On('thoth:image-drop', ({data}) => {
            void insert(() => NotesHandler.StageDroppedImages(data));
        });
        return () => { off(); clearTimeout(pasteTimer); };
    });

    async function insert(stage: () => Promise<ImageResult[] | null>) {
        if (busy || preview || !editor || document.querySelector('dialog[open]')) return;
        const { selectionStart, selectionEnd } = editor;
        imageError = '';
        importing = busy = true;
        try {
            const results = await stage() ?? [];
            const links = results.filter(r => r.id).map(r => imageMarkdown(r.name, r.id, width));
            imageError = results.filter(r => r.error).map(r => r.name + ' — ' + r.error).join(' · ');
            if (links.length) {
                editor.setRangeText(links.join('\n') + '\n', selectionStart, selectionEnd, 'end');
                draft.content = editor.value;
            }
        } catch (err) {
            imageError = String(err);
        } finally {
            importing = busy = false;
            await tick();
            editor?.focus();
        }
    }

    function attach(files: File[]) {
        if (!files.length) return;
        void insert(async () => {
            const results: ImageResult[] = [];
            for (const file of files) {
                const name = file.name || 'Image';
                try {
                    results.push({name, id: await NotesHandler.StageImage(name, await imageData(file))});
                } catch (err) {
                    results.push({name, id: '', error: String(err)});
                }
            }
            return results;
        });
    }

    function pasteWindowsImage() {
        clearTimeout(pasteTimer);
        void insert(async () => [{name: 'Pasted image', id: await NotesHandler.StageClipboardImage()}]);
    }

    function pasteShortcut(event: KeyboardEvent) {
        if (!windowsClipboard || !event.isTrusted || !event.ctrlKey || event.altKey ||
            event.key.toLowerCase() !== 'v' || event.repeat) return;
        // Let normal paste win. WebKit can omit the paste event altogether
        // when the Windows clipboard has pixels but no text.
        clearTimeout(pasteTimer);
        const target = editor;
        pasteTimer = setTimeout(() => {
            if (target === editor && document.activeElement === target) pasteWindowsImage();
        }, 200);
    }

    function paste(event: ClipboardEvent) {
        clearTimeout(pasteTimer);
        const data = event.clipboardData;
        const files = transferFiles(data);
        if (files.length) {
            event.preventDefault();
            attach(files);
        } else if (windowsClipboard && event.isTrusted && !data?.getData('text/plain')) {
            event.preventDefault();
            pasteWindowsImage();
        }
    }

    function drop(event: DragEvent) {
        const files = transferFiles(event.dataTransfer);
        if (!files.length) return;
        event.preventDefault();
        // The browser already gave us the files. Skip Wails' second pass
        // on Windows. GTK instead sends a native window event.
        event.stopPropagation();
        editor?.classList.remove('file-drop-target-active');
        attach(files);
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
            {#if windowsClipboard}
                <button type="button" class="quiet" disabled={busy} onclick={pasteWindowsImage}
                    title="Paste a screenshot or one image copied with Ctrl+C in Windows File Explorer">Paste image</button>
            {/if}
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
        <textarea id="note-body" data-file-drop-target class="content" aria-label="Content" disabled={busy} bind:this={editor}
            onkeydown={pasteShortcut} onpaste={paste} ondropcapture={drop}
            ondragover={event => { if (event.dataTransfer?.types.includes('Files')) event.preventDefault(); }}
            bind:value={draft.content}
            placeholder={windowsClipboard
                ? 'Write Markdown, paste a screenshot or use Add image…'
                : 'Write Markdown, paste a screenshot or drop an image…'}></textarea>
    {/if}
</form>

<style>
    textarea:global(.file-drop-target-active) { outline: 2px dashed currentColor; outline-offset: -5px; }
    input[type="file"] { display: none; }
    .filters { flex-wrap: wrap; }
    .attach { margin-left: auto; display: inline-flex; align-items: center; gap: .35rem; color: var(--ink); }
    select { color: var(--muted); background: var(--field); padding: .35rem; border: 1px solid var(--line); border-radius: .5rem; }
</style>
