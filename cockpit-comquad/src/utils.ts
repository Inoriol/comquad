// SPDX-License-Identifier: LGPL-2.1-or-later
// SPDX-FileCopyrightText: 2026 Inoriol

import type React from 'react';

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



