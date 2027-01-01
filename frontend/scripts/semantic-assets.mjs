// Build-time only. Vite copies this directory into the embedded Wails assets.
import { createHash } from 'node:crypto';
import { copyFile, mkdir, readFile, writeFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { join } from 'node:path';
import * as http from 'node:http';

http.setGlobalProxyFromEnv?.();

const dir = fileURLToPath(new URL('../public/semantic/', import.meta.url));
const revision = '1110a243fdf4706b3f48f1d95db1a4f5529b4d41';
const root = 'https://huggingface.co/sentence-transformers/all-MiniLM-L6-v2/resolve/' + revision + '/';
const files = [
    ['onnx/model_quint8_avx2.onnx', 'model.onnx', 'b941bf19f1f1283680f449fa6a7336bb5600bdcd5f84d10ddc5cd72218a0fd21'],
    ['tokenizer.json', 'tokenizer.json', 'be50c3628f2bf5bb5e3a7f17b1f74611b2561a3a27eeab05e5aa30f411572037'],
    ['tokenizer_config.json', 'tokenizer_config.json', 'acb92769e8195aabd29b7b2137a9e6d6e25c476a4f15aa4355c233426c61576b']
];
await mkdir(dir, { recursive: true });
for (const [path, name, expected] of files) {
    const target = join(dir, name);
    const valid = data => createHash('sha256').update(data).digest('hex') === expected;
    const cached = await readFile(target).catch(() => null);
    if (cached && valid(cached)) continue;
    let bytes;
    if (process.env.THOTH_MODEL_DIR) {
        bytes = await readFile(join(process.env.THOTH_MODEL_DIR, name));
    } else {
        console.log('Fetching MiniLM ' + name);
        const response = await fetch(root + path, {signal: AbortSignal.timeout(180000)});
        if (!response.ok) throw new Error(name + ' download failed (HTTP ' + response.status + ')');
        bytes = new Uint8Array(await response.arrayBuffer());
    }
    if (!valid(bytes)) throw new Error('MiniLM checksum mismatch for ' + name);
    await writeFile(target, bytes);
}
await copyFile(new URL('../node_modules/@huggingface/tokenizers/LICENSE', import.meta.url),
    join(dir, 'Apache-2.0.txt'));
