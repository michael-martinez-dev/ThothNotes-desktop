import { createEncoder, type ModelAssets } from './model';

let encoder: Awaited<ReturnType<typeof createEncoder>>;
self.onmessage = async ({ data }: MessageEvent<ModelAssets | string[]>) => {
    try {
        if (Array.isArray(data)) {
            self.postMessage({ vectors: await encoder(data) });
        } else {
            encoder = await createEncoder(data);
            self.postMessage({ vectors: [] });
        }
    } catch (error) {
        self.postMessage({ error: String(error) });
    }
};
