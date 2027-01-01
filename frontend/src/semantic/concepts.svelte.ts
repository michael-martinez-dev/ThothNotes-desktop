import { NotesHandler } from '../../bindings/ThothNotes/backend';
import type { semanticClient } from './client';

// Session-only opt-in. Closing the reader does not interrupt the queue.
// Closing the app requires a new opt-in before another local model call.
type Scope = { id: number, model: string };
export const extraction = $state({
    scope: undefined as Scope | undefined,
    model: 'qwen3:4b',
    message: '',
    error: '',
    revision: 0
});

export function stop() {
    extraction.scope = undefined;
    extraction.message = '';
    extraction.error = '';
}

export async function analyze(client: ReturnType<typeof semanticClient>, scope: Scope, signal: AbortSignal) {
    extraction.error = '';
    extraction.message = 'Checking local Ollama…';
    try {
        while (!signal.aborted) {
            const request = NotesHandler.AnalyzeNext(scope.model, scope.id);
            const cancel = () => { void request.cancel(); };
            signal.addEventListener('abort', cancel, {once: true});
            const result = await request.finally(() => signal.removeEventListener('abort', cancel));
            if (signal.aborted) return;
            const inputs = result.inputs ?? [];
            if (inputs.length) await client.saveVectors(inputs, signal);
            if (signal.aborted) return;
            extraction.revision++;
            extraction.message = `Concepts · ${result.completed} of ${result.total} passages`;
            if (result.waiting) {
                await new Promise(resolve => setTimeout(resolve, 500));
            } else if (result.completed >= result.total && inputs.length < 8) {
                extraction.message = `Up to date · ${result.total} passages checked`;
                return;
            }
        }
    } catch (error) {
        if (signal.aborted) return;
        extraction.error = String(error).replace(/^.*Bound method returned an error: /, '');
        extraction.message = '';
        extraction.scope = undefined;
        extraction.revision++;
    }
}
