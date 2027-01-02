import test from 'node:test';
import assert from 'node:assert/strict';
import { follow } from '../src/utils/navigation.ts';

const a = { id: 1, scroll: 127, expanded: true, discovery: false };
const b = { id: 2, scroll: 32, expanded: false, discovery: true };
const c = { id: 3, scroll: 11, expanded: false, discovery: false };

test('Recall and Discovery save prior reading positions and start a fresh note collapsed', () => {
    const trail = [a];
    assert.deepEqual(follow(trail, b, 3), {
        trail: [a, b], next: { id: 3, scroll: 0, expanded: false, discovery: false }
    });
    assert.deepEqual(trail, [a]);
});

test('following an earlier note restores its position and independent panels without a cycle', () => {
    assert.deepEqual(follow([a, b], c, 2), { trail: [a], next: b });
    assert.deepEqual(follow([a, b], c, 1), { trail: [], next: a });
});
