// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {test} from 'node:test';

import {detectLicense, findLicenseText, mergeGoDeps, normalizeHomepage, normalizeLicenseField, parseGoMod, readGoDeps, readNpmDeps, readVendored} from './lib.mjs';

const MIT_TEXT = 'MIT License\n\nPermission is hereby granted, free of charge, to any person';

function tmp() {
    return fs.mkdtempSync(path.join(os.tmpdir(), 'oss-notices-'));
}

function write(file, content) {
    fs.mkdirSync(path.dirname(file), {recursive: true});
    fs.writeFileSync(file, typeof content === 'string' ? content : JSON.stringify(content));
}

function fixture(deps, devDeps = {}) {
    const root = tmp();
    const packageJsonPath = path.join(root, 'package.json');
    write(packageJsonPath, {dependencies: deps, devDependencies: devDeps});
    const nm = path.join(root, 'node_modules');
    return {root, nm, packageJsonPath};
}

test('readNpmDeps reads installed packages and skips internal ones', () => {
    const f = fixture({a: '^1.0.0', b: 'file:../b', '@orlu/types': '12.1.0'});
    write(path.join(f.nm, 'a/package.json'), {version: '1.2.3', license: 'MIT', homepage: 'https://a'});
    write(path.join(f.nm, 'a/LICENSE'), MIT_TEXT);
    const r = readNpmDeps({packageJsonPath: f.packageJsonPath, nodeModulesDirs: [f.nm], exclude: ['@orlu/types']});
    assert.deepEqual(r.packages.map((p) => [p.name, p.version, p.license, p.homepage]), [['a', '1.2.3', 'MIT', 'https://a']]);
    assert.match(r.packages[0].text, /^MIT License/);
    assert.deepEqual(r.missing, []);
});

test('readNpmDeps includes extra names from devDependencies', () => {
    const f = fixture({}, {electron: '^30.0.0'});
    write(path.join(f.nm, 'electron/package.json'), {version: '30.0.0', license: 'MIT'});
    write(path.join(f.nm, 'electron/LICENSE'), MIT_TEXT);
    const r = readNpmDeps({packageJsonPath: f.packageJsonPath, nodeModulesDirs: [f.nm], exclude: [], extra: ['electron']});
    assert.deepEqual(r.packages.map((p) => p.name), ['electron']);
});

test('readNpmDeps reports missing packages', () => {
    const f = fixture({gone: '1.0.0'});
    const r = readNpmDeps({packageJsonPath: f.packageJsonPath, nodeModulesDirs: [f.nm], exclude: []});
    assert.deepEqual(r.missing, ['gone']);
    assert.deepEqual(r.packages, []);
});

test('readNpmDeps searches nodeModulesDirs in order, falls back to detectLicense, sorts by name', () => {
    const f = fixture({z: '1', y: '1'});
    const nm2 = path.join(f.root, 'nm2');
    write(path.join(f.nm, 'z/package.json'), {version: '1.0.0', repository: {url: 'https://z'}});
    write(path.join(f.nm, 'z/LICENSE'), MIT_TEXT);
    write(path.join(nm2, 'y/package.json'), {version: '2.0.0', repository: 'https://y'});
    write(path.join(nm2, 'y/LICENSE'), MIT_TEXT);
    const r = readNpmDeps({packageJsonPath: f.packageJsonPath, nodeModulesDirs: [f.nm, nm2], exclude: []});
    assert.deepEqual(r.packages.map((p) => [p.name, p.license, p.homepage]), [
        ['y', 'MIT', 'https://y'],
        ['z', 'MIT', 'https://z'],
    ]);
});

test('normalizeLicenseField handles legacy shapes', () => {
    assert.equal(normalizeLicenseField({license: 'ISC'}), 'ISC');
    assert.equal(normalizeLicenseField({license: {type: 'MIT'}}), 'MIT');
    assert.equal(normalizeLicenseField({licenses: [{type: 'MIT'}, {type: 'Apache-2.0'}]}), 'MIT OR Apache-2.0');
    assert.equal(normalizeLicenseField({}), '');
});

test('detectLicense recognizes common texts', () => {
    assert.equal(detectLicense('MIT License\n\nPermission is hereby granted, free of charge'), 'MIT');
    assert.equal(detectLicense('Apache License\n Version 2.0, January 2004'), 'Apache-2.0');
    assert.equal(detectLicense('Redistribution and use in source and binary forms ... 3. Neither the name'), 'BSD-3-Clause');
    assert.equal(detectLicense('Redistribution and use in source and binary forms'), 'BSD-2-Clause');
    assert.equal(detectLicense('Mozilla Public License Version 2.0'), 'MPL-2.0');
    assert.equal(detectLicense('ISC License\n\nPermission to use, copy, modify, and/or distribute'), 'ISC');
    assert.equal(detectLicense('Permission to use, copy, modify, and/or distribute this software for any purpose with or without fee.\nTHE SOFTWARE IS PROVIDED "AS IS"'), '0BSD');
    assert.equal(detectLicense('Permission to use, copy, modify, and/or distribute this software for any purpose with or without fee, provided that the above copyright notice and this permission notice appear in all copies.\nTHE SOFTWARE IS PROVIDED "AS IS"'), 'ISC');
    assert.equal(detectLicense('all rights reserved'), 'UNKNOWN');
});

