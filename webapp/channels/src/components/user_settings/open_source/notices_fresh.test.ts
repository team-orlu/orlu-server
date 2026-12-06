// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.
// Out of date? From the repo root run: node scripts/oss-notices/generate.mjs (needs npm ci in webapp, a Go toolchain, and orlu-desktop and orlu-mobile checked out next to this repo with npm ci)

import fs from 'fs';
import path from 'path';

import notices from './notices.json';

const root = path.resolve(__dirname, '../../../../../..');
const DESKTOP = process.env.ORLU_DESKTOP_DIR ?? '../orlu-desktop';
const readJson = (p: string) => JSON.parse(fs.readFileSync(path.join(root, p), 'utf8'));
const readText = (p: string) => fs.readFileSync(path.join(root, p), 'utf8');

type Pkg = {name: string; version: string};
type Lock = {packages: Record<string, {version: string}>};

const section = (id: string): Pkg[] => notices.sections.find((s) => s.id === id)?.packages ?? [];

const INTERNAL = ['@orlu/client', '@orlu/compass-ui', '@orlu/shared', '@orlu/types', '@orlu/desktop-api'];
const external = (deps: Record<string, string> = {}) => Object.entries(deps).
    filter(([n, v]) => !v.startsWith('file:') && !v.startsWith('workspace:') && !INTERNAL.includes(n)).
    map(([n]) => n);

// name -> locked version, looking the name up under each node_modules prefix in order.
function lockedVersions(names: string[], lock: Lock, prefixes: string[]) {
    const expected: Record<string, string | undefined> = {};
    for (const name of names) {
        expected[name] = prefixes.map((x) => lock.packages[`${x}node_modules/${name}`]).find(Boolean)?.version;
    }
    return expected;
}

// Direct go requires of a go.mod, ignoring comment lines, indirect requires, orlu modules and local replaces.
function goDirect(file: string, replaced: string[]): Pkg[] {
    const gomod = readText(file);
    const direct: Pkg[] = [];
    let inRequire = false;
    for (const raw of gomod.split('\n')) {
        const line = raw.trim();
        if ((/^require\s*\(/).test(line)) {
            inRequire = true;
        } else if (inRequire && line === ')') {
            inRequire = false;
        } else if (line.startsWith('//')) {
            continue;
        } else if ((inRequire || line.startsWith('require ')) && !line.includes('// indirect')) {
            const [name, version] = line.replace(/^require\s+/, '').split(/\s+/);
            if (!name.startsWith('github.com/team-orlu/orlu-server/') && !replaced.includes(name)) {
                direct.push({name, version});
            }
        }
    }
    return direct;
}

// Server go.mod wins over public go.mod, as in the generator.
function goExpected(): Record<string, string> {
    const files = ['server/public/go.mod', 'server/go.mod'];
    const replaced = files.flatMap((f) => [...readText(f).matchAll(/^\s*(?:replace\s+)?(\S+)(?:\s+\S+)?\s+=>\s+\.\.?\//gm)].map((m) => m[1]));
    const direct = files.flatMap((f) => goDirect(f, replaced));
    expect(direct.length).toBeGreaterThan(0);
    return Object.fromEntries(direct.map((d) => [d.name, d.version]));
}

// Folder names the generator reads as vendored entries (they may carry a version from their package.json).
const vendoredNames = (dirs: string[]) => dirs.filter((d) => fs.existsSync(path.join(root, d))).
    flatMap((d) => fs.readdirSync(path.join(root, d), {withFileTypes: true}).filter((e) => e.isDirectory()).map((e) => e.name));

// Every listed name is expected at its locked version, and no other entry is left over (removed dependencies).
function expectSection(id: string, expected: Record<string, string | undefined>, vendored: string[] = []) {
    const listed = section(id);
    for (const [name, locked] of Object.entries(expected)) {
        const entry = listed.find((p) => p.name === name);
        expect({name, version: entry?.version}).toEqual({name, version: locked});
    }
    const extra = listed.filter((p) => p.version && !(p.name in expected) && !vendored.includes(p.name)).map((p) => p.name);
    expect({section: id, extra}).toEqual({section: id, extra: []});
}

describe('notices.json is up to date', () => {
    it('lists every web dependency at its locked version', () => {
        const lock: Lock = readJson('webapp/package-lock.json');
        const expected: Record<string, string | undefined> = lockedVersions(external(readJson('webapp/channels/package.json').dependencies), lock, ['channels/', '']);
        for (const w of ['client', 'components', 'redux', 'shared', 'types']) {
            Object.assign(expected, lockedVersions(external(readJson(`webapp/platform/${w}/package.json`).dependencies), lock, ['channels/', '', `platform/${w}/`]));
        }
        expectSection('web', expected, vendoredNames(['webapp/vendor']));
    });

    // orlu-desktop is a separate repository; check it only when it is checked out next to this one.
    (fs.existsSync(path.join(root, DESKTOP, 'package.json')) ? it : it.skip)('lists every desktop dependency at its locked version', () => {
        const desktop = readJson(`${DESKTOP}/package.json`);
        expectSection('desktop', lockedVersions([...external(desktop.dependencies), 'electron'], readJson(`${DESKTOP}/package-lock.json`), ['']));
    });

    it('lists every direct server dependency at its go.mod version', () => {
        expectSection('server', goExpected(), vendoredNames(['server/third_party', 'server/public/third_party']));
    });
});
