// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

import {connect} from 'react-redux';
import {bindActionCreators} from 'redux';
import type {Dispatch} from 'redux';

import {getAppliedSchemaMigrations} from '@orlu/redux/actions/admin';

import MigrationsTable from './migrations_table';

function mapDispatchToProps(dispatch: Dispatch) {
    return {
        actions: bindActionCreators({
            getAppliedSchemaMigrations,
        }, dispatch),
    };
}

export default connect(null, mapDispatchToProps)(MigrationsTable);
