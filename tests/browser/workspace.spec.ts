import { expect, test } from '@playwright/test';

test.use({ baseURL: process.env.ADMIN_URL ?? 'http://127.0.0.1:8000' });

test('a range is a draft until applied; closing a drilldown restores the filtered list', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto('/demo?view=products');
    const calendar = page.getByRole('button', { name: 'Select date range' });
    await calendar.click();
    await page.getByText('7 days', { exact: true }).click();
    await page.keyboard.press('Escape');
    await expect(page.locator('.metric').first()).toContainText('5,000');
    await calendar.click();
    await page.getByText('7 days', { exact: true }).click();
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
    await page.goto('/demo');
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
    await page.goto('/demo?view=products&sku=SR-108');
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
        await page.goto('/demo?view=overview');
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
    await page.goto('/demo?view=products');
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
