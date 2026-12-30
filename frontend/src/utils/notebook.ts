import type { Note } from '../../bindings/ThothNotes/backend/models';

export function draftFor(note?: Note) {
    return {
        title: note?.title ?? '',
        tags: note?.tags?.map(tag => tag.name).join(', ') ?? '',
        important: note?.important ?? false,
        summary: note?.summary ?? '',
        content: note?.content ?? ''
    };
}

export type Draft = ReturnType<typeof draftFor>;

export function parseTags(raw: string) {
    return [...new Set(raw.split(',').map(name => name.trim()).filter(Boolean))]
        .map(name => ({ id: 0, name }));
}

function excerpt(value: string, terms: string[]) {
    const text = value.replace(/\s+/g, ' ').trim();
    const lower = text.toLowerCase();
    const match = terms.find(term => lower.includes(term));
    const start = match ? Math.max(0, lower.indexOf(match) - 14) : 0;
    return (start ? '…' : '') + text.slice(start, start + 110) + (text.length > start + 110 ? '…' : '');
}

// All terms must appear, but each can match a different field.
// Preserve the database's newest-first ordering for equal scores.
export function searchNotes(notes: Note[], query: string) {
    const terms = [...new Set(query.toLowerCase().split(/\s+/).filter(Boolean))];
    return notes.flatMap(note => {
        const tags = note.tags?.map(tag => tag.name).join(', ') ?? '';
        const body = searchableBody(note.content);
        const fields = [note.title, tags, note.summary, body];
        if (!terms.length) return [{ note, score: 0, snippet: excerpt(note.summary || body, []) }];
        const lower = fields.map(field => field.toLowerCase());
        let score = 0;
        let lastField = 0;
        for (const term of terms) {
            const index = lower.findIndex(field => field.includes(term));
            if (index === -1) return [];
            score += fields.length - index;
            lastField = Math.max(lastField, index);
        }
        const detail = lastField ? fields[lastField] : note.summary || tags || body;
        return [{ note, score, snippet: excerpt(detail, terms) }];
    }).sort((a, b) => b.score - a.score);
}

// Keep captions searchable without filling results with opaque image IDs.
export function searchableBody(text: string) {
    return text.replace(/!\[([^\]\n]*)\]\(thoth-asset:\/\/[a-f0-9]{64}(?: "width=\d+")?\)/g, '$1');
}
