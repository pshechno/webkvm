import { describe, it, expect } from 'vitest';
import { filterSortIsos, formatIsoSize, formatIsoDate } from './isoPicker.js';

const sample = [
  { path: '/b/zzz.iso', name: 'zzz.iso', size: 700, modified: 1700000000, pool: 'isos' },
  { path: '/a/mmm.iso', name: 'mmm.iso', size: 5, modified: 1800000000, pool: '', dir: '/a' },
  { path: '/c/aaa.iso', name: 'aaa.iso', size: 0, pool: 'isos' },
];

describe('filterSortIsos', () => {
  it('sorts by name ascending by default', () => {
    const out = filterSortIsos(sample);
    expect(out.map((i) => i.name)).toEqual(['aaa.iso', 'mmm.iso', 'zzz.iso']);
  });

  it('sorts by name descending', () => {
    const out = filterSortIsos(sample, { sort: 'name_desc' });
    expect(out.map((i) => i.name)).toEqual(['zzz.iso', 'mmm.iso', 'aaa.iso']);
  });

  it('sorts by date modified, newest first, missing mtime last', () => {
    const out = filterSortIsos(sample, { sort: 'date_desc' });
    expect(out.map((i) => i.name)).toEqual(['mmm.iso', 'zzz.iso', 'aaa.iso']);
  });

  it('sorts by date ascending, missing mtime first', () => {
    const out = filterSortIsos(sample, { sort: 'date_asc' });
    expect(out.map((i) => i.name)).toEqual(['aaa.iso', 'zzz.iso', 'mmm.iso']);
  });

  it('filters by name and by pool/dir substring, case-insensitively', () => {
    expect(filterSortIsos(sample, { query: 'AAA' }).map((i) => i.name)).toEqual(['aaa.iso']);
    expect(filterSortIsos(sample, { query: 'isos' }).map((i) => i.name)).toEqual([
      'aaa.iso',
      'zzz.iso',
    ]);
    expect(filterSortIsos(sample, { query: '/a' }).map((i) => i.name)).toEqual(['mmm.iso']);
    expect(filterSortIsos(sample, { query: '  ' })).toHaveLength(3);
  });

  it('never mutates the input array', () => {
    const copy = sample.map((i) => i.name);
    filterSortIsos(sample, { sort: 'name_desc' });
    expect(sample.map((i) => i.name)).toEqual(copy);
  });
});

describe('formatters', () => {
  it('formats sizes', () => {
    expect(formatIsoSize(0)).toBe('—');
    expect(formatIsoSize(undefined)).toBe('—');
    expect(formatIsoSize(5)).toBe('5 B');
    expect(formatIsoSize(700)).toBe('700 B');
    expect(formatIsoSize(1024)).toBe('1 KB');
    expect(formatIsoSize(6144)).toBe('6.0 MB'.replace('6.0 MB', '6 KB')); // 6144 → 6 KB
    expect(formatIsoSize(700 * 1024 * 1024)).toBe('700 MB');
    expect(formatIsoSize(5.5 * 1024 ** 3)).toBe('5.5 GB');
  });

  it('formats dates', () => {
    expect(formatIsoDate(0)).toBe('');
    expect(formatIsoDate(undefined)).toBe('');
    expect(formatIsoDate(1700000000)).toMatch(/^\d{4}-\d{2}-\d{2}$/);
  });
});
