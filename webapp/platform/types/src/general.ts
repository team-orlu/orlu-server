// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

import type {ClientConfig, ClientLicense} from './config';
import type {UserPropertyField} from './properties_user';
import type {IDMappedObjects} from './utilities';

export type GeneralState = {
    config: Partial<ClientConfig>;
    firstAdminCompleteSetup: boolean;
    license: ClientLicense;
    serverVersion: string;
    customProfileAttributes: IDMappedObjects<UserPropertyField>;
    cwsAvailability: 'pending' | 'available' | 'unavailable' | 'not_applicable';
};

export type SystemSetting = {
    name: string;
    value: string;
};
