// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

import React from 'react';

import type {WebSocketClient} from '@orlu/client';

export const WebSocketContext = React.createContext<WebSocketClient>(null!);
