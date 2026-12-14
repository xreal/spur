import {
    siBaidu,
    siBluesky,
    siBrave,
    siClaude,
    siDeepseek,
    siDiscord,
    siDuckduckgo,
    siEbay,
    siEcosia,
    siEtsy,
    siFacebook,
    siFlipboard,
    siGithub,
    siGmail,
    siGoogle,
    siGooglegemini,
    siGooglenews,
    siInstagram,
    siKagi,
    siMastodon,
    siMedium,
    siMessenger,
    siMeta,
    siMistralai,
    siNaver,
    siPerplexity,
    siPinterest,
    siProducthunt,
    siQuora,
    siQwant,
    siReddit,
    siSnapchat,
    siStartpage,
    siSubstack,
    siTelegram,
    siThreads,
    siTiktok,
    siTrustpilot,
    siTumblr,
    siTwitch,
    siVimeo,
    siVk,
    siWhatsapp,
    siX,
    siXing,
    siYcombinator,
    siYoutube,
    type SimpleIcon,
} from 'simple-icons';

/**
 * The mark of a brand a visit came from: a 24 × 24 path and a colour that stays readable on light and dark
 * surfaces alike.
 */
export type BrandMark = { title: string; path: string; color: string };

/**
 * A brand by the hosts that refer its visitors and the names campaigns tag it with: utm_source values and the
 * click ids its ads append. A host matches its subdomains too; `name.*` matches the brand's country domains.
 */
type Brand = { icon: SimpleIcon; hosts: string[]; sources?: string[] };

// The hosts mirror ingest/attribution.go. More specific hosts come first: Gemini, Gmail and Google News live on
// Google's domains. Brands Simple Icons doesn't carry (LinkedIn, Bing, ChatGPT, Amazon) show their own favicon.
const brands: Brand[] = [
    { icon: siGooglegemini, hosts: ['gemini.google.com', 'bard.google.com'], sources: ['gemini'] },
    { icon: siGmail, hosts: ['mail.google.com'], sources: ['gmail'] },
    { icon: siGooglenews, hosts: ['news.google.com'], sources: ['googlenews'] },
    {
        icon: siGoogle,
        hosts: ['google.*'],
        sources: ['google', 'adwords', 'gclid', 'gbraid', 'wbraid', 'dclid', 'srsltid'],
    },
    { icon: siMeta, hosts: ['meta.ai', 'meta.com'], sources: ['meta', 'fbclid'] },
    { icon: siMessenger, hosts: ['messenger.com'], sources: ['messenger'] },
    { icon: siFacebook, hosts: ['facebook.com', 'fb.com', 'fb.me'], sources: ['facebook', 'fb'] },
    { icon: siInstagram, hosts: ['instagram.com'], sources: ['instagram', 'ig', 'igshid'] },
    { icon: siThreads, hosts: ['threads.net', 'threads.com'], sources: ['threads'] },
    { icon: siWhatsapp, hosts: ['whatsapp.com', 'wa.me'], sources: ['whatsapp'] },
    { icon: siX, hosts: ['x.com', 'twitter.com', 't.co'], sources: ['x', 'twitter', 'twclid'] },
    { icon: siTiktok, hosts: ['tiktok.com'], sources: ['tiktok', 'ttclid'] },
    { icon: siPinterest, hosts: ['pinterest.*', 'pin.it'], sources: ['pinterest', 'epik'] },
    { icon: siSnapchat, hosts: ['snapchat.com'], sources: ['snapchat', 'sccid'] },
    { icon: siReddit, hosts: ['reddit.com', 'redd.it'], sources: ['reddit', 'rdt_cid'] },
    { icon: siYoutube, hosts: ['youtube.com', 'youtu.be'], sources: ['youtube', 'yt'] },
    { icon: siBluesky, hosts: ['bsky.app'], sources: ['bluesky'] },
    { icon: siMastodon, hosts: ['mastodon.social'], sources: ['mastodon'] },
    { icon: siTumblr, hosts: ['tumblr.com'], sources: ['tumblr'] },
    { icon: siTelegram, hosts: ['t.me', 'telegram.org'], sources: ['telegram'] },
    { icon: siDiscord, hosts: ['discord.com', 'discord.gg'], sources: ['discord'] },
    { icon: siTwitch, hosts: ['twitch.tv'], sources: ['twitch'] },
    { icon: siVimeo, hosts: ['vimeo.com'], sources: ['vimeo'] },
    { icon: siVk, hosts: ['vk.com'], sources: ['vk'] },
    { icon: siXing, hosts: ['xing.com'], sources: ['xing'] },
    { icon: siQuora, hosts: ['quora.com'], sources: ['quora'] },
    { icon: siMedium, hosts: ['medium.com'], sources: ['medium'] },
    { icon: siSubstack, hosts: ['substack.com'], sources: ['substack'] },
    { icon: siFlipboard, hosts: ['flipboard.com'], sources: ['flipboard'] },
    { icon: siDuckduckgo, hosts: ['duckduckgo.com'], sources: ['duckduckgo'] },
    { icon: siEcosia, hosts: ['ecosia.org'], sources: ['ecosia'] },
    { icon: siBrave, hosts: ['search.brave.com'], sources: ['brave'] },
    { icon: siQwant, hosts: ['qwant.com'], sources: ['qwant'] },
    { icon: siStartpage, hosts: ['startpage.com'], sources: ['startpage'] },
    { icon: siBaidu, hosts: ['baidu.com'], sources: ['baidu'] },
    { icon: siNaver, hosts: ['naver.com'], sources: ['naver'] },
    { icon: siKagi, hosts: ['kagi.com'], sources: ['kagi'] },
    { icon: siPerplexity, hosts: ['perplexity.ai'], sources: ['perplexity'] },
    { icon: siClaude, hosts: ['claude.ai'], sources: ['claude'] },
    { icon: siMistralai, hosts: ['chat.mistral.ai'], sources: ['mistral'] },
    { icon: siDeepseek, hosts: ['chat.deepseek.com'], sources: ['deepseek'] },
    { icon: siGithub, hosts: ['github.com'], sources: ['github'] },
    { icon: siYcombinator, hosts: ['news.ycombinator.com'], sources: ['hackernews', 'hn'] },
    { icon: siProducthunt, hosts: ['producthunt.com'], sources: ['producthunt'] },
    { icon: siTrustpilot, hosts: ['trustpilot.com'], sources: ['trustpilot'] },
    { icon: siEbay, hosts: ['ebay.*'], sources: ['ebay'] },
    { icon: siEtsy, hosts: ['etsy.com'], sources: ['etsy'] },
];

