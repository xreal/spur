import { expect, test } from '@playwright/test';

test.use({ baseURL: process.env.ADMIN_URL ?? 'http://127.0.0.1:8000' });

test('a range is a draft until applied; closing a drilldown restores the filtered list', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto('/demo?shop=forma&view=products');
    const calendar = page.getByRole('button', { name: 'Select date range' });
    await calendar.click();
    await page.locator('.dates').getByText('7 days', { exact: true }).click();
    await page.keyboard.press('Escape');
    await expect(page.locator('.metric').first()).toContainText('5,000');
    await calendar.click();
    await page.locator('.dates').getByText('7 days', { exact: true }).click();
    await page.getByText('Apply', { exact: true }).click();
    await expect(page).toHaveURL(/from=/);
    const search = page.getByRole('searchbox');
    await search.fill('chair');
    const trigger = page.getByRole('button', { name: /Fjord lounge chair FJ/ });
    await trigger.focus();
    await page.keyboard.press('Enter');
    await page.getByRole('button', { name: 'Next product' }).click();
    await expect(page.getByRole('dialog')).toContainText('Sora armchair');
    await page.goBack();
    await expect(page.getByRole('dialog')).toHaveCount(0);
    await expect(search).toHaveValue('chair');
    await expect(page).toHaveURL(/from=.*to=[\d-]+$/);
    await expect(page.locator('#row-SR-108')).toBeFocused();
});

test('the overview drills into a product and Back returns with the period intact', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto('/demo?shop=forma');
    await page.getByRole('button', { name: 'Last 7 days' }).click();
    await expect(page).toHaveURL(/from=/);
    const products = page.getByRole('region', { name: 'Top products' });
    await products.getByRole('button', { name: /Sora armchair/ }).click();
    await expect(page.getByRole('dialog')).toContainText('Sora armchair');
    await page.goBack();
    await expect(page.getByRole('dialog')).toHaveCount(0);
    await expect(products).toBeVisible();
    await expect(page.getByRole('button', { name: 'Last 7 days' })).toHaveAttribute('aria-pressed', 'true');
});

test('selection survives docking and Escape closes one layer at a time', async ({ page }) => {
    await page.setViewportSize({ width: 1679, height: 970 });
    await page.goto('/demo?shop=forma&view=products&sku=SR-108');
    await expect(page.getByRole('dialog')).toContainText('40%');
    await page.setViewportSize({ width: 1680, height: 970 });
    const inspector = page.getByRole('complementary', { name: 'Inspector' });
    await expect(inspector).toContainText('Sora armchair');
    await expect(page.getByRole('dialog')).toHaveCount(0);
    await page.getByRole('button', { name: 'Select date range' }).click();
    await page.keyboard.press('Escape');
    await expect(page.locator('.dates')).toHaveCount(0);
    await expect(inspector).toContainText('Sora armchair');
    await page.keyboard.press('Escape');
    await expect(page.locator('#row-SR-108')).toBeFocused();
    await expect(page).not.toHaveURL(/sku=/);
});

test.describe('tablet navigation', () => {
    test.use({ hasTouch: true, viewport: { width: 768, height: 1024 }, reducedMotion: 'reduce' });
    test('stock view, touch inspection and isolated shop switch', async ({ page }) => {
        await page.goto('/demo?shop=forma&view=overview');
        await page.getByRole('button', { name: 'Affected products' }).tap();
        await expect(page.locator('tbody tr')).toHaveCount(4);
        await page.locator('.product').first().tap();
        const dialog = page.getByRole('dialog');
        await expect(dialog).toContainText('Sora armchair');
        await expect(dialog).toHaveCSS('transition-duration', '0s');
        await page.getByRole('button', { name: 'Close details' }).tap();
        await expect(dialog).toHaveCount(0);
        await page.getByRole('button', { name: 'Open navigation' }).tap();
        await page.getByRole('button', { name: 'Switch shop' }).tap();
        await page.getByText('Atelier Oslo', { exact: true }).tap();
        await expect(page).toHaveURL(/shop=atelier/);
        await expect(page.locator('.crumb')).toHaveText('Atelier Oslo');
        await expect(dialog).toHaveCount(0);
    });
});

