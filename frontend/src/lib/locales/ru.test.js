import { describe, it, expect } from 'vitest';
import { messages } from '../i18n.svelte.js';
import ruFile from './ru.js';

// Recursively collect the set of leaf (string) key paths of a dictionary.
function leafKeys(node, prefix = '') {
  const keys = [];
  for (const [k, v] of Object.entries(node)) {
    const path = prefix ? `${prefix}.${k}` : k;
    if (v && typeof v === 'object') {
      keys.push(...leafKeys(v, path));
    } else {
      keys.push(path);
    }
  }
  return keys;
}

// The upstream en/es/ca dictionaries are inlined in i18n.svelte.js; the
// fork's ru dictionary lives in this directory and is injected into
// `messages`. Upstream adds keys every release and the fork adds its own
// (workstation, quick-create, …), so ru is allowed to lag behind en AND
// to carry fork-only keys (t() falls back to en at runtime). What must
// hold is: the injection works, and placeholder names survive
// translation for every key that exists on both sides.
describe('ru locale sanity', () => {
  const en = messages.en;
  const ru = ruFile;

  const enSet = new Set(leafKeys(en));
  const ruLeaves = leafKeys(ru);

  it('ru is layered over en: fork keys translated, upstream keys inherited', () => {
    // The fork dictionary is merged over upstream's en, so messages.ru
    // is a new object that carries BOTH the fork's translations and
    // upstream-only keys (in English until translated).
    expect(ruLeaves.length).toBeGreaterThan(50);
    const ruSet = new Set(ruLeaves);
    const injected = leafKeys(messages.ru);
    expect(injected.length).toBeGreaterThan(ruSet.size);
    // Fork keys keep their translation.
    expect(messages.ru.vms.cloneFromSnapshot).toBe(ru.vms.cloneFromSnapshot);
    // A key only upstream has is inherited from the en layer.
    const enOnly = [...new Set(leafKeys(messages.en))].find((k) => !ruSet.has(k));
    expect(enOnly).toBeTruthy();
  });

  it('ru covers most of the upstream en dictionary', () => {
    const enLeaves = [...enSet];
    const ruSet = new Set(ruLeaves);
    const covered = enLeaves.filter((k) => ruSet.has(k));
    // Loose floor: ru must translate most of upstream's UI, but exact
    // parity would force a re-translation on every upstream release.
    expect(covered.length / enLeaves.length).toBeGreaterThan(0.5);
  });

  it('ru preserves {placeholder} names in every translated string', () => {
    // Compare the multiset of {var} placeholders key by key, for keys
    // that exist in both dictionaries.
    const placeholders = (s) => (s.match(/\{[A-Za-z_][\w.]*\}/g) || []).sort();
    const getAt = (node, path) => path.split('.').reduce((o, k) => (o == null ? o : o[k]), node);
    const problems = [];
    for (const key of ruLeaves) {
      const enVal = getAt(en, key);
      const ruVal = getAt(ru, key);
      if (typeof enVal !== 'string' || typeof ruVal !== 'string') continue;
      const a = placeholders(enVal);
      const b = placeholders(ruVal);
      if (JSON.stringify(a) !== JSON.stringify(b)) {
        problems.push(`${key}: en ${JSON.stringify(a)} vs ru ${JSON.stringify(b)}`);
      }
    }
    expect(problems, problems.slice(0, 20).join('\n')).toEqual([]);
  });
});
