// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.
import fs from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';

import {readGoDeps, readNpmDeps, readVendored} from './lib.mjs';

const SOURCE_URL = 'https://github.com/team-orlu/orlu-server';
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
process.chdir(root);

// orlu-desktop and orlu-mobile are separate repositories, checked out next to this one by default.
const DESKTOP = process.env.ORLU_DESKTOP_DIR ?? '../orlu-desktop';
const MOBILE = process.env.ORLU_MOBILE_DIR ?? '../orlu-mobile';

const WEB_OUT = 'webapp/channels/src/components/user_settings/open_source/notices.json';
const MOBILE_OUT = `${MOBILE}/app/screens/open_source/notices.json`;
const WORKSPACES = ['@orlu/client', '@orlu/compass-ui', '@orlu/shared', '@orlu/types', '@orlu/desktop-api'];

const missing = [];
const warnings = [];

function npm(opts) {
    const r = readNpmDeps(opts);
    missing.push(...r.missing);
    return r.packages;
}

function vendored(dirs) {
    const r = readVendored(dirs.filter((d) => fs.existsSync(d)));
    warnings.push(...r.warnings);
    return r.packages;
}

function merge(...lists) {
    const map = new Map();
    for (const p of lists.flat()) {
        if (!map.has(p.name)) {
            map.set(p.name, p);
        }
    }
    return [...map.values()].sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0));
}

const webNodeModules = ['webapp/channels/node_modules', 'webapp/node_modules'];
const web = merge(
    npm({packageJsonPath: 'webapp/channels/package.json', nodeModulesDirs: webNodeModules, exclude: WORKSPACES}),
    ...['client', 'components', 'redux', 'shared', 'types'].map((w) => npm({packageJsonPath: `webapp/platform/${w}/package.json`, nodeModulesDirs: webNodeModules, exclude: WORKSPACES})),
    vendored(['webapp/vendor']),
);

const go = await readGoDeps(['server/go.mod', 'server/public/go.mod']);
missing.push(...go.missing);
const server = merge(go.packages, vendored(['server/third_party', 'server/public/third_party']));

const desktop = merge(npm({packageJsonPath: `${DESKTOP}/package.json`, nodeModulesDirs: [`${DESKTOP}/node_modules`], exclude: [], extra: ['electron']}));

const mobile = merge(
    npm({packageJsonPath: `${MOBILE}/package.json`, nodeModulesDirs: [`${MOBILE}/node_modules`], exclude: []}),
    vendored([`${MOBILE}/libraries/@orlu`]),
);

if (missing.length) {
    console.error(`설치되지 않았거나 찾을 수 없는 의존성:\n${missing.join('\n')}`);
    process.exit(1);
}

for (const [section, list] of Object.entries({web, server, desktop, mobile})) {
    for (const p of list) {
        if (!p.text) {
            warnings.push(`${section}: ${p.name}@${p.version}: 라이선스 원문 없음`);
        }
    }
}
for (const w of warnings) {
    console.error(`경고: ${w}`);
}

const read = (f) => fs.readFileSync(f, 'utf8');
const lic = {
    server: {id: 'server', text: read('LICENSE.txt')},
    enterprise: {id: 'enterprise', text: read('LICENSE.enterprise')},
    apps: {id: 'apps', text: read('webapp/channels/LICENSE.txt')},
    desktop: {id: 'desktop', text: read(`${DESKTOP}/LICENSE.txt`)},
    mobile: {id: 'apps', text: read(`${MOBILE}/LICENSE.txt`)},
};
const write = (file, licenses, sections) => fs.writeFileSync(file, JSON.stringify({sourceUrl: SOURCE_URL, licenses, sections}, null, 2) + '\n');

write(WEB_OUT, [lic.server, lic.enterprise, lic.apps, lic.desktop], [
    {id: 'web', packages: web}, {id: 'server', packages: server}, {id: 'desktop', packages: desktop},
]);
write(MOBILE_OUT, [lic.server, lic.enterprise, lic.mobile], [
    {id: 'mobile', packages: mobile}, {id: 'server', packages: server},
]);
console.log(`web=${web.length} server=${server.length} desktop=${desktop.length} mobile=${mobile.length}`);
