// The public face of the product: the landing page and the demo, answered the
// way the app answers Inertia (an HTML shell first, JSON on X-Inertia visits),
// and the installer's short address. Everything else is a static asset.
import site from './dist/pages.json';

const { shells, version } = site;

const components = { '/': 'Landing', '/demo': 'Workspace' };

// Short addresses the installer prints, so a terminal shows a link worth typing.
const guides = { '/dns': '#point-a-domain-at-your-server' };

export default {
    fetch(request, env) {
        const url = new URL(request.url);

        if (url.hostname === env.INSTALLER_HOST) return Response.redirect(env.INSTALLER_URL, 302);
        if (url.hostname !== env.HOST || url.protocol !== 'https:') {
            return Response.redirect(`https://${env.HOST}${url.pathname}${url.search}`, 301);
        }

        if (guides[url.pathname]) return Response.redirect(env.REPOSITORY + guides[url.pathname], 302);

        const component = components[url.pathname];
        if (!component) return env.ASSETS.fetch(request);

        return respond(request, page(component, url, env));
    },
};

function page(component, url, env) {
    return {
        component,
        props: {
            auth: { user: null },
            errors: {},
            head: [`<title data-inertia="title">${env.APP_NAME}</title>`],
            name: env.APP_NAME,
            repository: env.REPOSITORY,
            status: null,
        },
        url: url.pathname + url.search,
        version,
        sharedProps: ['auth', 'errors', 'head', 'name', 'status'],
        preserveBigIntegers: true,
        encryptHistory: true,
    };
}

function respond(request, page) {
    const headers = { 'X-Content-Type-Options': 'nosniff', 'X-Frame-Options': 'SAMEORIGIN', Vary: 'X-Inertia' };

    if (!request.headers.has('X-Inertia')) {
        const html = shells[page.component]
            .replace('{{head}}', page.props.head.join(''))
            .replace(
                '{{body}}',
                `<script data-page="app" type="application/json">${json(page)}</script><div id="app"></div>`,
            );

        return new Response(html, { headers: { ...headers, 'Content-Type': 'text/html; charset=utf-8' } });
    }

    // A tab opened before the last deploy reloads instead of mixing builds.
    if (request.headers.get('X-Inertia-Version') !== version) {
        return new Response(null, { status: 409, headers: { 'X-Inertia-Location': request.url } });
    }

    return Response.json(page, { headers: { ...headers, 'X-Inertia': 'true' } });
}

// Inside a <script> element nothing may close it early.
function json(value) {
    return JSON.stringify(value).replaceAll('<', '\\u003c');
}