test('findLicenseText picks the first matching file by name, case-insensitive', () => {
    const d = tmp();
    write(path.join(d, 'license.md'), 'second');
    write(path.join(d, 'COPYING'), 'copying');
    write(path.join(d, 'README'), 'no');
    assert.equal(findLicenseText(d), 'copying');
    assert.equal(findLicenseText(tmp()), '');
});

test('readVendored lists folders that carry a license file', () => {
    const parent = tmp();
    write(path.join(parent, 'x/LICENSE'), MIT_TEXT);
    write(path.join(parent, 'x/package.json'), {version: '3.1.0', homepage: 'https://x'});
    write(path.join(parent, 'y/README'), 'nothing');
    const r = readVendored([parent]);
    assert.deepEqual(r.packages.map((p) => [p.name, p.version, p.license, p.homepage]), [['x', '3.1.0', 'MIT', 'https://x']]);
    assert.deepEqual(r.warnings, [`${path.join(parent, 'y')}: 라이선스 파일이 없어 제외함`]);
});

test('parseGoMod reads direct requires and local replaces', () => {
    const r = parseGoMod('module m\n\nrequire (\n\tgithub.com/a/b v1.2.3\n\tgithub.com/c/d v0.1.0 // indirect\n)\n\nrequire github.com/e/f v2.0.0\n\nreplace github.com/x/y => ./third_party/y\n');
    assert.deepEqual(r.requires, [{path: 'github.com/a/b', version: 'v1.2.3'}, {path: 'github.com/e/f', version: 'v2.0.0'}]);
    assert.deepEqual(r.localReplaces, ['github.com/x/y']);
});

test('mergeGoDeps prefers server version', () => {
    const merged = mergeGoDeps([{path: 'p', version: 'v2'}], [{path: 'p', version: 'v1'}, {path: 'github.com/team-orlu/orlu-server/x', version: 'v0'}], (p) => p.startsWith('github.com/team-orlu/orlu-server/'));
    assert.deepEqual(merged, [{path: 'p', version: 'v2'}]);
});

test('readGoDeps merges files, skips excluded, reports download failures', async () => {
    const d = tmp();
    const server = path.join(d, 'server/go.mod');
    const other = path.join(d, 'other/go.mod');
    write(server, 'module github.com/team-orlu/orlu-server/server\nrequire (\n\tgithub.com/b/b v1.0.0\n\tgithub.com/a/a v2.0.0\n\tgithub.com/loc/al v1.0.0\n\tgithub.com/team-orlu/orlu-server/pkg v0.0.0\n\tgithub.com/bad/bad v1.0.0\n)\nreplace github.com/loc/al => ./al\n');
    write(other, 'module o\nrequire github.com/a/a v1.0.0\nrequire github.com/c/c v3.0.0\n');
    const mod = path.join(d, 'mods');
    write(path.join(mod, 'a/LICENSE'), MIT_TEXT);
    write(path.join(mod, 'b/LICENSE'), 'Apache License Version 2.0');
    write(path.join(mod, 'c/LICENSE'), 'nothing');
    const dirs = {'github.com/a/a@v2.0.0': 'a', 'github.com/b/b@v1.0.0': 'b', 'github.com/c/c@v3.0.0': 'c'};
    const calls = [];
    const r = await readGoDeps([server, other], (spec, cwd) => {
        calls.push([spec, cwd]);
        if (!dirs[spec]) {
            throw new Error('fail');
        }
        return {Dir: path.join(mod, dirs[spec])};
    });
    assert.deepEqual(r.packages.map((p) => [p.name, p.version, p.license, p.homepage]), [
        ['github.com/a/a', 'v2.0.0', 'MIT', 'https://pkg.go.dev/github.com/a/a'],
        ['github.com/b/b', 'v1.0.0', 'Apache-2.0', 'https://pkg.go.dev/github.com/b/b'],
        ['github.com/c/c', 'v3.0.0', 'UNKNOWN', 'https://pkg.go.dev/github.com/c/c'],
    ]);
    assert.deepEqual(r.missing, ['github.com/bad/bad']);
    assert.equal(calls[0][1], path.dirname(server));
});

test('normalizeHomepage turns repository-style urls into https links', () => {
    const cases = {
        'https://a.io/x': 'https://a.io/x',
        'http://a.io': 'http://a.io',
        'git+https://github.com/o/r.git': 'https://github.com/o/r',
        'git+ssh://git@github.com/o/r.git': '',
        'git://github.com/o/r.git': 'https://github.com/o/r',
        'git@github.com:facebook/rebound-js.git': 'https://github.com/facebook/rebound-js',
        'ReactTraining/history': 'https://github.com/ReactTraining/history',
        'github:wooorm/lowlight': 'https://github.com/wooorm/lowlight',
        '#readme': '',
        'ftp://a.io': '',
        'has space/x': '',
        '': '',
        undefined: '',
    };
    for (const [input, expected] of Object.entries(cases)) {
        assert.equal(normalizeHomepage(input === 'undefined' ? undefined : input), expected, input);
    }
});

test('readVendored normalizes homepage and warns about skipped folders', () => {
    const parent = tmp();
    write(path.join(parent, 'x/LICENSE'), MIT_TEXT);
    write(path.join(parent, 'x/package.json'), {homepage: '#readme'});
    write(path.join(parent, 'y/README'), 'nothing');
    const r = readVendored([parent]);
    assert.equal(r.packages[0].homepage, '');
    assert.deepEqual(r.warnings, [`${path.join(parent, 'y')}: 라이선스 파일이 없어 제외함`]);
});
