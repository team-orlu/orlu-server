// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

import eslintPlugin from '@orlu/eslint-plugin';

export default [
    ...eslintPlugin.configs.base,
    {
        files: ['**/*.js', '**/*.mjs', '**/*.ts'],
        rules: {
            'no-restricted-globals': [
                'error',
                'window',
            ],
        },
    },
    {
        files: ['**/*.test.js', '**/*.test.ts'],
        rules: {
            'no-restricted-globals': 'off',
        },
    },
];
