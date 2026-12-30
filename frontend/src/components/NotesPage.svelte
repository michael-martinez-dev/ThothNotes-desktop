<script lang="ts">
    import { formatContent } from '../utils/Files';
    import type { Note } from '../../bindings/ThothNotes/backend';

    let { note, busy, edit }: { note: Note, busy: boolean, edit?: () => void } = $props();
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
    <div class="markdown">{@html formatContent(note.content)}</div>
</article>
