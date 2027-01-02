// Session-only reading positions. Following a link back to an ancestor
// resumes that visit instead of growing an A → B → A loop.
export type Visit = { id: number, scroll: number, expanded: boolean, discovery: boolean };

export function follow(trail: Visit[], current: Visit, nextID: number) {
    const path = [...trail, current];
    const index = path.findIndex(visit => visit.id === nextID);
    return index < 0
        ? { trail: path, next: { id: nextID, scroll: 0, expanded: false, discovery: false } }
        : { trail: path.slice(0, index), next: path[index] };
}
