import { Head, Link } from '@inertiajs/react';
import {
    ArrowDown,
    ArrowUpRight,
    ChartNoAxesColumn,
    CirclePlay,
    CreditCard,
    Gauge,
    Search,
    Megaphone,
    ShoppingBag,
    Plus,
    RotateCcw,
    Server,
    PackageSearch,
    ShieldCheck,
    Store,
} from 'lucide-react';
import { useMemo, useState, useRef } from 'react';
import Trend from '@/charts/Trend';
import Delta from '@/components/Delta';
import useMediaQuery from '@/lib/useMediaQuery';
import { demoProducts } from '@/workspace/catalog';
import { lastDays } from '@/lib/period';
import { overview } from '@/overview/demo';
import { summarize, trends, type PulseKey } from '@/overview/pulse';
import { demoShops, yesterday } from '@/workspace/report';
import '../../css/landing.css';

const questions = [
    [
        'Brauche ich einen Account für die Demo?',
        'Nein. Die Demo öffnet sich direkt mit Beispieldaten. Wechsle den Shop, vergleiche Zeiträume oder öffne ein Produkt für die Detailansicht.',
    ],
    [
        'Wie kommen die Daten aus meinem Shop?',
        'Ein kleines Skript erfasst Besuche und Aktionen im Shop. Für die Umsatzanalyse meldet dein Shopsystem Bestellungen und Erstattungen direkt an den Server.',
    ],
    [
        'Was passiert, wenn der Browser die Bestellung nicht meldet?',
        'Für den Umsatz zählt die signierte Meldung deines angebundenen Shopsystems. Meldet der Shop dieselbe Bestellung zweimal, zählt sie nur einmal. Fehlen Browserdaten, kann der Weg zum Kauf trotzdem unvollständig sein.',
    ],
    [
        'Funktioniert die Analyse ohne Cookies?',
        'Ja. Die Basisanalyse verwendet weder Cookies noch lokalen Speicher. Sie zählt Besuche mit täglich wechselnden Kennungen, ohne IP-Adressen zu speichern.',
    ],
    [
        'Wo liegen meine Daten?',
        'Du betreibst die Anwendung auf deinem eigenen Server. Die Analysedaten liegen in deiner ClickHouse-Datenbank. Ein externer Analysedienst ist nicht erforderlich.',
    ],
];

function DemoLink() {
    return (
        <Link className="landing-button primary" href="/demo">
            <CirclePlay size={19} />
            Demo ausprobieren
        </Link>
    );
}

