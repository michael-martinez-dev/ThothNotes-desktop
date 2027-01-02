<script lang="ts">
    import { NotebookTransfer as transfer, type ArchiveReport } from '../../bindings/ThothNotes/backend';

    let { disabled, reload }: { disabled: boolean, reload: () => Promise<void> } = $props();
    let dialog: HTMLDialogElement;
    let preview = $state.raw<ArchiveReport>();
    let busy = $state(false);
    let status = $state('');
    let error = $state('');

    // Android's document provider opens a stream, not a writable path.
    async function mobileSave(name: string) {
        type Bridge = { postMessage: (s: string) => void, onmessage: ((e: MessageEvent) => void) | null };
        const bridge = (window as Window & {thothSave?: Bridge}).thothSave;
        if (!bridge) throw new Error('Update Android System WebView to export notebooks.');
        try {
            return await new Promise<boolean>((resolve, reject) => {
                bridge.onmessage = ({ data }) => {
                    if (data === 'error') reject(new Error('Could not write archive. Try another folder.'));
                    else resolve(data === 'saved');
                };
                bridge.postMessage(name);
            });
        } finally {
            bridge.onmessage = null;
        }
    }

    async function run(action: 'preview' | 'import' | 'export') {
        if (busy) return;
        busy = true;
        error = '';
        preview = undefined;
        status = action === 'export' ? 'Preparing backup…' : action === 'import' ? 'Importing…' : 'Checking archive…';
        try {
            if (action === 'preview') {
                const report = await transfer.Preview();
                if (!report.cancelled) preview = report;
                status = '';
            } else if (action === 'import') {
                const report = await transfer.ImportCopy();
                status = `Added ${report.notes}. Skipped ${report.duplicates} duplicates and ${report.conflicts?.length ?? 0} conflicts.`;
                await reload();
            } else {
                const report = await transfer.Export();
                const saved = !report.cancelled && (!report.mobileFile || await mobileSave(report.mobileFile));
                status = saved ? `Backup saved · ${report.notes} notes · ${report.images} images` : 'Export cancelled.';
            }
        } catch (e) {
            status = '';
            error = String(e);
        } finally {
            if (action === 'export') await transfer.Cancel().catch(() => {});
            busy = false;
        }
    }
</script>

<button class="theme-toggle transfer" aria-label="Import or export notebook" title="Import or export notebook"
    {disabled} onclick={() => { status = error = ''; preview = undefined; dialog.showModal(); }}>
    <svg width="21" height="21" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M2 4h20v4H2zM4 8v12h16V8M10 12h4"/>
    </svg>
</button>
<dialog bind:this={dialog} aria-label="Notebook transfer" oncancel={e => {if (busy) e.preventDefault();}}
    onclose={() => { if (!busy) void transfer.Cancel(); }}>
    <h2>Notebook transfer</h2>
    {#if preview}
        <p><strong>{preview.notes} new notes</strong> · {preview.images} images in archive</p>
        <p>{preview.duplicates} duplicates will be skipped. Existing notes stay unchanged.</p>
        {#if preview.conflicts?.length}
            <strong>Different versions skipped</strong>
            <ul>{#each preview.conflicts as title}<li>{title || 'Untitled'}</li>{/each}</ul>
        {/if}
        <button class="primary" disabled={busy || !preview.notes} onclick={() => run('import')}>Import new notes</button>
    {:else}
        <p>A .thoth backup contains your notes, tags and attached images. Keep it private. The file is unencrypted.</p>
        <button class="primary" disabled={busy} onclick={() => run('export')}>Export notebook</button>
        <button class="quiet" disabled={busy} onclick={() => run('preview')}>Choose .thoth file to import</button>
    {/if}
    {#if status}<p role="status">{status}</p>{/if}
    {#if error}<p role="alert">{error}</p>{/if}
    <button disabled={busy} onclick={() => dialog.close()}>Close</button>
</dialog>
<style>
    .transfer { margin-left: auto; }
    dialog { width: min(92vw, 26rem); max-height: 85vh; }
    h2 { margin: 0 0 .6rem; }
    p, ul { color: var(--muted); overflow-wrap: anywhere; }
    dialog button { width: 100%; margin-top: .55rem; min-height: 44px; }
    [role=status], [role=alert] { margin: .8rem 0 0; color: var(--accent); }
    [role=alert] { color: var(--danger); }
</style>
