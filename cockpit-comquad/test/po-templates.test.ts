import { describe, it, expect } from 'vitest';
// @ts-expect-error @types/node is not installed; the test runner is Node.
import { readFileSync, readdirSync } from 'node:fs';
// @ts-expect-error @types/node is not installed; the test runner is Node.
import { resolve } from 'node:path';

// CKP-11: every _() string in src/ must be present in po/comquad.pot, and
// every .po file must share the same msgid set (msgmerge keeps them in
// sync). Without this test, untranslated UI strings go unnoticed.

// @ts-expect-error @types/node is not installed; the test runner is Node.
const rootDir = process.cwd();

function extractSrcMsgids (): Set<string> {
    const srcDir = resolve(rootDir, 'src');
    const msgids = new Set<string>();
    // Matches _('...') and _("...") with single-level escapes, including
    // template placeholders like ${name} inside the string.
    const re = /_\(\s*'((?:[^'\\]|\\.)*)'\s*[,)]|_\(\s*"((?:[^"\\]|\\.)*)"\s*[,)]/g;
    for (const file of readdirSync(srcDir)) {
        if (!/\.(tsx|ts)$/.test(file)) continue;
        const content = readFileSync(resolve(srcDir, file), 'utf-8');
        for (const m of content.matchAll(re)) {
            const raw = m[1] ?? m[2] ?? '';
            // Unescape the common escapes exactly once.
            const msgid = raw
                .replace(/\\'/g, "'")
                .replace(/\\"/g, '"')
                .replace(/\\\\/g, '\\');
            if (msgid) msgids.add(msgid);
        }
    }
    return msgids;
}

function extractPoMsgids (path: string): Set<string> {
    const content = readFileSync(path, 'utf-8');
    const msgids = new Set<string>();
    // Multi-line msgid strings: msgid "..." possibly continued.
    const re = /^msgid "((?:[^"\\]|\\.)*)"/gm;
    for (const m of content.matchAll(re)) {
        const msgid = m[1].replace(/\\n/g, '\n').replace(/\\"/g, '"').replace(/\\\\/g, '\\');
        if (msgid !== '') {
            msgids.add(msgid);
        }
    }
    return msgids;
}

describe('translation templates', () => {
    const potPath = resolve(rootDir, 'po/comquad.pot');

    it('comquad.pot contains every _() string from src/', () => {
        const src = extractSrcMsgids();
        expect(src.size).toBeGreaterThan(50);

        const pot = extractPoMsgids(potPath);
        const missing = [...src].filter(id => !pot.has(id));
        expect(missing).toEqual([]);
    });

    it('comquad.pot has no obsolete bogus msgids', () => {
        const pot = extractPoMsgids(potPath);
        // CKP-6: the interpolation bug produced a bogus msgid.
        expect(pot.has('Failed to ${action} project')).toBe(false);
    });

    it('every .po file shares the .pot msgid set', () => {
        const pot = extractPoMsgids(potPath);
        const poFiles = readdirSync(resolve(rootDir, 'po')).filter((f: string) => f.endsWith('.po'));
        expect(poFiles.length).toBe(20);

        for (const poFile of poFiles) {
            const po = extractPoMsgids(resolve(rootDir, 'po', poFile));
            const missing = [...pot].filter(id => !po.has(id));
            expect(missing, poFile).toEqual([]);
        }
    });
});
