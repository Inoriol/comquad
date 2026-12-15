// SPDX-License-Identifier: LGPL-2.1-or-later
// SPDX-FileCopyrightText: 2026 Inoriol

import type React from 'react';
import { _ } from './i18n';

export type StatusColor = 'green' | 'grey' | 'orange' | 'red' | 'blue';

export const getStatusColor = (status: string): StatusColor => {
    switch (status) {
        case 'healthy':
        case 'running':
            return 'green';
        case 'up':
            return 'blue';
        case 'stopped':
            return 'grey';
        case 'degraded':
            return 'orange';
        case 'failed':
            return 'red';
        default:
            return 'grey';
    }
};

export const toggleSetItem = (
    setFn: React.Dispatch<React.SetStateAction<Set<string>>>,
    item: string
) => {
    setFn(prev => {
        const next = new Set(prev);
        if (next.has(item)) {
            next.delete(item);
        } else {
            next.add(item);
        }
        return next;
    });
};

// CKP-22: dynamic status values (project, service, container and file
// statuses) are translated with explicit msgids. Unknown values fall
// through untranslated so new states remain visible.
export const translateStatus = (status: string): string => {
    switch (status) {
        case 'healthy': return _('healthy');
        case 'up': return _('up');
        case 'stopped': return _('stopped');
        case 'degraded': return _('degraded');
        case 'unknown': return _('unknown');
        case 'running': return _('running');
        case 'exited': return _('exited');
        case 'created': return _('created');
        case 'dead': return _('dead');
        case 'paused': return _('paused');
        case 'restarting': return _('restarting');
        case 'changed': return _('changed');
        case 'removed': return _('removed');
        default: return status;
    }
};



