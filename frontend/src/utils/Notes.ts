import {
    CreateNoteWithTags, UpdateNoteByID, DeleteNoteByID, GetNotes, GetNoteByID
} from '../../wailsjs/go/backend/NotesHandler';
import type { backend } from '../../wailsjs/go/models';

export type Draft = Pick<backend.Note, 'title' | 'summary' | 'content' | 'important' | 'tags'>;

export { GetNotes as getNotes, GetNoteByID as getNote, DeleteNoteByID as deleteNote };

export function addNote(note: Draft) {
    return CreateNoteWithTags(note.title, note.summary, note.content, note.important, note.tags);
}

export function updateNote(id: number, note: Draft) {
    return UpdateNoteByID(id, note.title, note.summary, note.content, note.important, note.tags);
}
