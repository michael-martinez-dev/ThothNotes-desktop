<script lang="ts">
    import List, {
        Item,
        Text,
        PrimaryText,
        SecondaryText,
    } from "@smui/list";
    import { createEventDispatcher } from 'svelte';
    import type { backend } from "../../wailsjs/go/models";

    export let notes: backend.Note[];

    let dispatch = createEventDispatcher();

    function setActive(value: backend.Note) {
        dispatch ("activate", {
            page: value
        });
    }

</script>

<div>
    <div class="head"><h3>Important Notes</h3></div>
    <List
        class="notes-list"
        twoLine
        avatarList
        singleSelection
    >
        {#each notes as item (item.id)}
            <Item
                on:SMUI:action={() => (setActive(item))}
            >
                <Text>
                    <PrimaryText>{item.title}</PrimaryText>
                    <SecondaryText>{item.summary}</SecondaryText>
                </Text>
            </Item>
        {/each}
    </List>
</div>

<style>
    * :global(.demo-list) {
        max-width: 600px;
    }

    .head {
        margin: 0 0 1rem 0;
        text-align: center;
    }
</style>
