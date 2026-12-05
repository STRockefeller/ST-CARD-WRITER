import type { CardProject } from './types';

const own = (value: object, key: string) => Object.prototype.hasOwnProperty.call(value, key);
export const pointer = (parts: string[]) => '/' + parts.map(p => p.replace(/~/g, '~0').replace(/\//g, '~1')).join('/');
export function mvuPathParts(path: string): string[] {
  if (!path.startsWith('/')) {
    if (!path || path.split('.').some(p => !p.trim())) throw new Error('Invalid variable path.');
    return path.split('.').map(p => p.trim());
  }
  return path.slice(1).split('/').map(p => {
    if (/~(?![01])/u.test(p)) throw new Error('Invalid JSON Pointer escape.');
    return p.replace(/~1/g, '/').replace(/~0/g, '~');
  });
}
export function hasMvuPath(root: Record<string, unknown>, path: string) {
  let current: unknown = root;
  for (const part of mvuPathParts(path)) {
    if (!current || typeof current !== 'object' || !own(current, part)) return false;
    current = (current as Record<string, unknown>)[part];
  }
  return true;
}
export function setMvuPath(root: Record<string, unknown>, path: string, value: unknown) {
  const parts = mvuPathParts(path);
  let current = root;
  for (const part of parts.slice(0, -1)) {
    if (!own(current, part)) Object.defineProperty(current, part, { value: {}, enumerable: true, writable: true, configurable: true });
    const child = current[part];
    if (!child || typeof child !== 'object' || Array.isArray(child)) throw new Error('Variable path overlaps an existing value.');
    current = child as Record<string, unknown>;
  }
  Object.defineProperty(current, parts[parts.length - 1], { value, enumerable: true, writable: true, configurable: true });
}
export function deleteMvuPath(root: Record<string, unknown>, path: string) {
  const parts = mvuPathParts(path);
  const walk = (current: Record<string, unknown>, index: number): boolean => {
    const key = parts[index];
    if (!own(current, key)) return false;
    if (index === parts.length - 1) delete current[key];
    else if (current[key] && typeof current[key] === 'object' && !Array.isArray(current[key])) {
      if (walk(current[key] as Record<string, unknown>, index + 1)) delete current[key];
    }
    return Object.keys(current).length === 0;
  };
  walk(root, 0);
}
export function flattenMvuVariables(value: Record<string, unknown>) {
  const rows: Array<{ path: string; type: string; preview: string; editValue: string }> = [];
  const visit = (current: unknown, parts: string[]) => {
    if (current && typeof current === 'object' && !Array.isArray(current) && Object.keys(current).length) {
      Object.entries(current).forEach(([key, child]) => visit(child, [...parts, key]));
      return;
    }
    if (!parts.length) return;
    const type = Array.isArray(current) ? 'array' : current === null ? 'null' : typeof current;
    const serialized = JSON.stringify(current);
    rows.push({ path: pointer(parts), type, editValue: type === 'string' ? String(current) : serialized,
      preview: serialized.length > 80 ? serialized.slice(0, 77) + '...' : serialized });
  };
  visit(value, []);
  return rows;
}
export function parseMvuValue(type: string, raw: string): unknown {
  if (type === 'string') return raw;
  if (type === 'null') return null;
  const value: unknown = JSON.parse(raw);
  const actual = Array.isArray(value) ? 'array' : value === null ? 'null' : typeof value;
  if (actual !== type || (type === 'number' && !Number.isFinite(value))) throw new Error(`Expected ${type}.`);
  return value;
}
export function renameMvuValue(root: Record<string, unknown>, oldPath: string, newPath: string, value: unknown) {
  const from = pointer(mvuPathParts(oldPath));
  const to = pointer(mvuPathParts(newPath));
  if (from !== to && (hasMvuPath(root, to) || to.startsWith(from + '/') || from.startsWith(to + '/'))) {
    throw new Error('Variable path already exists or overlaps the original path.');
  }
  const next = structuredClone(root);
  deleteMvuPath(next, from);
  setMvuPath(next, to, value);
  return next;
}

export function isInitial(entry: CardProject['lorebook']['entries'][number]) {
  return /\[initvar\]|\[initialvariables\]/i.test(entry.comment)
    || (entry.extensions?.st_card_writer as { kind?: string })?.kind === 'mvu_initial_variables';
}
export const projectFingerprint = (p: CardProject) => JSON.stringify([p.id, p.card, p.lorebook, p.settings]);
export type ReferenceChange = { location: string; before: string; after: string; certain: boolean; selected: boolean; entryId?: number; key: string; index?: number };
export type VariableChange = { from: string; to?: string };
export function structuralChanges(before: Record<string, unknown>, after: Record<string, unknown>): VariableChange[] {
  const paths = (root: Record<string, unknown>) => {
    const result: Array<{ path: string; value: unknown }> = [];
    const walk = (value: unknown, parts: string[]) => {
      if (parts.length) result.push({ path: pointer(parts), value });
      if (value && typeof value === 'object' && !Array.isArray(value)) Object.entries(value).forEach(([k, v]) => walk(v, [...parts, k]));
    };
    walk(root, []);
    return result;
  };
  const old = paths(before), next = paths(after);
  const minimal = (items: typeof old) => items.filter(item => !items.some(parent => item.path.startsWith(parent.path + '/')));
  const added = minimal(next.filter(n => !old.some(o => o.path === n.path)));
  const removed = minimal(old.filter(o => !next.some(n => n.path === o.path)));
  return removed.map(o => ({ from: o.path, to: removed.length === 1 && added.length === 1 && JSON.stringify(o.value) === JSON.stringify(added[0].value) ? added[0].path : undefined }));
}
export function scanReferences(project: CardProject, changes: VariableChange[]): ReferenceChange[] {
  const result: ReferenceChange[] = [];
  const inspect = (text: string, location: string, key: string, entryId?: number, index?: number) => {
    // Generated contracts are rebuilt after applying the candidate.
    const clean = text.replace(/<!-- ST_CARD_WRITER_MVU_TYPES_START -->[\s\S]*?<!-- ST_CARD_WRITER_MVU_TYPES_END -->/g, '');
    let after = text, matched = false, certain = false;
    for (const change of changes) {
      const parts = mvuPathParts(change.from);
      const dotSafe = parts.every(p => /^[\p{L}\p{N}_$]+$/u.test(p));
      const forms = [change.from, ...(dotSafe ? ['stat_data.' + parts.join('.'), ...(parts.length > 1 ? [parts.join('.')] : [])] : [])];
      for (const form of forms) {
        const escaped = form.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
        const pattern = new RegExp(`(?<![\\p{L}\\p{N}_$~/.])${escaped}(?![\\p{L}\\p{N}_$~])`, 'gu');
        if (!pattern.test(clean)) continue;
        matched = true;
        const canReplace = change.to && (form.startsWith('/') || mvuPathParts(change.to).every(p => /^[\p{L}\p{N}_$]+$/u.test(p)));
        const replacement = canReplace && change.to ? (form.startsWith('/') ? change.to : (form.startsWith('stat_data.') ? 'stat_data.' : '') + mvuPathParts(change.to).join('.')) : undefined;
        if (replacement) { after = after.replace(pattern, () => replacement); certain = true; }
      }
      if (parts[parts.length - 1] && clean.includes(parts[parts.length - 1])) matched = true;
    }
    if (matched) result.push({ location, key, entryId, index, before: text, after, certain, selected: certain && after !== text });
  };
  for (const [key, value] of Object.entries(project.card.data)) {
    if (typeof value === 'string') inspect(value, `card.${key}`, key);
    if (key === 'alternate_greetings' && Array.isArray(value)) value.forEach((v, index) => inspect(v, `card.${key}[${index}]`, key, undefined, index));
  }
  project.lorebook.entries.filter(e => !isInitial(e)).forEach(e => inspect(e.content, `${e.comment} (#${e.id})`, 'content', e.id));
  return result;
}
export function applyReferences(project: CardProject, refs: ReferenceChange[]) {
  for (const ref of refs.filter(r => r.selected)) {
    if (ref.entryId !== undefined) {
      const entry = project.lorebook.entries.find(e => e.id === ref.entryId);
      if (!entry || entry.content !== ref.before) throw new Error('Reference changed. Refresh preview.');
      entry.content = ref.after;
    } else if (ref.index !== undefined) {
      if (project.card.data.alternate_greetings[ref.index] !== ref.before) throw new Error('Reference changed. Refresh preview.');
      project.card.data.alternate_greetings[ref.index] = ref.after;
    } else {
      const data = project.card.data as unknown as Record<string, unknown>;
      if (data[ref.key] !== ref.before) throw new Error('Reference changed. Refresh preview.');
      data[ref.key] = ref.after;
    }
  }
}
