/**
 * Shared filter/sort/format helpers for the ISO pickers (Change ISO,
 * Add Disk → CDROM). Sorting must never throw on partially-known
 * entries: missing names sink to the bottom, missing mtime sorts as 0.
 *
 * @typedef {{ path?: string, name?: string, size?: number, modified?: number, pool?: string }} IsoEntry
 */

/**
 * @param {IsoEntry[]} isos
 * @param {{ query?: string, sort?: 'name_asc'|'name_desc'|'date_desc'|'date_asc' }} opts
 * @returns {IsoEntry[]}
 */
export function filterSortIsos(isos, { query = '', sort = 'name_asc' } = {}) {
  const q = String(query || '')
    .trim()
    .toLowerCase();
  let list = Array.isArray(isos) ? isos.slice() : [];
  if (q) {
    list = list.filter(
      (iso) =>
        String(iso?.name || '')
          .toLowerCase()
          .includes(q) ||
        String(iso?.pool || '')
          .toLowerCase()
          .includes(q) ||
        String(iso?.dir || '')
          .toLowerCase()
          .includes(q)
    );
  }
  const name = (iso) => String(iso?.name || '').toLowerCase();
  const modified = (iso) => Number(iso?.modified) || 0;
  switch (sort) {
    case 'name_desc':
      list.sort((a, b) => name(b).localeCompare(name(a)));
      break;
    case 'date_desc':
      list.sort((a, b) => modified(b) - modified(a) || name(a).localeCompare(name(b)));
      break;
    case 'date_asc':
      list.sort((a, b) => modified(a) - modified(b) || name(a).localeCompare(name(b)));
      break;
    default:
      list.sort((a, b) => name(a).localeCompare(name(b)));
  }
  return list;
}

/** Compact byte size: 0/"—" for unknown values. */
export function formatIsoSize(bytes) {
  const n = Number(bytes);
  if (!Number.isFinite(n) || n <= 0) return '—';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let v = n;
  let u = 0;
  while (v >= 1024 && u < units.length - 1) {
    v /= 1024;
    u += 1;
  }
  return `${v >= 100 ? Math.round(v) : v.toFixed(1).replace(/\.0$/, '')} ${units[u]}`;
}

/** Short local date for the list rows; empty string when unknown. */
export function formatIsoDate(unixSeconds) {
  const n = Number(unixSeconds);
  if (!Number.isFinite(n) || n <= 0) return '';
  const d = new Date(n * 1000);
  const pad = (x) => String(x).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}
