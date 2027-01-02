import wasmURL from 'onnxruntime-web/ort-wasm-simd-threaded.wasm?url';
import EncoderWorker from './encoder.worker?worker&inline';
import type { ModelAssets } from './model';
import { NotesHandler, type EmbeddingInput } from '../../bindings/ThothNotes/backend';

// Fetch through the WebView's own asset origin. The worker receives buffers,
// never a file path or a remote model URL.
async function assets(): Promise<ModelAssets> {
    async function load(name: string) {
        const response = await fetch(name === 'ort.wasm' ? wasmURL : '/semantic/' + name);
        if (!response.ok) throw new Error('Missing local asset ' + name);
        return response;
    }
    const [model, wasm, tokenizer, config] = await Promise.all([
        load('model.onnx').then(r => r.arrayBuffer()), load('ort.wasm').then(r => r.arrayBuffer()),
        load('tokenizer.json').then(r => r.json()), load('tokenizer_config.json').then(r => r.json())
    ]);
    return { model, wasm, tokenizer, config };
}

// Serialize inference calls, allowing a search to run between indexing batches.
export function semanticClient() {
    let worker: Worker | undefined;
    let closed = false;
    let failure: Error | undefined;
    let cancel: ((err: Error) => void) | undefined;
    let queue = Promise.resolve();

    function send(payload: string[] | ModelAssets) {
        return new Promise<number[][]>((resolve, reject) => {
            if (!worker || closed || failure) return reject(failure ?? new Error('Search stopped'));
            cancel = reject;
            worker.onmessage = ({data}) => {
                cancel = undefined;
                if (data.error) reject(new Error(data.error));
                else resolve(data.vectors);
            };
            worker.postMessage(payload, Array.isArray(payload) ? [] : [payload.model, payload.wasm]);
        });
    }

    function embed(texts: string[]) {
        const task = queue.then(async () => {
            if (closed || failure) throw failure ?? new Error('Search stopped');
            if (!worker) {
                const buffers = await assets();
                if (closed) throw new Error('Search stopped');
                worker = new EncoderWorker();
                worker.onerror = e => {
                    failure = new Error(e.message || 'Could not start semantic worker');
                    cancel?.(failure);
                };
                await send(buffers);
            }
            return send(texts);
        });
        queue = task.then(() => {}, error => { failure = error; });
        return task;
    }

    async function saveVectors(inputs: EmbeddingInput[], signal: AbortSignal) {
        const vectors = await embed(inputs.map(input => input.text));
        if (signal.aborted) return;
        await NotesHandler.SaveEmbeddings(inputs.map(({hash}, i) => ({hash, values: vectors[i]})));
    }

    return {
        saveVectors,
        async index(signal: AbortSignal, progress: (count: number) => void) {
            let count = 0;
            while (!signal.aborted) {
                const batch = await NotesHandler.PendingEmbeddings();
                if (signal.aborted) return;
                const inputs = batch.inputs ?? [];
                if (!inputs.length) {
                    if (!batch.indexing) return;
                    await new Promise(resolve => setTimeout(resolve, 400));
                    continue;
                }
                await saveVectors(inputs, signal);
                count += inputs.length;
                if (!signal.aborted) progress(count);
            }
        },
        async search(query: string, important: boolean) {
            const [vector] = await embed([query]);
            return (await NotesHandler.SemanticSearch(vector, important)) ?? [];
        },
        close() {
            closed = true;
            worker?.terminate();
            cancel?.(new Error('Search stopped'));
        }
    };
}