export default function Landing({ name, repository }: { name: string; repository: string }) {
    const waves = useRef<SVGSVGElement>(null);
    const followPointer = useMediaQuery('(pointer: fine) and (prefers-reduced-motion: no-preference)');
    return (
        <div className="landing" data-theme="light" lang="de" id="start">
            <Head title={name + ' · Shop-Analytics vom ersten Klick bis zur Retoure'}>
                <meta
                    name="description"
                    content="Verfolge den Kaufweg und sieh, wie viel Umsatz nach Erstattungen bleibt. Direkt aus deinem Shopsystem, auf deinem eigenen Server. Jetzt mit Beispieldaten ausprobieren."
                />
            </Head>
            <header>
                <a className="landing-logo" href="#start">
                    <img src="/mark.svg" alt="" width="39" height="39" />
                    {name}
                </a>
                <nav aria-label="Hauptnavigation">
                    <a href="#vorschau">Vorschau</a>
                    <a href="#funktionen">Funktionen</a>
                    <a href="#faq">FAQ</a>
                </nav>
                <div className="landing-account">
                    <a className="landing-source" href={repository}>
                        GitHub
                    </a>
                    <Link className="landing-button compact" href="/demo">
                        Demo öffnen <ArrowUpRight size={16} />
                    </Link>
                </div>
            </header>
            <main>
                <div
                    onPointerMove={
                        followPointer
                            ? (event) => {
                                  const x = event.clientX / window.innerWidth - 0.5;
                                  const y = event.clientY / window.innerHeight - 0.5;
                                  waves.current?.style.setProperty('translate', `${x * 64}px ${y * 52}px`);
                              }
                            : undefined
                    }
                >
                    <section className="landing-hero">
                        <div className="landing-tag">
                            <ChartNoAxesColumn size={15} /> E-Commerce Analytics
                        </div>
                        <h1>
                            Vom ersten Klick
                            <br />
                            <em>bis zur Retoure.</em>
                        </h1>
                        <p>
                            {name} verbindet den Kaufweg im Browser mit bestätigten Bestellungen aus deinem Shop. So
                            siehst du, wo Kunden abspringen und was nach Erstattungen bleibt.
                        </p>
                        <div className="landing-actions">
                            <DemoLink />
                            <a className="landing-button" href="#warum">
                                Warum {name}? <ArrowDown size={16} />
                            </a>
                        </div>
                    </section>
                    <div className="landing-stage">
                        <Waves ref={waves} />
                        <Preview />
                    </div>
                </div>
                <section id="warum">
                    <h2>Warum {name}?</h2>
                    <div className="landing-benefits">
                        <article>
                            <ShieldCheck size={23} />
                            <h3>Umsatz direkt aus dem Shop</h3>
                            <p>
                                100 € bestellt, 30 € erstattet? {name} zeigt 70 € Umsatz. Auch wenn der Käufer nach der
                                Zahlung die Bestätigungsseite nie öffnet.
                            </p>
                        </article>
                        <article>
                            <PackageSearch size={23} />
                            <h3>Nachfrage, die du sonst übersiehst</h3>
                            <p>
                                Eine Bestellung zeigt dir, was sich verkauft. {name} zeigt auch, was Kunden vergeblich
                                suchen und welche ausverkauften Produkte sie aufrufen.
                            </p>
                        </article>
                        <article>
                            <Server size={23} />
                            <h3>Dein Server, deine Daten</h3>
                            <p>
                                Du betreibst {name} selbst. Die Basisanalyse kommt ohne Cookies aus und speichert keine
                                IP-Adressen. Deine Shopdaten bleiben bei dir.
                            </p>
                        </article>
                    </div>
                </section>
                <Scenarios />
                <Stock />
                <ShopInsights />
                <section id="faq">
                    <h2>Häufige Fragen</h2>
                    <div>
                        {questions.map(([question, answer]) => (
                            <details key={question}>
                                <summary>
                                    {question}
                                    <Plus size={20} />
                                </summary>
                                <p>{answer}</p>
                            </details>
                        ))}
                    </div>
                </section>
            </main>
            <footer>
                <a className="landing-logo" href="#start">
                    <img src="/mark.svg" alt="" width="33" height="33" />
                    {name}
                </a>
                <DemoLink />
            </footer>
        </div>
    );
}

function Waves({ ref }: { ref: React.Ref<SVGSVGElement> }) {
    return (
        <svg
            ref={ref}
            className="landing-waves"
            aria-hidden="true"
            viewBox="0 0 1440 500"
            preserveAspectRatio="none"
            fill="none"
            stroke="currentColor"
        >
            {Array.from({ length: 56 }, (_, i) => (
                <path
                    key={i}
                    d={`M-20 ${28 + i * 5} C230 ${30 - i * 2.7} 240 ${475 + i * 2} 710 370 S1190 ${-45 + i * 6} 1460 ${143 - i * 2.5}`}
                />
            ))}
        </svg>
    );
}

const count = new Intl.NumberFormat('de-DE');
const euro = new Intl.NumberFormat('de-DE', { style: 'currency', currency: 'EUR', maximumFractionDigits: 0 });
const percent = new Intl.NumberFormat('de-DE', { style: 'percent', maximumFractionDigits: 2 });
const day = new Intl.DateTimeFormat('de-DE', { day: 'numeric', month: 'short' });
const formatDay = (date: Date) => day.format(date);
const figures: Partial<Record<PulseKey, { label: string; format: (value: number) => string }>> = {
    revenue: { label: 'Nettoumsatz', format: (cents) => euro.format(cents / 100) },
    orders: { label: 'Bestellungen', format: (value) => count.format(value) },
    visitors: { label: 'Besucher', format: (value) => count.format(value) },
    conversion: { label: 'Conversion', format: (value) => percent.format(value) },
};
const shop = demoShops[0].name;

