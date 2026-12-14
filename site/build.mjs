// Turns the app's Vite build into the landing site the Worker serves: every
// file of public/ as static assets, plus one HTML shell per page rendered from
// the app's own template, so the site and a self-hosted server load alike.
import { createHash } from 'node:crypto';
import { cpSync, readFileSync, rmSync, writeFileSync } from 'node:fs';

const pages = { Landing: 'resources/js/pages/Landing.tsx', Workspace: 'resources/js/pages/Workspace.tsx' };
const entry = 'resources/js/app.tsx';

const manifest = JSON.parse(readFileSync('public/build/manifest.json', 'utf8'));
const template = readFileSync('resources/views/app.html', 'utf8');

rmSync('site/dist', { recursive: true, force: true });
cpSync('public', 'site/dist/public', { recursive: true });
writeFileSync('site/dist/public/_headers', '/build/*\n  Cache-Control: public, max-age=31536000, immutable\n');

const shells = Object.fromEntries(Object.entries(pages).map(([component, source]) => [component, shell(source)]));
const version = createHash('sha256').update(JSON.stringify(manifest)).digest('hex').slice(0, 16);

writeFileSync('site/dist/pages.json', JSON.stringify({ version, shells }));

function shell(page) {
    return template
        .replace('{{viteReactRefresh}}', '')
        .replace(/\{\{vite .*?\}\}/, tags([entry, page]))
        .replace('{{.Head}}', '{{head}}')
        .replace('{{.Body}}', '{{body}}');
}

// The tags Vite's backend integration prescribes: every stylesheet the entries
// reach, a preload for each chunk they import, and the entries themselves.
function tags(entries) {
    const chunks = new Map();
    const visit = (name) => {
        if (chunks.has(name)) return;
        chunks.set(name, manifest[name]);
        manifest[name].imports?.forEach(visit);
    };
    entries.forEach(visit);

    const all = [...chunks.entries()];
    const styles = new Set(all.flatMap(([, chunk]) => chunk.css ?? []));
    const preloads = all.filter(([name]) => !entries.includes(name)).map(([, chunk]) => chunk.file);
    const scripts = entries.map((name) => manifest[name].file);

    return [
        ...[...styles].map((file) => `<link rel="stylesheet" href="/build/${file}">`),
        ...preloads.map((file) => `<link rel="modulepreload" href="/build/${file}">`),
        ...scripts.map((file) => `<script type="module" src="/build/${file}"></script>`),
    ].join('\n');
}
