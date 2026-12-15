// SPDX-License-Identifier: LGPL-2.1-or-later
// SPDX-FileCopyrightText: 2026 Inoriol

// The cockpit global type is declared once in src/cockpit.d.ts (CKP-27);
// this module only provides the i18n helpers.
export const _ = (str: string, ...args: unknown[]): string => {
    const translated = cockpit.gettext(str);
    if (args.length > 0) {
        if (typeof args[0] === 'object' && args[0] !== null) {
            return cockpit.format(translated, args[0] as Record<string, unknown>);
        }
        // CKP-23: the extra-args form only supports a placeholder object;
        // anything else was silently dropped, which hid broken call sites.
        console.warn('_() received a non-object extra argument for "' + str + '"; pass a placeholder object instead');
    }
    return translated;
};
export const ngettext = (singular: string, plural: string, n: number): string => cockpit.ngettext(singular, plural, n);
export const format = (fmt: string, ...args: unknown[]): string => cockpit.format(fmt, ...args);
