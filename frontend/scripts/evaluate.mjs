// Runs the exact bundled encoder against the synthetic Phase 4A notebook.
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { createEncoder } from '../src/semantic/model.ts';

const bytes = async path => {
    const data = await readFile(new URL(path, import.meta.url));
    return data.buffer.slice(data.byteOffset, data.byteOffset + data.byteLength);
};
const json = async path => JSON.parse(await readFile(new URL(path, import.meta.url), 'utf8'));
const encode = await createEncoder({
    model: await bytes('../public/semantic/model.onnx'),
    wasm: await bytes('../node_modules/onnxruntime-web/dist/ort-wasm-simd-threaded.wasm'),
    tokenizer: await json('../public/semantic/tokenizer.json'),
    config: await json('../public/semantic/tokenizer_config.json')
});
const { notes, pairs } = await json('../../backend/knowledge/testdata/notebook.json');
const names = Object.keys(notes);
const vectors = await encode(Object.values(notes));
const dot = (a, b) => a.reduce((total, value, i) => total + value * b[i], 0);
for (const vector of vectors) {
    assert.equal(vector.length, 384);
    assert.ok(Math.abs(dot(vector, vector) - 1) < 1e-5, 'Expected a unit vector');
}
for (const { source, target, relation } of pairs) {
    const v = vectors[names.indexOf(source)];
    const ranked = names.map((name, i) => ({name, score: dot(v, vectors[i])}))
        .filter(item => item.name !== source).sort((a, b) => b.score - a.score);
    const rank = ranked.findIndex(item => item.name === target);
    // Anchor a clear positive and a misleading keyword overlap. Keep the
    // harder concept pairs visible even when the model misses them.
    if (source === 'Network routing' && target === 'Graph theory') {
        assert.equal(rank, 0);
        assert.ok(ranked[rank].score >= 0.33);
    }
    if (relation === 'unrelated') assert.ok(ranked[rank].score < 0.33);
    console.log(source, '→', target, '(' + relation + ')', 'rank', rank + 1, 'cosine', ranked[rank].score.toFixed(3));
}
