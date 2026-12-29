<script lang="ts">
    import { formatContent } from "../utils/Files";
    import Button from "@smui/button";
    import Paper, { Subtitle, Content } from "@smui/paper";
    import type { backend } from "../../wailsjs/go/models";
    import NoteForm from "./NoteForm.svelte";
    import Tags from "./Tags.svelte";

    export let note: backend.Note;
    export let busy: boolean;
    let editing = false;

    function formatDate(value: string) {
        // Older edits sometimes saved Go's zero time. The original date is unknown.
        if (!value || value.startsWith("0001-") || !Number.isFinite(Date.parse(value))) {
            return "Unknown";
        }
        return new Date(value).toLocaleString();
    }
</script>

{#if editing}
    <NoteForm {note} {busy} on:save on:cancel={() => editing = false} />
{:else}
    <Paper variant="outlined">
        <Content>
            <Button on:click={() => editing = true} disabled={busy}>Edit</Button>
            <h1>{note.title}</h1>
            <Subtitle>Created: {formatDate(note.created_date)}</Subtitle>
            <Subtitle>Updated: {formatDate(note.updated_date)}</Subtitle>
            <Tags tags={note.tags} />
            <p>{note.summary}</p>
            <hr />
            <div class="markdown">{@html formatContent(note.content)}</div>
        </Content>
    </Paper>
{/if}

<style>
    h1, p, .markdown {
        overflow-wrap: anywhere;
    }
    .markdown :global(pre) {
        overflow-x: auto;
    }
    .markdown :global(li.task-item) {
        list-style: none;
        margin-left: -1.4rem;
        line-height: 1.6;
    }
    .markdown :global(.task-item input[type="checkbox"]) {
        vertical-align: middle;
        margin: 0 0.25rem 0 0;
        width: 1rem;
        height: 1rem;
    }
</style>
