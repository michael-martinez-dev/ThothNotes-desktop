<script lang="ts">
    import type { Draft } from '../utils/notebook';
    import { formatContent } from '../utils/Files';

    let { draft = $bindable(), dirty, busy, save, cancel }: {
        draft: Draft, dirty: boolean, busy: boolean,
        save: () => void, cancel: () => void
    } = $props();
    let preview = $state(false);
</script>

<form onsubmit={e => { e.preventDefault(); save(); }}>
    <div class="actions">
        <span class="status">{dirty ? 'Unsaved changes' : ''}</span>
        <button type="button" class="quiet" disabled={busy} onclick={cancel}>Cancel</button>
        <button type="submit" class="primary" disabled={busy}>{busy ? 'Saving…' : 'Save'} <kbd>Ctrl S</kbd></button>
    </div>
    <label>Title<input id="title" disabled={busy} bind:value={draft.title} placeholder="Untitled" /></label>
    <label>Tags<input disabled={busy} bind:value={draft.tags} placeholder="Separate with commas" /></label>
    <label>Summary<textarea disabled={busy} rows="2" maxlength="500" bind:value={draft.summary}></textarea></label>
    <label class="important"><input type="checkbox" disabled={busy} bind:checked={draft.important} /> Important</label>
    <div class="filters">
        <button type="button" aria-pressed={!preview} onclick={() => preview = false}>Write</button>
        <button type="button" aria-pressed={preview} onclick={() => preview = true}>Preview</button>
        <span>Markdown</span>
    </div>
    {#if preview}
        <div class="markdown preview">
            {#if draft.content}{@html formatContent(draft.content)}{:else}<p>Nothing to preview yet.</p>{/if}
        </div>
    {:else}
        <textarea class="content" aria-label="Content" disabled={busy}
            bind:value={draft.content} placeholder="Write your note in Markdown…"></textarea>
    {/if}
</form>