/** The brand behind a referrer's host or a campaign's source, if it is one of the big ones. */
export function brandOf(name: string): BrandMark | undefined {
    const key = name.toLowerCase().replace(/^www\./, '');
    return bySource.get(key) ?? byHost.find(({ matches }) => matches(key))?.mark;
}

const marked = brands.map((brand) => ({ ...brand, mark: markOf(brand.icon) }));
const bySource = new Map(marked.flatMap(({ sources = [], mark }) => sources.map((source) => [source, mark] as const)));
const byHost = marked.flatMap(({ hosts, mark }) => hosts.map((host) => ({ matches: hostMatcher(host), mark })));

function hostMatcher(host: string): (key: string) => boolean {
    if (!host.endsWith('.*')) return (key) => key === host || key.endsWith('.' + host);
    const pattern = new RegExp(`(^|\\.)${host.slice(0, -2).replaceAll('.', '\\.')}\\.([a-z]{2,6}|com?\\.[a-z]{2})$`);
    return (key) => pattern.test(key);
}

/**
 * A brand keeps its own colour where that colour stands out against the surface (3:1, as WCAG asks of graphics);
 * a mark too dark for dark mode or too light for light mode takes the text colour there instead.
 */
function markOf(icon: SimpleIcon): BrandMark {
    const hex = '#' + icon.hex;
    const onLight = contrast(hex, '#ffffff') >= 3 ? hex : 'var(--secondary)';
    const onDark = contrast(hex, '#19191d') >= 3 ? hex : 'var(--secondary)';
    return { title: icon.title, path: icon.path, color: `light-dark(${onLight}, ${onDark})` };
}

function contrast(a: string, b: string) {
    const [lighter, darker] = [luminance(a), luminance(b)].sort((x, y) => y - x);
    return (lighter + 0.05) / (darker + 0.05);
}

function luminance(hex: string) {
    const [r, g, b] = [1, 3, 5].map((i) => {
        const c = parseInt(hex.slice(i, i + 2), 16) / 255;
        return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
    });
    return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}
