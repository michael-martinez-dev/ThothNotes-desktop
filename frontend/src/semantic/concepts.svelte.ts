import { NotesHandler } from '../../bindings/ThothNotes/backend';
import type { semanticClient } from './client';

// Session-only opt-in. Closing the reader does not interrupt the queue.
// Closing the app requires a new opt-in before another local model call.
type Scope = { id: number, model: string };
export const extraction = $state({
    scope: undefined as Scope | undefined,
    target: '',
    model: 'qwen3:4b',
    message: '',
    elapsed: '',
    upToDate: false,
    error: undefined as { id: number, message: string } | undefined,
    revision: 0
});

export function stop() {
    extraction.scope = undefined;
    extraction.target = '';
    extraction.message = '';
    extraction.elapsed = '';
    extraction.upToDate = false;
    extraction.error = undefined;
}

export async function analyze(client: ReturnType<typeof semanticClient>, scope: Scope, signal: AbortSignal) {
    extraction.error = undefined;
    extraction.elapsed = '';
    extraction.upToDate = false;
    let progress = '';
    try {
        while (!signal.aborted) {
            extraction.message = progress + 'Waiting for Ollama…';
            const request = NotesHandler.AnalyzeNext(scope.model, scope.id);
            // Ollama sends the entire result at once. Report elapsed time,
            // never an estimated completion percentage.
            const start = Date.now();
            const timer = setInterval(() => {
                const seconds = Math.max(0, Math.floor((Date.now() - start) / 1000));
                extraction.elapsed = `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`;
            }, 1000);
            const cancel = () => { clearInterval(timer); void request.cancel(); };
            signal.addEventListener('abort', cancel, {once: true});
            const result = await request.finally(() => {
                clearInterval(timer);
                signal.removeEventListener('abort', cancel);
            });
            if (signal.aborted) return;
            extraction.elapsed = '';
            const inputs = result.inputs ?? [];
            if (inputs.length) {
                extraction.message = 'Embedding concepts…';
                await client.saveVectors(inputs, signal);
            }
            if (signal.aborted) return;
            extraction.revision++;
            progress = `${result.completed} of ${result.total} passages checked · `;
            if (result.waiting) {
                extraction.message = 'Waiting for the notebook index…';
                await new Promise(resolve => setTimeout(resolve, 500));
            } else if (result.completed >= result.total && inputs.length < 8) {
                extraction.upToDate = true;
                extraction.message = `Up to date · ${result.total} ${result.total === 1 ? 'passage' : 'passages'} checked`;
                return;
            }
        }
    } catch (error) {
        if (signal.aborted) return;
        extraction.elapsed = '';
        extraction.error = {
            id: scope.id,
            message: String(error).replace(/^.*Bound method returned an error: /, '')
        };
        extraction.message = '';
        extraction.scope = undefined;
        extraction.revision++;
    }
}