test('phone starts compact and keeps theme, comparison and favorites scoped correctly', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto('/demo?shop=forma&view=products');
    await expect(page.locator('.chart')).toHaveCount(0);
    await page.getByText('Show trend').click();
    await expect(page.locator('.chart svg').first()).toBeVisible();
    await page.getByRole('button', { name: 'Select date range' }).click();
    await page.getByLabel('Compare to previous period').uncheck();
    await page.getByText('Apply', { exact: true }).click();
    await expect(page.locator('.delta')).toHaveCount(0);
    await page.getByRole('button', { name: 'Star Halo table lamp' }).click();
    await page.getByRole('button', { name: 'Open navigation' }).click();
    await page.getByRole('button', { name: 'Appearance' }).click();
    await page.getByRole('menuitemradio', { name: 'Dark' }).click();
    await page.getByRole('button', { name: 'Starred', exact: true }).click();
    await expect(page.locator('tbody tr')).toHaveCount(1);
    await page.reload();
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
    await expect(page.locator('tbody tr')).toHaveCount(1);
    await expect(page.locator('.delta')).toHaveCount(0);
    await page.getByRole('button', { name: 'Open navigation' }).click();
    await page.getByRole('button', { name: 'Switch shop' }).click();
    await page.getByRole('menuitemradio', { name: 'Atelier Oslo' }).click();
    await expect(page.locator('.empty')).toContainText('Star a product');
});

test('the running day stands against two earlier ones, and a figure tells what moved it', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 950 });
    await page.goto('/demo');
    await expect(page.getByRole('heading', { name: 'Today' })).toBeVisible();
    await expect(page.locator('.page-title')).toContainText('Comparisons stop at 14:00.');
    const trend = page.getByRole('region', { name: 'Net sales' });
    await expect(trend.locator('.line-keys li')).toHaveCount(3);

    await page.getByRole('button', { name: /^Orders/ }).click();
    const orders = page.getByRole('region', { name: 'Orders', exact: true });
    await expect(orders.locator('.reasons li')).toHaveCount(2);

    // A third comparison takes the place of the second.
    const compare = page.getByRole('button', { name: /^Compare vs\./ });
    await compare.click();
    await page.getByRole('menuitemcheckbox', { name: /^Last year/ }).click();
    await expect(page).toHaveURL(/compare=previous%2Cyear/);
    await page.getByRole('menuitemcheckbox', { name: 'No comparison' }).click();
    await expect(page.locator('.tile-against')).toHaveCount(0);
    await expect(orders.locator('.reasons')).toHaveCount(0);
});

for (const width of [360, 390, 768, 1024, 1100, 1280, 1440, 1920]) {
    // Large amounts with long headings, then a day of last year against the two longest names.
    const periods = [
        `from=${daysAgo(90)}&to=${daysAgo(1)}`,
        `from=${daysAgo(1)}&to=${daysAgo(1)}`,
        `from=${daysAgo(370)}&to=${daysAgo(370)}&compare=month,year`,
    ];
    test(`nothing in the overview is cut off at ${width} px`, async ({ page }) => {
        await page.setViewportSize({ width, height: 900 });
        for (const period of periods) {
            await page.goto('/demo?' + period);
            await expect(page.locator('.trend svg').first()).toBeVisible();
            const cut = await page.evaluate(() => {
                const figures =
                    '.tile-body, .tile-against > span, .bar-list td, .steps td, .statement td, .now dd, .reasons li > *';
                // Products may be longer than any place; channels and steps are known and have to fit.
                const names = 'section[aria-label="Channels"] .name > span, .steps th';
                return [...document.querySelectorAll<HTMLElement>(figures + ',' + names)]
                    .filter((el) => el.offsetParent)
                    .filter((el) => {
                        const card = el.closest('.panel')!.getBoundingClientRect();
                        const { left, right } = el.getBoundingClientRect();
                        return el.scrollWidth > el.clientWidth + 1 || left < card.left || right > card.right;
                    })
                    .map((el) => el.textContent);
            });
            expect(cut, period).toEqual([]);
            expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBe(0);
        }
    });
}

function daysAgo(days: number) {
    const now = new Date();
    return new Date(Date.UTC(now.getFullYear(), now.getMonth(), now.getDate() - days)).toISOString().slice(0, 10);
}
