import type { Note } from '../../bindings/ThothNotes/backend/models';

// The editor replaces just the saved note. A single-note watch keeps the
// same reference when another note changes, so it won't restart inference.
export function watchedSource(notes: Note[], scopeID?: number) {
    if (scopeID === undefined) return undefined;
    return scopeID === 0 ? notes : notes.find(note => note.id === scopeID);
}

export function conceptPanel(noteID: number, scopeID: number | undefined, upToDate: boolean) {
    if (scopeID === undefined) return 'idle';
    if (scopeID !== 0 && scopeID !== noteID) {
        return upToDate ? 'watching-other' : 'running-other';
    }
    return upToDate ? 'watching' : 'running';
}
