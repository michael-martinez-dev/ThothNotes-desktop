import test from 'node:test';
import assert from 'node:assert/strict';
import { searchNotes, draftFor, parseTags } from '../src/utils/notebook.ts';

const note = { id: 1, title: 'Lunar relay', summary: 'Telemetry', tags: [{ id: 7, name: 'radio' }],
    content: 'Ground station '.repeat(10) + 'reassembles lost fragments', important: true };
const other = { ...note, id: 2, title: 'IPv4 fragments', content: 'MTU' };

test('finds terms across fields and shows context for body matches', () => {
    const results = searchNotes([note, other], '  RADIO   telem LUNAR Fragments ');
    assert.equal(results.length, 1);
    assert.match(results[0].snippet, /lost fragments/);
    assert.deepEqual(searchNotes([note], 'radio potato'), []);
});

test('prioritises title matches and preserves original order on ties or clear', () => {
    const list = [note, other];
    assert.equal(searchNotes(list, 'fragments')[0].note.id, 2);
    for (const query of ['radio', '  ']) {
        assert.deepEqual(searchNotes(list, query).map(row => row.note.id), [1, 2]);
    }
    assert.equal(searchNotes([{ ...note, tags: null }], 'lunar').length, 1);
});

test('editing a draft leaves the saved note intact and deduplicates trimmed tags', () => {
    const draft = draftFor(note);
    draft.content = 'changed';
    assert.match(note.content, /lost fragments/);
    assert.deepEqual(parseTags(draft.tags + ', radio, , RF '), [{id: 0, name:'radio'}, {id: 0, name:'RF'}]);
    assert.deepEqual(parseTags(''), []);
});

test('managed images are searchable by caption, without leaking storage IDs', async () => {
    const { imageMarkdown } = await import('../src/utils/images.ts');
    const id = '12345678'.repeat(8);
    const md = imageMarkdown('Payload map.png', id, 480);
    assert.equal(md, '![Payload map](thoth-asset://' + id + ' "width=480")');
    const imageNote = { ...note, content: md, summary: '' };
    assert.equal(searchNotes([imageNote], 'payload')[0].snippet, 'Payload map');
    assert.deepEqual(searchNotes([imageNote], '12345678'), []);
    assert.equal(imageMarkdown('screen.png', id, 0), '![screen](thoth-asset://' + id + ')');
    assert.equal(imageMarkdown('x](bad)[abc].png', id, 0).split('](').length, 2);
});

test('WebKit image items work without files and never duplicate a paste', async () => {
    const { transferFiles } = await import('../src/utils/images.ts');
    const image = new File(['pixels'], 'snip.png', { type: 'image/png' });
    const text = {kind: 'string', type: 'text/plain'};
    const items = [text, {kind: 'file', getAsFile: () => image}, {kind: 'file', getAsFile: () => null}];
    assert.deepEqual(transferFiles({files: [], items}), [image]);
    assert.deepEqual(transferFiles({files: [image], items}), [image]);
    assert.deepEqual(transferFiles({items: [text]}), []);
    assert.deepEqual(transferFiles(null), []);
});
