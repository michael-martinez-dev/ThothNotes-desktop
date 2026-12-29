import { Marked, Renderer } from '@ts-stack/markdown';
import highlight from 'highlight.js';
import DOMPurify from 'dompurify';

Marked.setOptions({
    renderer: new Renderer(),
    gfm: true,
    tables: true,
    smartLists: true,
    highlight: (code, lang) => {
        if (lang && highlight.getLanguage(lang)) {
            return highlight.highlight(code, { language: lang }).value;
        }
        return highlight.highlight(code, { language: 'plaintext' }).value;
    }
});

export function formatContent(content: string) {
    return DOMPurify.sanitize(Marked.parse(content), { USE_PROFILES: { html: true } });
}
