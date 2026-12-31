package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_11_000000_create_sites_tables", Run: createSitesTables},
	{Name: "2026_12_11_000001_create_webhook_tables", Run: createWebhookTables},
	{Name: "2026_12_11_000002_create_organization_user_table", Run: createOrganizationUserTable},
	{Name: "2026_12_12_000000_add_environment_to_sites_table", Run: addEnvironmentToSitesTable},
	{Name: "2026_12_12_000001_add_batch_to_webhook_outbox_table", Run: addBatchToWebhookOutboxTable},
	{Name: "2026_12_12_000002_add_timezone_to_sites_table", Run: addTimezoneToSitesTable},
	{Name: "2026_12_12_000003_create_monitors_tables", Run: createMonitorsTables},
	{Name: "2026_12_12_000004_add_performance_indexes", Run: addPerformanceIndexes},
	{Name: "2026_12_13_000000_create_boards_tables", Run: createBoardsTables},
	{Name: "2026_12_13_000001_create_alerts_tables", Run: createAlertsTables},
	{Name: "2026_12_13_000002_add_silenced_until_to_alerts", Run: addSilencedUntilToAlerts},
	{Name: "2026_12_13_000003_create_event_units_table", Run: createEventUnitsTable},
	{Name: "2026_12_14_000000_add_two_factor_to_users_table", Run: addTwoFactorToUsersTable},
	{Name: "2026_12_14_000002_create_invitations_table", Run: createInvitationsTable},
	{Name: "2026_12_14_000003_create_api_keys_table", Run: createAPIKeysTable},
	{Name: "2026_12_14_000004_create_share_links_table", Run: createShareLinksTable},
	{Name: "2026_12_15_000000_create_datasets_tables", Run: createDatasetsTables},
	{Name: "2026_12_15_000001_add_can_import_to_api_keys_table", Run: addCanImportToAPIKeysTable},
	{Name: "2026_12_28_000000_create_servers_tables", Run: createServersTables},
	{Name: "2026_12_28_000001_create_heartbeats_table", Run: createHeartbeatsTable},
}
