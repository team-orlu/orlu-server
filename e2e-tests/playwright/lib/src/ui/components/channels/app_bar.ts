// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

export default class ChannelsAppBar {
    readonly container: Locator;

    readonly playbooksIcon;

    constructor(container: Locator) {
        this.container = container;

        this.playbooksIcon = container.locator('#app-bar-icon-playbooks').getByRole('img');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }
}
