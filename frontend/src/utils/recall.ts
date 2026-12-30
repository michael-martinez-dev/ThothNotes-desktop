import type { Note } from '../../bindings/ThothNotes/backend/models';
import type { Draft } from './notebook';

type Subject = Pick<Note, 'title' | 'summary' | 'content' | 'tags'> | Draft;
type Term = { label: string, weight: number };
type Candidate = { note: Note, terms: Map<string, Term>, passages: string[] };
type Evidence = { key: string, label: string, score: number };

const stop = new Set((
    'am an as at be by do he if in is it me my no of on or so to up us we about after again also and are ' +
    'because been before being both but can could did does each for from had has have here how into its ' +
    'just like more most must new not note notes one only other our out over per same should some such ' +
    'than that the their them then there these they this those through two use used using via was were ' +
    'what when where which while will with would you your image pasted screenshot'
).split(' '));

function words(text: string) {
    // Keep short technical terms (IP, RF, C++) and mixed identifiers (IPv4).
    return text.normalize('NFKC').match(/[\p{L}\p{N}]+(?:\+\+|#)?/gu) ?? [];
}

function prose(content: string) {
    return content
        .replace(/!?\[([^\]\n]*)\]\([^\n)]*\)/g, ' $1 ')
        .replace(/(?:thoth-asset|https?):\/\/\S+|\b[a-f0-9]{64}\b/gi, ' ')
        .replace(/^\s*(?:#{1,6}|>|[-*+]\s+(?:\[[ xX]\])?)\s*/gm, '')
        .replace(/[`*]/g, '');
}

function describe(subject: Subject) {
    const terms = new Map<string, Term>();
    const body = prose(subject.content);
    const tags = typeof subject.tags === 'string' ? subject.tags : subject.tags?.map(t => t.name).join(' ');
    function add(text: string, weight: number) {
        for (const label of words(text)) {
            const key = label.toLowerCase();
            if (key.length < 2 || stop.has(key) || /^\d+$/.test(key) || terms.has(key)) continue;
            terms.set(key, { label, weight });
        }
    }
    // Count a term once in its strongest field. Long repeated lists shouldn't dominate.
    add(subject.title, 5);
    add(tags ?? '', 4);
    add(subject.summary, 2);
    add(body, 1);
    return { terms, body };
}

function excerpt(candidate: Candidate, evidence: Evidence[]) {
    const weights = new Map(evidence.map(item => [item.key, item.score]));
    let best = candidate.passages[0] ?? '';
    let bestScore = 0;
    for (const passage of candidate.passages) {
        const unique = new Set(words(passage).map(w => w.toLowerCase()));
        let score = 0;
        for (const word of unique) score += weights.get(word) ?? 0;
        if (score > bestScore) { best = passage; bestScore = score; }
    }
    if (best.length <= 155) return best;
    const lower = best.toLowerCase();
    const hit = evidence.find(item => lower.includes(item.key));
    const start = hit ? Math.max(0, lower.indexOf(hit.key) - 48) : 0;
    return (start ? '…' : '') + best.slice(start, start + 155).trim() + (start + 155 < best.length ? '…' : '');
}

// Build once per saved notebook revision. Each draft query visits only postings
// for terms actually in the draft. No derived information is stored on disk.
export function buildRecall(notes: Note[]) {
    const index = new Map<string, Candidate[]>();
    for (const note of notes) {
        const { terms, body } = describe(note);
        const passages = [note.summary, body].join('\n').split(/\n+|(?<=[.!?])\s+/)
            .map(line => line.trim()).filter(Boolean);
        const candidate = { note, terms, passages };
        for (const key of terms.keys()) {
            const bucket = index.get(key);
            if (bucket) bucket.push(candidate);
            else index.set(key, [candidate]);
        }
    }

    return (subject: Subject, currentID?: number) => {
        const matches = new Map<Candidate, Evidence[]>();
        for (const [key, term] of describe(subject).terms) {
            const bucket = index.get(key);
            if (!bucket) continue;
            const rarity = 1 + Math.log((notes.length + 1) / (bucket.length + 1));
            for (const candidate of bucket) {
                if (candidate.note.id === currentID) continue;
                const prior = candidate.terms.get(key)!;
                const score = rarity * Math.sqrt(term.weight * prior.weight);
                const evidence = matches.get(candidate) ?? [];
                evidence.push({ key, label: prior.label, score });
                matches.set(candidate, evidence);
            }
        }

        return Array.from(matches, ([candidate, evidence]) => {
            evidence.sort((a, b) => b.score - a.score);
            const score = evidence.slice(0, 5).reduce((total, e) => total + e.score, 0);
            return { candidate, evidence, score };
        })
            // One broad tag or coincidental word is too little evidence.
            .filter(item => item.evidence.length >= 2 && item.score >= 3)
            .sort((a, b) => b.score - a.score || b.candidate.note.id - a.candidate.note.id)
            .slice(0, 3)
            .map(({ candidate, evidence }) => ({
                note: candidate.note,
                shared: evidence.slice(0, 3).map(e => e.label),
                excerpt: excerpt(candidate, evidence)
            }));
    };
}
