import { Marked, Renderer } from '@ts-stack/markdown';
import highlight from 'highlight.js';
import DOMPurify from 'dompurify';

class NoteRenderer extends Renderer {
    image(href: string, title: string, text: string) {
        const asset = /^thoth-asset:\/\/([a-f0-9]{64})$/.exec(href);
        if (!asset) return super.image(href, title, text);
        const width = /^width=([1-9]\d{0,3})$/.exec(title)?.[1];
        const size = width ? ` width="${width}"` : '';
        // Only the internal, hash-addressed route is allowed through the sanitizer.
        // The Markdown parser has already escaped the alt text.
        return `<button type="button" class="notebook-image" title="Enlarge image"><img src="/thoth-images/${asset[1]}" alt="${text || 'Image'}"${size}></button>`;
    }

    listitem(text: string) {
        // Loose lists wrap the first line in a paragraph.
        const task = /^(<p>)?\[([ xX]?)\](?:[ \t]+|$)/.exec(text);
        if (!task) return super.listitem(text);
        const checked = task[2].toLowerCase() === 'x' ? ' checked' : '';
        return `<li class="task-item">${task[1] || ''}<input type="checkbox" disabled${checked}> ${text.slice(task[0].length)}</li>\n`;
    }
}

Marked.setOptions({
    renderer: new NoteRenderer(),
    gfm: true,
    breaks: true,
    tables: true,
    smartLists: true,
    highlight: (code, lang) => {
        if (lang && highlight.getLanguage(lang)) {
            return highlight.highlight(code, { language: lang }).value;
        }
        return highlight.highlight(code, { language: 'plaintext' }).value;
    }
});

// Accept compact "-[x]" and "-[]" bullets outside code, only during preview.
function expandTaskBullets(content: string) {
    let fence = '';
    return content.split(/\r?\n/).map(line => {
        const marker = /^ {0,3}(`{3,}|~{3,})/.exec(line)?.[1];
        if (fence) {
            if (marker?.startsWith(fence) && line.trim() === marker) fence = '';
            return line;
        }
        if (marker) fence = marker;
        return line.replace(/^( {0,3}-)(?=\[[ xX]?\](?:[ \t]|$))/, '$1 ');
    }).join('\n');
}

export function formatContent(content: string) {
    const html = Marked.parse(expandTaskBullets(content));
    return DOMPurify.sanitize(html, { USE_PROFILES: { html: true } });
}
