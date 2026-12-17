import { describe, it, expect } from 'vitest';
import { compilePo, parsePo, unescapePo } from '../po-compile';

const fixture = String.raw`msgid ""
msgstr ""
"Project-Id-Version: test\n"
"Language: de\n"
"Plural-Forms: nplurals=2; plural=(n != 1);\n"

#, fuzzy
msgid "fuzzy message"
msgstr "sollte ignoriert"

msgid "simple"
msgstr "einfach"

msgid "escaped \"quoted\" and \\ backslash"
msgstr "mit \"Anf\"uerungszeichen\""

msgid "multi"
"line"
msgstr "mehr"
"zeilig"

msgid "with tab"
msgstr "mit\ttab"

msgid "untranslated"
msgstr ""

msgid ""
"second part"
msgstr[0] "eins"
msgstr[1] "viele"

msgctxt "menu"
msgid "open"
msgstr "\xf6ffnen"
`;

describe('po-compile', () => {
    it('unescapes PO escapes exactly once', () => {
        expect(unescapePo('a\\"b\\\\c\\nd\\te')).toEqual('a"b\\c\nd\te');
    });

    it('parses entries with continuation lines', () => {
        const entries = parsePo(fixture);
        const multi = entries.find((e: any) => e.msgid === 'multiline');
        expect(multi).toBeDefined();
        expect(multi?.msgstr[0]).toEqual('mehrzeilig');
    });

    it('compiles to a cockpit.locale call', () => {
        const out = compilePo(fixture, 'de');
        expect(out).toContain('cockpit.locale(');
        // eslint-disable-next-line no-new-func -- the compiled locale file is our own output
        const fn = new Function('cockpit', out + '; return cockpit.__captured;');
        const captured: Record<string, unknown>[] = [];
        fn({ locale: (data: Record<string, unknown>) => captured.push(data) });
        const data = captured[0] as Record<string, Record<string, unknown>>;

        expect(data['']).toEqual({
            language: 'de',
            'language-direction': 'ltr',
            'plural-forms': '(n) => (n != 1)'
        });
    });

    it('skips fuzzy and untranslated entries', () => {
        const out = compilePo(fixture, 'de');
        expect(out).not.toContain('fuzzy message');
        expect(out).not.toContain('untranslated');
        expect(out).toContain('simple');
    });

    it('unescapes exactly once (no double escaping)', () => {
        const out = compilePo(fixture, 'de');
        const parsed = JSON.parse(out.replace(/^cockpit\.locale\(/, '').replace(/\);\n$/, ''));
        expect(parsed['with tab'][1]).toEqual('mit\ttab');
        expect(parsed['escaped "quoted" and \\ backslash'][1]).toEqual('mit "Anf"uerungszeichen"');
        expect(parsed.multiline[1]).toEqual('mehrzeilig');
        expect(parsed['menu\u0004open'][1]).toEqual('\xf6ffnen');
        expect(parsed['second part'][1]).toEqual('eins');
        expect(parsed['second part'][2]).toEqual('viele');
    });

    it('omits the plural-forms header when absent', () => {
        const out = compilePo('msgid ""\nmsgstr ""\n"Language: ja\\n"\n\nmsgid "x"\nmsgstr "y"\n', 'ja');
        const parsed = JSON.parse(out.replace(/^cockpit\.locale\(/, '').replace(/\);\n$/, ''));
        expect(parsed['']['plural-forms']).toBeUndefined();
        expect(parsed[''].language).toEqual('ja');
    });

    it('marks RTL languages', () => {
        const out = compilePo('msgid ""\nmsgstr ""\n\nmsgid "x"\nmsgstr "y"\n', 'ar');
        expect(out).toContain('"language-direction": "rtl"');
    });
});
