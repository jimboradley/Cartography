PRAGMA foreign_keys=OFF;
BEGIN TRANSACTION;
CREATE TABLE "item_history" (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			workspace_id INTEGER NOT NULL DEFAULT 1,
			name TEXT NOT NULL COLLATE NOCASE,
			last_section_id INTEGER,
			usage_count INTEGER DEFAULT 1,
			last_used_at INTEGER DEFAULT (strftime('%s', 'now')),
			UNIQUE(workspace_id, name COLLATE NOCASE)
		);
INSERT INTO "item_history" VALUES(1,2,'fixture-alpha milk',2,1,1767225600);
INSERT INTO "item_history" VALUES(2,3,'fixture-beta milk',4,1,1767225600);
INSERT INTO "item_history" VALUES(3,3,'Oat milk',4,1,1767225600);
CREATE TABLE item_list_history (
		workspace_id INTEGER NOT NULL,
		list_id INTEGER NOT NULL,
		name TEXT NOT NULL COLLATE NOCASE,
		last_section_id INTEGER NOT NULL,
		last_used_at INTEGER NOT NULL DEFAULT (strftime('%s', 'now')),
		PRIMARY KEY (workspace_id, list_id, name COLLATE NOCASE),
		FOREIGN KEY (list_id) REFERENCES lists(id) ON DELETE CASCADE,
		FOREIGN KEY (last_section_id) REFERENCES sections(id) ON DELETE CASCADE
	);
INSERT INTO "item_list_history" VALUES(3,2,'Oat milk',4,1767225600);
CREATE TABLE item_list_history_migrations (
		name TEXT PRIMARY KEY,
		applied_at INTEGER NOT NULL DEFAULT (strftime('%s', 'now'))
	);
INSERT INTO "item_list_history_migrations" VALUES('item_list_history_backfill_v1',1767225600);
CREATE TABLE items (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		section_id INTEGER NOT NULL,
		name TEXT NOT NULL,
		description TEXT DEFAULT '',
		completed BOOLEAN DEFAULT FALSE,
		uncertain BOOLEAN DEFAULT FALSE,
		sort_order INTEGER NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at INTEGER DEFAULT (strftime('%s', 'now')), quantity INTEGER DEFAULT 0,
		FOREIGN KEY (section_id) REFERENCES sections(id) ON DELETE CASCADE
	);
INSERT INTO "items" VALUES(1,2,'fixture-alpha milk','',1,1,0,'2026-01-01 00:00:00',1767225600,2);
INSERT INTO "items" VALUES(2,4,'fixture-beta milk','',0,0,0,'2026-01-01 00:00:00',1767225600,1);
CREATE TABLE lists (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			sort_order INTEGER NOT NULL,
			is_active BOOLEAN DEFAULT FALSE,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at INTEGER DEFAULT (strftime('%s', 'now'))
		, icon TEXT DEFAULT '🛒', show_completed BOOLEAN DEFAULT TRUE, sort_mode TEXT NOT NULL DEFAULT 'manual', workspace_id INTEGER NOT NULL DEFAULT 1);
INSERT INTO "lists" VALUES(1,'fixture-alpha list',0,0,'2026-01-01 00:00:00',1767225600,'🛒',1,'manual',2);
INSERT INTO "lists" VALUES(2,'fixture-beta list',0,0,'2026-01-01 00:00:00',1767225600,'🛒',1,'manual',3);
INSERT INTO "lists" VALUES(3,'Weekend',1,0,'2026-01-01 00:00:00',1767225600,'🛒',1,'manual',2);
CREATE TABLE offline_entity_ids (
		client_id TEXT NOT NULL,
		entity TEXT NOT NULL,
		temporary_id INTEGER NOT NULL,
		server_id INTEGER NOT NULL,
		PRIMARY KEY (client_id, entity, temporary_id)
	);
INSERT INTO "offline_entity_ids" VALUES('11111111-1111-4111-8111-111111111111','item',-1,1);
CREATE TABLE offline_operations (
		client_id TEXT NOT NULL,
		operation_id TEXT NOT NULL,
		request_hash TEXT NOT NULL,
		server_id INTEGER NOT NULL,
		created_at INTEGER NOT NULL DEFAULT (strftime('%s', 'now')),
		PRIMARY KEY (client_id, operation_id)
	);
INSERT INTO "offline_operations" VALUES('11111111-1111-4111-8111-111111111111','22222222-2222-4222-8222-222222222222','5a232192123949563ba964e397e7ceab313da935f11b42027726a05660d6e763',1,1767225600);
CREATE TABLE sections (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		sort_order INTEGER NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at INTEGER DEFAULT (strftime('%s', 'now'))
	, list_id INTEGER REFERENCES lists(id) ON DELETE CASCADE);
INSERT INTO "sections" VALUES(1,'Uncategorized',0,'2026-01-01 00:00:00',1767225600,1);
INSERT INTO "sections" VALUES(2,'fixture-alpha section',1,'2026-01-01 00:00:00',1767225600,1);
INSERT INTO "sections" VALUES(3,'Uncategorized',0,'2026-01-01 00:00:00',1767225600,2);
INSERT INTO "sections" VALUES(4,'fixture-beta section',1,'2026-01-01 00:00:00',1767225600,2);
INSERT INTO "sections" VALUES(5,'Uncategorized',0,'2026-01-01 00:00:00',1767225600,3);
CREATE TABLE sessions (
		id TEXT PRIMARY KEY,
		expires_at INTEGER NOT NULL
	, user_id INTEGER, workspace_id INTEGER);
