// A plain-text caption keeps an imported filename from changing the Markdown.
export function imageMarkdown(name: string, id: string, width: number) {
    const caption = name.replace(/\.[^.]*$/, '').replace(/[^\p{L}\p{N}_ .-]/gu, ' ').trim() || 'Image';
    const size = width ? ' "width=' + width + '"' : '';
    return '![' + caption + '](thoth-asset://' + id + size + ')';
}

export function imageData(file: File): Promise<string> {
    return new Promise((resolve, reject) => {
        if (file.size > 12 * 1024 * 1024) {
            reject(new Error('Each image must be at most 12 MiB.'));
            return;
        }
        const reader = new FileReader();
        reader.onload = () => resolve(String(reader.result).split(',')[1]);
        reader.onerror = () => reject(reader.error);
        reader.readAsDataURL(file);
    });
}

// WebKit sometimes populates only items. Prefer files when both contain
// the same screenshot so a single paste inserts exactly one reference.
export function transferFiles(data: DataTransfer | null): File[] {
    if (data?.files?.length) return Array.from(data.files);
    const files: File[] = [];
    for (const item of Array.from(data?.items ?? [])) {
        const file = item.kind === 'file' && item.getAsFile();
        if (file) files.push(file);
    }
    return files;
}
