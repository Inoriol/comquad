// SPDX-License-Identifier: LGPL-2.1-or-later
// SPDX-FileCopyrightText: 2026 Inoriol

// The cockpit global type is declared once in src/cockpit.d.ts (CKP-27);
// this module only provides the i18n helpers.
export const _ = (str: string, ...args: unknown[]): string => {
    const translated = cockpit.gettext(str);
    if (args.length > 0 && typeof args[0] === 'object' && args[0] !== null) {
        return cockpit.format(translated, args[0] as Record<string, unknown>);
    }
    return translated;
};
export const ngettext = (singular: string, plural: string, n: number): string => cockpit.ngettext(singular, plural, n);
export const format = (fmt: string, ...args: unknown[]): string => cockpit.format(fmt, ...args);