function Preview() {
    const [range, setRange] = useState(30);
    const [selected, setSelected] = useState('revenue');
    const { metrics, series } = useMemo(() => {
        const { pulse } = overview(lastDays(range, yesterday), shop);
        const metrics = summarize(pulse).flatMap((metric) => {
            const figure = figures[metric.key];
            return figure ? [{ ...metric, ...figure }] : [];
        });
        return { metrics, series: trends(pulse) };
    }, [range]);
    const metric = metrics.find((m) => m.key === selected) ?? metrics[0];

    return (
        <section id="vorschau" aria-label="Interaktive Vorschau">
            <div className="preview-head">
                <Store size={19} />
                {shop}
                <span>Demo</span>
                <div role="group" aria-label="Zeitraum">
                    {[7, 30, 90].map((days) => (
                        <button key={days} aria-pressed={range === days} onClick={() => setRange(days)}>
                            {days} Tage
                        </button>
                    ))}
                </div>
            </div>
            <div className="preview-metrics">
                {metrics.map(({ key, label, icon: Icon, current, previous, format }) => (
                    <button key={key} aria-pressed={selected === key} onClick={() => setSelected(key)}>
                        <span>
                            <Icon size={16} />
                            {label}
                        </span>
                        <strong>{current === null ? '–' : format(current)}</strong>
                        {current !== null && previous !== null && <Delta current={current} previous={previous} />}
                    </button>
                ))}
            </div>
            <div className="chart">
                <Trend
                    days={series[metric.key]}
                    label={metric.label}
                    format={metric.format}
                    axis={metric.format}
                    formatDate={formatDay}
                    compare
                />
                <div className="legend">
                    <span>Letzte {range} Tage</span>
                    <span>Vorperiode</span>
                </div>
            </div>
        </section>
    );
}

const month = lastDays(30, yesterday);
const scenarios = [
    { icon: CreditCard, label: 'Checkout' },
    { icon: ShoppingBag, label: 'Warenkorb' },
    { icon: RotateCcw, label: 'Retouren' },
];

function Scenarios() {
    const [active, setActive] = useState('Checkout');
    const [reduction, setReduction] = useState(10);
    const { visits, revenue, orders, refunds } = useMemo(() => overview(month, shop).pulse.current, []);
    const returns = active === 'Retouren';
    const checkout = active === 'Checkout';
    const dropoffs = checkout ? visits.checkedOut - visits.purchased : visits.carted - visits.checkedOut;
    const recovered = Math.round((dropoffs * reduction) / 100);
    const extraOrders = checkout ? recovered : Math.round((recovered * visits.purchased) / visits.checkedOut);
    const amount = returns ? (refunds * reduction) / 100 : (extraOrders * revenue) / orders;
    return (
        <section id="funktionen">
            <div>
                <h2>Wo geht Umsatz verloren?</h2>
                <p>
                    Was wäre, wenn zehn Prozent weniger Kunden den Kauf abbrechen? Wähle ein Szenario und zieh am
                    Regler, um den möglichen Mehrumsatz zu sehen.
                </p>
                <div className="scenario-options">
                    {scenarios.map(({ label, icon: Icon }) => (
                        <button key={label} aria-pressed={active === label} onClick={() => setActive(label)}>
                            <Icon size={17} />
                            {label}
                        </button>
                    ))}
                </div>
            </div>
            <div className="scenario-panel">
                <small>Rechenbeispiel · {shop} · 30 Tage</small>
                <p>
                    {returns ? (
                        <>
                            Der Shop hat <b>{euro.format(refunds / 100)}</b> an Kunden zurückgezahlt.
                        </>
                    ) : (
                        <>
                            <b>
                                {count.format(dropoffs)} {checkout ? 'Checkouts' : 'Warenkörbe'}
                            </b>{' '}
                            {checkout ? 'endeten ohne Bestellung.' : 'erreichten den Checkout nicht.'}
                        </>
                    )}
                </p>
                <label htmlFor="reduction">
                    {returns ? 'Weniger Erstattungen' : 'Weniger Abbrüche'}
                    <b>{reduction} %</b>
                </label>
                <input
                    id="reduction"
                    type="range"
                    min="0"
                    max="30"
                    value={reduction}
                    aria-valuetext={reduction + ' Prozent'}
                    onChange={(event) => setReduction(event.target.valueAsNumber)}
                />
                <output htmlFor="reduction">+{euro.format(amount / 100)}</output>
                <small>
                    {returns ? (
                        'Mehr Umsatz bei gleichbleibenden Verkäufen.'
                    ) : (
                        <>
                            Ca. {count.format(extraOrders)} zusätzliche Bestellungen bei{' '}
                            {euro.format(revenue / orders / 100)} pro Kauf nach Erstattungen
                            {!checkout && ' und gleicher Abschlussrate im Checkout'}.
                        </>
                    )}
                </small>
            </div>
        </section>
    );
}

