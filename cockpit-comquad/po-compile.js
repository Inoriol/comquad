// SPDX-License-Identifier: LGPL-2.1-or-later
// SPDX-FileCopyrightText: 2026 Inoriol

// PO file compiler. Parses a gettext .po file and emits a JavaScript file
// that calls cockpit.locale() with the translations. This is the single PO
// compiler for the plugin (the old po/compile.py was removed).

const RTL_LANGS = new Set(['ar', 'fa', 'he', 'ur']);

// Unescape a PO string literal body exactly once.
export function unescapePo(body) {
    let out = '';
    for (let i = 0; i < body.length; i++) {
        const c = body[i];
        if (c !== '\\') {
            out += c;
            continue;
        }
        i++;
        const e = body[i];
        switch (e) {
        case 'n': out += '\n'; break;
        case 't': out += '\t'; break;
        case 'r': out += '\r'; break;
        case 'a': out += '\x07'; break;
        case 'b': out += '\b'; break;
        case 'v': out += '\v'; break;
        case 'f': out += '\f'; break;
        case '"': out += '"'; break;
        case '\\': out += '\\'; break;
        case "'": out += "'"; break;
        case 'x': {
            let hex = '';
            while (i + 1 < body.length && /^[0-9a-fA-F]$/.test(body[i + 1]) && hex.length < 2) {
                i++;
                hex += body[i];
            }
            out += String.fromCharCode(parseInt(hex, 16));
            break;
        }
        case '\n': break; // line continuation inside a string
        case undefined: out += '\\'; break;
        default: out += e; break;
        }
    }
    return out;
}

// Parse a PO file into a list of entries. Each entry has
// { flags, msgctxt, msgid, msgidPlural, msgstr: {0: "...", 1: "..."} }.
export function parsePo(content) {
    const lines = content.split('\n');
    const entries = [];
    let current = null;
    let target = null;
    let pendingFlags = [];

    const flush = () => {
        if (current) {
            entries.push(current);
            current = null;
            target = null;
        }
    };

    const openEntry = () => {
        if (!current) {
            current = { flags: pendingFlags, msgctxt: null, msgid: null, msgidPlural: null, msgstr: {} };
            pendingFlags = [];
        }
    };

    for (const raw of lines) {
        const line = raw.trim();
        if (line === '') {
            flush();
            continue;
        }
        if (line.startsWith('#')) {
            if (line.startsWith('#,') && !current) {
                for (const f of line.slice(2).split(',')) {
                    const flag = f.trim();
                    if (flag) pendingFlags.push(flag);
                }
            }
            continue;
        }
        const kw = line.match(/^(msgctxt|msgid|msgid_plural|msgstr(?:\[(\d+)\])?)\s+"(.*)"$/);
        if (kw) {
            openEntry();
            const value = unescapePo(kw[3]);
            if (kw[1] === 'msgctxt') {
                target = 'msgctxt';
                current.msgctxt = value;
            } else if (kw[1] === 'msgid') {
                target = 'msgid';
                current.msgid = value;
            } else if (kw[1] === 'msgid_plural') {
                target = 'msgidPlural';
                current.msgidPlural = value;
            } else {
                const idx = kw[2] !== undefined ? parseInt(kw[2], 10) : 0;
                target = idx;
                current.msgstr[idx] = value;
            }
            continue;
        }
        const cont = line.match(/^"(.*)"$/);
        if (cont && current && target !== null) {
            const value = unescapePo(cont[1]);
            if (typeof target === 'string') {
                current[target] = (current[target] || '') + value;
            } else {
                current.msgstr[target] = (current.msgstr[target] || '') + value;
            }
        }
    }
    flush();
    return entries;
}

function extractHeaderField(content, name) {
    const headerMatch = content.match(/^msgid\s+""\s*\n(?:msgstr\s+""\s*\n)?((?:\s*"[^"]*"\s*\n?)+)/m);
    if (!headerMatch) return null;
    const literals = headerMatch[1].match(/"([^"]*)"/g) || [];
    const header = literals.map(x => unescapePo(x.slice(1, -1))).join('');
    const re = new RegExp(`^${name}:\\s*(.*)$`, 'm');
    const m = header.match(re);
    return m ? m[1] : null;
}

function toPluralExpr(pluralForms) {
    const m = pluralForms.match(/plural=([^;]+);?\s*$/);
    if (m) return `(n) => ${m[1]}`;
    return '';
}

// Compile a PO file to the cockpit.locale() JavaScript payload.
export function compilePo(content, lang) {
    const entries = parsePo(content);
    const direction = RTL_LANGS.has(lang) ? 'rtl' : 'ltr';

    const headerLanguage = extractHeaderField(content, 'Language');
    const pluralForms = extractHeaderField(content, 'Plural-Forms');

    const header = {
        language: headerLanguage || lang,
        'language-direction': direction,
    };
    if (pluralForms) {
        header['plural-forms'] = toPluralExpr(pluralForms);
    }

    const translations = { '': header };

    for (const entry of entries) {
        if (entry.flags.includes('fuzzy')) continue;
        if (!entry.msgid) continue; // header entry
        const values = [];
        const maxIndex = Math.max(-1, ...Object.keys(entry.msgstr).map(Number));
        let hasTranslation = false;
        for (let i = 0; i <= maxIndex; i++) {
            const s = entry.msgstr[i] || '';
            values.push(s);
            if (s !== '') hasTranslation = true;
        }
        if (!hasTranslation) continue;
        const key = entry.msgctxt ? `${entry.msgctxt}\u0004${entry.msgid}` : entry.msgid;
        translations[key] = [null, ...values];
    }

    return `cockpit.locale(${JSON.stringify(translations, null, ' ')});\n`;
}
