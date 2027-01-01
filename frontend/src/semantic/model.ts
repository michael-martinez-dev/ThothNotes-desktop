import * as ort from 'onnxruntime-web/wasm';
import { Tokenizer } from '@huggingface/tokenizers';

export type ModelAssets = {
    model: ArrayBuffer;
    wasm: ArrayBuffer;
    tokenizer: object;
    config: object;
};

// Keep preprocessing in one place for the application and the offline evaluator.
// Bump indexVersion and semanticModel in Go when the vector space changes.
export async function createEncoder(assets: ModelAssets) {
    ort.env.wasm.numThreads = 1;
    ort.env.wasm.wasmBinary = assets.wasm;
    const session = await ort.InferenceSession.create(new Uint8Array(assets.model), {executionProviders: ['wasm']});
    const tokenizer = new Tokenizer(assets.tokenizer, assets.config);
    return async (texts: string[]) => {
        const vectors: number[][] = [];
        // One sequence per inference keeps memory bounded on phones and avoids
        // padding short sentences to the size of the longest passage.
        for (const text of texts) {
            const { ids } = tokenizer.encode(text, { truncation: true, max_length: 256 });
            const tensor = (data: bigint[]) => new ort.Tensor('int64', BigInt64Array.from(data), [1, ids.length]);
            const feeds = {
                input_ids: tensor(ids.map(BigInt)),
                attention_mask: tensor(ids.map(() => 1n)),
                token_type_ids: tensor(ids.map(() => 0n))
            };
            const output = await session.run(feeds);
            try {
                const hidden = output[session.outputNames[0]];
                if (hidden.type !== 'float32' || hidden.dims.join() !== [1, ids.length, 384].join()) {
                    throw new Error('Unexpected MiniLM output');
                }
                // Mean pooling without padding, followed by L2 normalization.
                const values = hidden.data as Float32Array;
                const pooled = new Array<number>(384).fill(0);
                for (let i = 0; i < values.length; i++) pooled[i % 384] += values[i] / ids.length;
                const norm = Math.hypot(...pooled);
                if (!Number.isFinite(norm) || !norm) throw new Error('Invalid MiniLM vector');
                vectors.push(pooled.map(v => v / norm));
            } finally {
                for (const tensor of Object.values(output)) tensor.dispose();
            }
        }
        return vectors;
    };
}