function Stock() {
    const products = useMemo(
        () =>
            demoProducts(month, shop)
                .filter((p) => p.unavailable)
                .sort((a, b) => b.unavailable - a.unavailable),
        [],
    );
    const [product, setProduct] = useState(products[0]);
    return (
        <section className="landing-stock">
            <div>
                <h2>Was solltest du nachbestellen?</h2>
                <p>
                    Bei {percent.format(product.unavailable / product.views)} der {count.format(product.views)} Aufrufe
                    war „{product.name}“ ausverkauft. Vergleiche die Produkte im Demo-Shop oder öffne die Detailansicht.
                </p>
                <Link href={'/demo?shop=forma&view=products&sku=' + product.sku}>
                    Produkt ansehen <ArrowUpRight size={17} />
                </Link>
            </div>
            <div className="stock-sample">
                <h3>Aufrufe ausverkaufter Produkte</h3>
                <small>{shop} · Letzte 30 Tage</small>
                {products.map((item) => (
                    <button key={item.sku} onClick={() => setProduct(item)} aria-pressed={item === product}>
                        <span>{item.name}</span>
                        <b>{count.format(item.unavailable)}</b>
                        <span style={{ inlineSize: (item.unavailable / products[0].unavailable) * 100 + '%' }} />
                    </button>
                ))}
            </div>
        </section>
    );
}

const channelLabels: Record<string, string> = {
    organic_search: 'Organische Suche',
    direct: 'Direktzugriffe',
    paid_search: 'Bezahlte Suche',
    email: 'E-Mail',
    organic_social: 'Social Media',
    referral: 'Verweise',
};

function ShopInsights() {
    const [selected, setSelected] = useState(shop);
    const { revenue, searches, speed } = useMemo(() => overview(month, selected), [selected]);
    const reports = [
        {
            icon: Megaphone,
            title: 'Verkaufskanäle',
            caption: 'Umsatz nach Erstattungen',
            rows: revenue.channels
                .slice(0, 4)
                .map(({ key, total }) => ({ label: channelLabels[key] ?? key, value: euro.format(total / 100) })),
        },
        {
            icon: Search,
            title: 'Suche ohne Treffer',
            caption: 'Anzahl der Suchanfragen',
            rows: searches.slice(0, 4).map(({ query, searches }) => ({ label: query, value: count.format(searches) })),
        },
        {
            icon: Gauge,
            title: 'Ladezeit und Käufe',
            caption: 'Kaufrate nach Ladezeit der ersten Seite',
            rows: speed.map(({ above, upTo, purchased, visits }) => {
                const start = count.format(above / 1000);
                const end = upTo && count.format(upTo / 1000);
                return {
                    label: !end ? 'Über ' + start + ' s' : above ? start + '–' + end + ' s' : 'Bis ' + end + ' s',
                    value: percent.format(purchased / visits),
                };
            }),
        },
    ];

    return (
        <section className="shop-insights" aria-label="Weitere Shop-Auswertungen">
            <h2>Jeder Shop hat andere Stärken.</h2>
            <p>Wechsle den Demo-Shop und vergleiche die letzten 30 Tage.</p>
            <div role="group" aria-label="Demo-Shop">
                {demoShops.map(({ name }) => (
                    <button key={name} aria-pressed={name === selected} onClick={() => setSelected(name)}>
                        {name}
                    </button>
                ))}
            </div>
            <div className="insight-grid">
                {reports.map(({ icon: Icon, title, caption, rows }) => (
                    <article key={title}>
                        <Icon size={22} />
                        <h3>{title}</h3>
                        <small>{caption}</small>
                        <dl>
                            {rows.map(({ label, value }) => (
                                <div key={label}>
                                    <dt>{label}</dt>
                                    <dd>{value}</dd>
                                </div>
                            ))}
                        </dl>
                    </article>
                ))}
            </div>
        </section>
    );
}
