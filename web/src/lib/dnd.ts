export interface DroppedFile {
  file: File;
  relativeDir: string; // e.g. "Photos/2026" or ""
}

interface EntryLike {
  isFile: boolean;
  isDirectory: boolean;
  name: string;
  file?: (cb: (f: File) => void, err?: (e: unknown) => void) => void;
  createReader?: () => { readEntries: (cb: (entries: EntryLike[]) => void, err?: (e: unknown) => void) => void };
}

async function readAllEntries(reader: NonNullable<EntryLike['createReader']> extends () => infer R ? R : never): Promise<EntryLike[]> {
  const results: EntryLike[] = [];
  while (true) {
    const batch = await new Promise<EntryLike[]>((resolve, reject) => {
      reader.readEntries(resolve, reject);
    });
    if (!batch.length) break;
    results.push(...batch);
  }
  return results;
}

async function walkEntry(entry: EntryLike, prefix: string, out: DroppedFile[]): Promise<void> {
  if (entry.isFile && entry.file) {
    const file = await new Promise<File>((resolve, reject) => entry.file!(resolve, reject));
    out.push({ file, relativeDir: prefix });
    return;
  }
  if (entry.isDirectory && entry.createReader) {
    const reader = entry.createReader();
    const children = await readAllEntries(reader);
    const nextPrefix = prefix ? `${prefix}/${entry.name}` : entry.name;
    for (const child of children) {
      await walkEntry(child, nextPrefix, out);
    }
  }
}

/**
 * Extracts files and nested folder structures from a drag-and-drop DataTransfer.
 */
export async function extractDroppedFiles(dt: DataTransfer): Promise<DroppedFile[]> {
  const out: DroppedFile[] = [];
  const items = Array.from(dt.items || []);
  const entries: EntryLike[] = [];

  for (const item of items) {
    const getEntry = (item as DataTransferItem & { webkitGetAsEntry?: () => EntryLike | null }).webkitGetAsEntry;
    if (typeof getEntry === 'function') {
      const entry = getEntry.call(item);
      if (entry) entries.push(entry);
    }
  }

  if (entries.length > 0) {
    for (const entry of entries) {
      await walkEntry(entry, '', out);
    }
    return out;
  }

  for (const file of Array.from(dt.files || [])) {
    out.push({ file, relativeDir: '' });
  }
  return out;
}

/**
 * Extracts files from an <input type="file" webkitdirectory> selection.
 */
export function extractInputFiles(fileList: FileList | null): DroppedFile[] {
  if (!fileList) return [];
  const out: DroppedFile[] = [];
  for (const file of Array.from(fileList)) {
    const rel = (file as File & { webkitRelativePath?: string }).webkitRelativePath || '';
    let relativeDir = '';
    if (rel && rel.includes('/')) {
      const parts = rel.split('/');
      parts.pop();
      relativeDir = parts.join('/');
    }
    out.push({ file, relativeDir });
  }
  return out;
}
