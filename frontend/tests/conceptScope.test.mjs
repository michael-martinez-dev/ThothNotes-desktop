import test from 'node:test';
import assert from 'node:assert/strict';
import { conceptPanel, watchedSource } from '../src/utils/conceptScope.ts';

const guitar = { id: 1, title: 'Guitar Practice Routine' };
const packet = { id: 2, title: 'Packet Fragmentation' };
const notes = [guitar, packet];

test('opening another search result never presents a previous watch as current analysis', () => {
    assert.equal(conceptPanel(packet.id, undefined, false), 'idle');
    assert.equal(conceptPanel(packet.id, guitar.id, false), 'running-other');
    assert.equal(conceptPanel(packet.id, guitar.id, true), 'watching-other');
    assert.equal(conceptPanel(packet.id, packet.id, false), 'running');
    assert.equal(conceptPanel(packet.id, packet.id, true), 'watching');
});

test('only replacing or deleting the watched note changes its source', () => {
    const updated = { ...packet, content: 'New passage' };
    const edited = [guitar, updated];
    assert.equal(watchedSource(notes, guitar.id), watchedSource(edited, guitar.id));
    assert.equal(watchedSource(edited, packet.id), updated);
    assert.equal(watchedSource([guitar], packet.id), undefined);
    assert.equal(watchedSource(notes, undefined), undefined);
});

test('the notebook scope follows new notes and covers every reader', () => {
    const imported = [...notes, { id: 3 }];
    assert.equal(watchedSource(imported, 0), imported);
    for (const { id } of imported) {
        assert.equal(conceptPanel(id, 0, false), 'running');
        assert.equal(conceptPanel(id, 0, true), 'watching');
    }
});