INSERT INTO "sessions" VALUES('fixture-session-alpha',4102444800,1,2);
CREATE TABLE single_user_credentials (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			password_hash TEXT,
			legacy_migration_complete BOOLEAN NOT NULL DEFAULT FALSE,
			updated_at INTEGER NOT NULL DEFAULT (strftime('%s', 'now'))
		);
INSERT INTO "single_user_credentials" VALUES(1,NULL,0,1767225600);
CREATE TABLE template_items (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			template_id INTEGER NOT NULL,
			section_name TEXT NOT NULL,
			name TEXT NOT NULL,
			description TEXT DEFAULT '',
			sort_order INTEGER NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (template_id) REFERENCES templates(id) ON DELETE CASCADE
		);
INSERT INTO "template_items" VALUES(1,1,'Dairy','Oat milk','Unsweetened',0,'2026-01-01 00:00:00');
CREATE TABLE templates (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			description TEXT DEFAULT '',
			sort_order INTEGER NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at INTEGER DEFAULT (strftime('%s', 'now'))
		, workspace_id INTEGER NOT NULL DEFAULT 1);
INSERT INTO "templates" VALUES(1,'Fixture pantry','Representative saved list',0,'2026-01-01 00:00:00',1767225600,2);
CREATE TABLE users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT NOT NULL UNIQUE COLLATE NOCASE,
			display_name TEXT NOT NULL,
			password_hash TEXT NOT NULL,
			is_admin BOOLEAN NOT NULL DEFAULT FALSE,
			created_at INTEGER NOT NULL DEFAULT (strftime('%s', 'now'))
		);
INSERT INTO "users" VALUES(1,'fixture-alpha-user','fixture-alpha','$2a$10$5UKwaDayGTf8h21XKAyXZ.O0DUj5ZNRItMNihGpcUVWFglFPiVHtm',0,1767225600);
INSERT INTO "users" VALUES(2,'fixture-beta-user','fixture-beta','$2a$10$5UKwaDayGTf8h21XKAyXZ.O0DUj5ZNRItMNihGpcUVWFglFPiVHtm',0,1767225600);
CREATE TABLE webhook_outbox (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		event TEXT NOT NULL,
		payload BLOB NOT NULL,
		attempts INTEGER NOT NULL DEFAULT 0,
		available_at INTEGER NOT NULL DEFAULT (strftime('%s', 'now')),
		last_error TEXT DEFAULT '',
		created_at INTEGER NOT NULL DEFAULT (strftime('%s', 'now'))
	);
INSERT INTO "webhook_outbox" VALUES(1,'item.created',X'7B226964223A223131313131313131313131313131313131313131313131313131313131313131222C226576656E74223A226974656D2E63726561746564222C2274696D657374616D70223A22323032362D30312D30315430303A30303A30305A222C2264617461223A7B226974656D223A7B226964223A312C226E616D65223A22666978747572652D616C706861206D696C6B227D7D7D',2,1767225600,'fixture-only prior delivery failure',1767225600);
CREATE TABLE workspace_members (
			workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			role TEXT NOT NULL DEFAULT 'member',
			PRIMARY KEY (workspace_id, user_id)
		);
INSERT INTO "workspace_members" VALUES(2,1,'owner');
INSERT INTO "workspace_members" VALUES(3,2,'owner');
CREATE TABLE workspaces (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			created_at INTEGER NOT NULL DEFAULT (strftime('%s', 'now'))
		, icon TEXT NOT NULL DEFAULT '🏠');
INSERT INTO "workspaces" VALUES(1,'Home',1767225600,'🏠');
INSERT INTO "workspaces" VALUES(2,'fixture-alpha',1767225600,'🏠');
INSERT INTO "workspaces" VALUES(3,'fixture-beta',1767225600,'🏠');
CREATE INDEX idx_items_section_completed ON items(section_id, completed, sort_order);
CREATE INDEX idx_sections_order ON sections(sort_order);
CREATE INDEX idx_item_list_history_list ON item_list_history(workspace_id, list_id, last_used_at DESC);
CREATE INDEX idx_sessions_expires ON sessions(expires_at);
CREATE INDEX idx_webhook_outbox_delivery ON webhook_outbox(id, available_at);
CREATE INDEX idx_lists_order ON lists(sort_order);
CREATE INDEX idx_lists_active ON lists(is_active);
CREATE INDEX idx_sections_list ON sections(list_id, sort_order);
CREATE INDEX idx_templates_order ON templates(sort_order);
CREATE INDEX idx_template_items_template ON template_items(template_id, sort_order);
CREATE INDEX idx_lists_workspace ON lists(workspace_id, sort_order);
CREATE INDEX idx_templates_workspace ON templates(workspace_id, sort_order);
CREATE INDEX idx_item_history_name ON item_history(name COLLATE NOCASE);
DELETE FROM "sqlite_sequence";
INSERT INTO "sqlite_sequence" VALUES('workspaces',3);
INSERT INTO "sqlite_sequence" VALUES('item_history',3);
INSERT INTO "sqlite_sequence" VALUES('sections',5);
INSERT INTO "sqlite_sequence" VALUES('users',2);
INSERT INTO "sqlite_sequence" VALUES('lists',3);
INSERT INTO "sqlite_sequence" VALUES('items',2);
INSERT INTO "sqlite_sequence" VALUES('templates',1);
INSERT INTO "sqlite_sequence" VALUES('template_items',1);
INSERT INTO "sqlite_sequence" VALUES('webhook_outbox',1);
COMMIT;
