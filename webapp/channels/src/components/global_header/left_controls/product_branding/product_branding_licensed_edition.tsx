// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

import React, {type JSX} from 'react';

import {ProductChannelsIcon} from '@orlu/compass-icons/components';

const ProductBranding = (): JSX.Element => {
    return (
        <span className='globalHeader-leftControls-productBranding-licensedEdition'>
            <ProductChannelsIcon size={24}/>
            <span className='globalHeader-leftControls-productBranding-licensedEdition-heading'>
                {'Channels'}
            </span>
        </span >
    );
};

export default ProductBranding;
