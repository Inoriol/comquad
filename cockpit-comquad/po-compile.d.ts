// Type declarations for po-compile.js (CKP-27): the PO compiler stays a
// plain JS module for the build, but tests import it with types.

export declare function unescapePo (body: string): string;

export interface PoEntry {
    flags: string[];
    msgctxt: string | null;
    msgid: string | null;
    msgidPlural: string | null;
    msgstr: Record<string, string>;
}

export declare function parsePo (content: string): PoEntry[];

export declare function compilePo (content: string, lang: string): string;
