import test from 'node:test';
import assert from 'node:assert/strict';
import { buildRecall } from '../src/utils/recall.ts';

function note(id, title, content = '', tags = []) {
    return {id, title, summary: '', content, tags: tags.map(name => ({name}))};
}
const draft = (content, tags = '') => ({title: '', summary: '', content, tags});
const prior = note(1, 'IPv4 fragmentation', 'Start with the headers. Reassembly uses fragment offsets.', ['networking']);
const receiver = note(2, 'Ground station', 'The receiver handles IPv4 fragmentation and reassembly.', ['networking']);

test('ranks title evidence above body mentions, with a relevant verbatim passage', () => {
    const find = buildRecall([receiver, prior]);
    const results = find(draft('How does IPV4 fragmentation affect reassembly?'));
    assert.deepEqual(results.map(r => r.note.id), [1, 2]);
    assert.deepEqual(results[0].shared, ['IPv4', 'fragmentation', 'Reassembly']);
    assert.equal(results[0].excerpt, 'Reassembly uses fragment offsets.');
});

test('ignores filler, a single broad tag, repetition, partial words and empty drafts', () => {
    const find = buildRecall([note(1, 'Transport', 'At the transport layer.', ['Networking'])]);
    for (const query of [draft('At the receiver', 'networking'), draft('layer layer layer'),
        draft('transportation layers'), draft('')]) assert.deepEqual(find(query), []);
});

test('uses summaries and tags across fields, without suggesting the note being edited', () => {
    const original = {...note(4, 'Relay', '', ['Telemetry']), summary:'Redundant downlink paths.'};
    const find = buildRecall([original]);
    const query = draft('Downlink', 'telemetry, telemetry');
    assert.equal(find(query)[0].excerpt, original.summary);
    assert.deepEqual(find(query, 4), []);
    assert.deepEqual(find(original, 4), []);
});

test('uses image captions without treating Markdown destinations, hashes or widths as evidence', () => {
    const hash = 'ab'.repeat(32);
    const image = '![Polar relay](thoth-asset://' + hash + ' "width=480")';
    const find = buildRecall([note(1,'Polar relay',image)]);
    assert.deepEqual(find(draft(image))[0].shared, ['Polar','relay']);
    assert.deepEqual(find(draft(image.replace('Polar relay','Pasted image'))), []);
    assert.deepEqual(find(draft('[Read](https://example.org/polar/relay)')), []);
});

test('caps ties at three, handles null tags and reflects deletion on rebuild', () => {
    const notes = [2,4,1,3].map(id => ({...note(id, 'C++ socket buffer'), tags: null}));
    const query = draft('C++ socket buffer');
    assert.deepEqual(buildRecall(notes)(query).map(r=>r.note.id), [4,3,2]);
    assert.deepEqual(buildRecall(notes.filter(n => n.id !== 4))(query).map(r=>r.note.id), [3,2,1]);
    assert.deepEqual(buildRecall([])(query), []);
});
