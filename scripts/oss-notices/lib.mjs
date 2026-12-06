// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.
import {execFileSync} from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';

const LICENSE_FILE = /^(licen[cs]e|copying)/i;
const byName = (a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0);

export function findLicenseText(dir) {
    const file = fs.readdirSync(dir, {withFileTypes: true}).
        filter((e) => e.isFile() && LICENSE_FILE.test(e.name)).
        map((e) => e.name).
        sort()[0];
    return file ? fs.readFileSync(path.join(dir, file), 'utf8') : '';
}

export function detectLicense(text) {
    if (text.includes('Apache License') && text.includes('Version 2.0')) {
        return 'Apache-2.0';
    }
    if (text.includes('Mozilla Public License') && text.includes('2.0')) {
        return 'MPL-2.0';
    }
    if (text.includes('Permission is hereby granted, free of charge')) {
        return 'MIT';
    }
    const permission = 'Permission to use, copy, modify, and/or distribute';
    if (text.includes(permission + ' this software for any purpose with or without fee') && text.includes('THE SOFTWARE IS PROVIDED "AS IS"') && !/provided that the above copyright notice/i.test(text)) {
        return '0BSD';
    }
    if (text.includes('ISC License') || text.includes(permission)) {
        return 'ISC';
    }
    if (text.includes('Redistribution and use in source and binary forms')) {
        return text.includes('Neither the name') ? 'BSD-3-Clause' : 'BSD-2-Clause';
    }
    return 'UNKNOWN';
}

export function normalizeLicenseField(pkg) {
    const one = (l) => (typeof l === 'string' ? l : l?.type || '');
    if (pkg.license) {
        return one(pkg.license);
    }
    if (Array.isArray(pkg.licenses)) {
        return pkg.licenses.map(one).filter(Boolean).join(' OR ');
    }
    return '';
}

// Repository-style urls (git+, git://, scp-like, user/repo shorthand) become https links; anything else that is not http(s) becomes ''.
export function normalizeHomepage(url) {
    let u = typeof url === 'string' ? url.trim().replace(/^git\+/, '').replace(/\.git$/, '') : '';
    const scp = u.match(/^git@([^:/\s]+):(.+)$/);
    if (scp) {
        u = `https://${scp[1]}/${scp[2]}`;
    } else if (u.startsWith('git://')) {
        u = `https://${u.slice(6)}`;
    } else if (u.startsWith('github:')) {
        u = `https://github.com/${u.slice(7)}`;
    } else if ((/^[^\s:/#]+\/[^\s:/#]+$/).test(u)) {
        u = `https://github.com/${u}`;
    }
    return (/^https?:\/\//).test(u) ? u : '';
}

function homepageOf(pkg) {
    const repo = typeof pkg.repository === 'string' ? pkg.repository : pkg.repository?.url;
    return normalizeHomepage(pkg.homepage) || normalizeHomepage(repo);
}

export function readNpmDeps({packageJsonPath, nodeModulesDirs, exclude, extra = []}) {
    const root = JSON.parse(fs.readFileSync(packageJsonPath, 'utf8'));
    const names = [...Object.entries(root.dependencies || {}).filter(([, v]) => !v.startsWith('file:')).map(([n]) => n), ...extra].
        filter((n) => !exclude.includes(n));
    const packages = [];
    const missing = [];
    for (const name of [...new Set(names)]) {
        const dir = nodeModulesDirs.map((d) => path.join(d, name)).find((d) => fs.existsSync(path.join(d, 'package.json')));
        if (!dir) {
            missing.push(name);
            continue;
        }
        const pkg = JSON.parse(fs.readFileSync(path.join(dir, 'package.json'), 'utf8'));
        const text = findLicenseText(dir);
        packages.push({name, version: pkg.version || '', license: normalizeLicenseField(pkg) || detectLicense(text), homepage: homepageOf(pkg), text});
    }
    return {packages: packages.sort(byName), missing: missing.sort()};
}

export function readVendored(parentDirs) {
    const packages = [];
    const warnings = [];
    for (const parent of parentDirs) {
        for (const e of fs.readdirSync(parent, {withFileTypes: true})) {
            if (!e.isDirectory()) {
                continue;
            }
            const dir = path.join(parent, e.name);
            const text = findLicenseText(dir);
            if (!text) {
                warnings.push(`${dir}: 라이선스 파일이 없어 제외함`);
                continue;
            }
            const pj = path.join(dir, 'package.json');
            const pkg = fs.existsSync(pj) ? JSON.parse(fs.readFileSync(pj, 'utf8')) : {};
            const license = detectLicense(text);
            if (license === 'UNKNOWN') {
                warnings.push(`${dir}: 라이선스 종류를 알 수 없음`);
            }
            packages.push({name: e.name, version: pkg.version || '', license, homepage: homepageOf(pkg), text});
        }
    }
    return {packages: packages.sort(byName), warnings};
}

// shortcut: handles require/replace blocks and one-liners only, not quoted module paths; upgrade if go.mod uses them.
export function parseGoMod(text) {
    const requires = [];
    const localReplaces = [];
    let block = '';
    for (const raw of text.split('\n')) {
        const line = raw.trim();
        if (block && line === ')') {
            block = '';
            continue;
        }
        const open = line.match(/^(require|replace)\s*\($/);
        if (open) {
            block = open[1];
            continue;
        }
        const m = line.match(/^(?:(require|replace)\s+)?(\S.*)$/);
        const kind = m?.[1] || block;
        if (!kind || line.startsWith('//')) {
            continue;
        }
        if (kind === 'require' && !line.includes('// indirect')) {
            const [p, v] = m[2].split(/\s+/);
            requires.push({path: p, version: v});
        } else if (kind === 'replace') {
            const r = m[2].match(/^(\S+)(?:\s+\S+)?\s+=>\s+(\.\.?\/)/);
            if (r) {
                localReplaces.push(r[1]);
            }
        }
    }
    return {requires, localReplaces};
}

export function mergeGoDeps(primary, secondary, exclude) {
    const map = new Map();
    for (const r of [...secondary, ...primary]) {
        map.set(r.path, r);
    }
    return [...map.values()].filter((r) => !exclude(r.path)).sort((a, b) => (a.path < b.path ? -1 : a.path > b.path ? 1 : 0));
}

const goDownload = (spec, cwd) => JSON.parse(execFileSync('go', ['mod', 'download', '-json', spec], {cwd, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore']}));

// download is injectable so tests need no network.
export async function readGoDeps(goModPaths, download = goDownload) {
    const parsed = goModPaths.map((f) => parseGoMod(fs.readFileSync(f, 'utf8')));
    const replaced = new Set(parsed.flatMap((p) => p.localReplaces));
    const exclude = (p) => p.startsWith('github.com/team-orlu/orlu-server/') || replaced.has(p);
    const [first, ...rest] = parsed;
    const merged = mergeGoDeps(first.requires, rest.flatMap((p) => p.requires), exclude);
    const cwd = path.dirname(goModPaths[0]);
    const packages = [];
    const missing = [];
    for (const {path: name, version} of merged) {
        try {
            const text = findLicenseText((await download(`${name}@${version}`, cwd)).Dir);
            packages.push({name, version, license: detectLicense(text), homepage: `https://pkg.go.dev/${name}`, text});
        } catch {
            missing.push(name);
        }
    }
    return {packages, missing};
}
