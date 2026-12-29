<script lang="ts">
    import { createEventDispatcher } from "svelte";
    import Textfield from "@smui/textfield";
    import Button from "@smui/button";
    import FormField from "@smui/form-field";
    import Switch from "@smui/switch";
    import { backend } from "../../wailsjs/go/models";
    import type { Draft } from "../utils/Notes";
    import Tags from "./Tags.svelte";

    export let note: backend.Note | undefined = undefined;
    export let busy: boolean;
    const dispatch = createEventDispatcher<{ save: Draft; cancel: void }>();

    // Draft fields are local. Cancelling or failing to save leaves the list unchanged.
    let title = note?.title ?? "";
    let summary = note?.summary ?? "";
    let content = note?.content ?? "";
    let important = note?.important ?? false;
    let tagText = note?.tags.map(tag => tag.name).join(", ") ?? "";
    $: names = [...new Set(tagText.split(",").map(name => name.trim()).filter(Boolean))];
    $: tags = names.map(name => new backend.Tag({ name }));

    function submit() {
        if (!busy) dispatch("save", { title, summary, content, important, tags });
    }
</script>

<form on:submit|preventDefault={submit}>
    <Textfield label="Title" bind:value={title} disabled={busy} />
    <Textfield label="Tags (comma-separated)" bind:value={tagText} disabled={busy} />
    <Tags {tags} />
    <Textfield label="Summary" textarea bind:value={summary} disabled={busy}
        input$maxlength={500} style="height: 100px" />
    <small>{summary.length} / 500</small>
    <FormField align="end">
        <Switch bind:checked={important} disabled={busy} id="note-important" />
        <span slot="label">Important</span>
    </FormField>
    <Textfield label="Content" textarea bind:value={content} disabled={busy} style="height: 300px" />
    <div>
        <Button type="button" disabled={busy} on:click={() => dispatch("cancel")}>Cancel</Button>
        <Button type="submit" disabled={busy} variant="raised">{busy ? "Saving…" : "Save"}</Button>
    </div>
</form>

<style>
    form {
        display: grid;
        gap: 0.8rem;
        grid-template-columns: minmax(0, 1fr);
    }
</style>
