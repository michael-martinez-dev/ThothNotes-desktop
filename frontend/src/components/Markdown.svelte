<script lang="ts">
    import { formatContent } from '../utils/Files';
    let { content, preview = false }: { content: string, preview?: boolean } = $props();
    let viewer: HTMLDialogElement;
    let image = $state<{ src: string, alt: string }>();

    // Rendered Markdown is replaced on every edit. Delegate events to its container.
    function imageEvents(node: HTMLElement) {
        function open(event: MouseEvent) {
            if (!(event.target instanceof Element)) return;
            const img = event.target.closest('button.notebook-image')?.querySelector('img');
            if (!img) return;
            event.preventDefault();
            image = { src: img.src, alt: img.alt };
            viewer.showModal();
        }

        function missing(event: Event) {
            const img = event.target;
            if (!(img instanceof HTMLImageElement)) return;
            const button = img.closest('button.notebook-image');
            if (button) button.replaceWith(document.createTextNode('Image unavailable — ' + img.alt));
        }

        node.addEventListener('click', open);
        node.addEventListener('error', missing, true);
        return () => {
            node.removeEventListener('click', open);
            node.removeEventListener('error', missing, true);
        };
    }
</script>

<div class={['markdown', {preview}]} {@attach imageEvents}>
    {#if content}{@html formatContent(content)}{:else if preview}<p>Nothing to preview yet.</p>{/if}
</div>
<dialog bind:this={viewer} class="viewer" aria-label="Image viewer" onclose={() => image = undefined}>
    <div class="actions">
        <strong>{image?.alt}</strong>
        <button type="button" class="quiet" onclick={() => viewer.close()}>Close</button>
    </div>
    {#if image}<img src={image.src} alt={image.alt} />{/if}
</dialog>

<style>
    .markdown :global(button.notebook-image) {
        max-width: 100%;
        padding: 0;
        cursor: zoom-in;
        vertical-align: middle;
        overflow: hidden;
    }
    .markdown :global(.notebook-image img) { display: block; height: auto; }
    .viewer { max-width: 96vw; max-height: 96vh; padding: 1rem; }
    .viewer .actions { justify-content: space-between; margin-bottom: .75rem; }
    .viewer img { display: block; max-width: 90vw; max-height: 78vh; object-fit: contain; }
</style>
