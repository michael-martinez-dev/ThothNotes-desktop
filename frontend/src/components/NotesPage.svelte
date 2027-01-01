<script lang="ts">
    import type { Snippet } from 'svelte';
    import Concepts from './Concepts.svelte';
    import Markdown from './Markdown.svelte';
    import type { Note } from '../../bindings/ThothNotes/backend';

    let { note, busy, edit, children }: { note: Note, busy: boolean, edit?: () => void, children?: Snippet } = $props();
    let tags = $derived([...new Set(note.tags?.map(tag => tag.name.trim()).filter(Boolean))]);

    function formatDate(value: string) {
        if (!value || value.startsWith('0001-') || !Number.isFinite(Date.parse(value))) return 'Unknown';
        return new Date(value).toLocaleString();
    }
</script>

<article>
    <div class="actions">
        <h1>{note.title || 'Untitled'}</h1>
        {#if edit}<button class="quiet" onclick={edit} disabled={busy}>Edit</button>{/if}
    </div>
    <div class="dates">
        <span>Created {formatDate(note.created_date)}</span>
        <span>Updated {formatDate(note.updated_date)}</span>
    </div>
    {#if tags.length}
        <div class="tags">{#each tags as name}<span>{name}</span>{/each}</div>
    {/if}
    {#if note.summary}<p class="summary">{note.summary}</p>{/if}
    {@render children?.()}
    {#key note.id}<Concepts {note} />{/key}
    <Markdown content={note.content} />
</article>
