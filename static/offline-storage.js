// Koffan Offline Storage - IndexedDB wrapper
class OfflineStorage {
    constructor() {
        this.dbName = 'koffan-offline';
        this.dbVersion = 6;  // Must be >= existing version in browser
        this.db = null;
        this.initPromise = null;
    }

    async init() {
        if (this.db) return this.db;
        if (this.initPromise) return this.initPromise;

        this.initPromise = new Promise((resolve, reject) => {
            const request = indexedDB.open(this.dbName, this.dbVersion);

            request.onerror = () => {
                console.error('[OfflineStorage] Failed to open database:', request.error);
                reject(request.error);
            };

            request.onsuccess = () => {
                this.db = request.result;
                const db = this.db;
                const resetConnection = () => {
                    if (this.db === db) this.db = null;
                };
                db.onversionchange = () => {
                    db.close();
                    resetConnection();
                };
                db.onclose = resetConnection;
                console.log('[OfflineStorage] Database opened successfully');
                resolve(this.db);
            };

            request.onupgradeneeded = (event) => {
                const db = event.target.result;
                console.log('[OfflineStorage] Upgrading database...');

                // Sections cache store
                if (!db.objectStoreNames.contains('sections')) {
                    const sectionsStore = db.createObjectStore('sections', { keyPath: 'id' });
                    sectionsStore.createIndex('sort_order', 'sort_order');
                }

                // Offline queue store
                if (!db.objectStoreNames.contains('offline_queue')) {
                    const queueStore = db.createObjectStore('offline_queue', {
                        keyPath: 'id',
                        autoIncrement: true
                    });
                    queueStore.createIndex('timestamp', 'timestamp');
                }

                // Sync metadata store
                if (!db.objectStoreNames.contains('sync_metadata')) {
                    db.createObjectStore('sync_metadata', { keyPath: 'key' });
                }

                // Workspace-wide suggestions retained for legacy callers.
                if (!db.objectStoreNames.contains('suggestions')) {
                    const suggestionsStore = db.createObjectStore('suggestions', { keyPath: 'name' });
                    suggestionsStore.createIndex('usage_count', 'usage_count');
                }

                // List-specific suggestions keep each list's learned section assignment.
                if (!db.objectStoreNames.contains('list_suggestions')) {
                    const listSuggestionsStore = db.createObjectStore('list_suggestions', { keyPath: 'key' });
                    listSuggestionsStore.createIndex('list_id', 'list_id');
                }
            };
        }).finally(() => {
            this.initPromise = null;
        });
        return this.initPromise;
    }

    // ===== OFFLINE QUEUE METHODS =====

    async queueAction(action) {
        if (!this.db) await this.init();

        return new Promise((resolve, reject) => {
            const tx = this.db.transaction('offline_queue', 'readwrite');
            const store = tx.objectStore('offline_queue');

            const request = store.add({
                ...action,
                // Preserve the time of the tap when persistence waits for startup.
                timestamp: action.timestamp ?? Math.floor(Date.now() / 1000)
            });

            tx.oncomplete = () => {
                console.log('[OfflineStorage] Action queued:', action.type);
                resolve(request.result);
            };
            request.onerror = () => reject(request.error);
            tx.onabort = () => reject(tx.error || new Error('Offline queue write aborted'));
        });
    }

    async getQueuedActions() {
        if (!this.db) await this.init();

        return new Promise((resolve, reject) => {
            const tx = this.db.transaction('offline_queue', 'readonly');
            const store = tx.objectStore('offline_queue');
            const index = store.index('timestamp');

            const request = index.getAll();
            request.onsuccess = () => resolve(request.result || []);
            request.onerror = () => reject(request.error);
        });
    }

    async clearAction(id) {
        if (!this.db) await this.init();

        return new Promise((resolve, reject) => {
            const tx = this.db.transaction('offline_queue', 'readwrite');
            const store = tx.objectStore('offline_queue');

            const request = store.delete(id);
            tx.oncomplete = () => resolve();
            request.onerror = () => reject(request.error);
            tx.onabort = () => reject(tx.error || new Error('Offline queue deletion aborted'));
        });
    }

    async clearAllActions() {
        if (!this.db) await this.init();

        return new Promise((resolve, reject) => {
            const tx = this.db.transaction('offline_queue', 'readwrite');
            const store = tx.objectStore('offline_queue');

            const request = store.clear();
            tx.oncomplete = () => resolve();
            request.onerror = () => reject(request.error);
            tx.onabort = () => reject(tx.error || new Error('Offline queue clear aborted'));
        });
    }

    async getQueueLength() {
        if (!this.db) await this.init();

        return new Promise((resolve, reject) => {
            const tx = this.db.transaction('offline_queue', 'readonly');
            const store = tx.objectStore('offline_queue');

            const request = store.count();
            request.onsuccess = () => resolve(request.result);
            request.onerror = () => reject(request.error);
        });
    }

    // ===== SECTIONS CACHE METHODS =====

    async saveSections(sections, listId = null) {
        if (!this.db) await this.init();

        return new Promise((resolve, reject) => {
            const tx = this.db.transaction('sections', 'readwrite');
            const store = tx.objectStore('sections');

            if (listId === null || listId === undefined) {
                store.clear();
                for (const section of sections) store.add(section);
            } else {
                // The API returns one list at a time. Replace that list inside a
                // single transaction without evicting other lists saved offline.
                const request = store.getAll();
                request.onsuccess = () => {
                    for (const section of request.result || []) {
                        if (String(section.list_id) === String(listId)) store.delete(section.id);
                    }
                    for (const section of sections) store.put({ ...section, list_id: listId });
                };
            }

            tx.oncomplete = () => {
                console.log('[OfflineStorage] Sections cached:', sections.length);
                resolve();
            };
            tx.onerror = () => reject(tx.error);
            tx.onabort = () => reject(tx.error || new Error('Offline cache write aborted'));
        });
    }

    async getSections() {
        if (!this.db) await this.init();

        return new Promise((resolve, reject) => {
            const tx = this.db.transaction('sections', 'readonly');
            const store = tx.objectStore('sections');
            const index = store.index('sort_order');

            const request = index.getAll();
            request.onsuccess = () => resolve(request.result || []);
            request.onerror = () => reject(request.error);
        });
    }

    // ===== SYNC METADATA METHODS =====

    async setMetadata(key, value) {
        if (!this.db) await this.init();

        return new Promise((resolve, reject) => {
            const tx = this.db.transaction('sync_metadata', 'readwrite');
            const store = tx.objectStore('sync_metadata');

            const request = store.put({ key, value });
            tx.oncomplete = () => resolve();
            request.onerror = () => reject(request.error);
            tx.onabort = () => reject(tx.error || new Error('Offline metadata write aborted'));
        });
    }

    // Stores `value` only while the record under `key` still has the revision
    // the caller read (`expectedRevision`, undefined when there was none).
    // Resolves to whether it was written. One transaction, so it is atomic
    // across tabs.
    async compareAndSetMetadata(key, expectedRevision, value) {
        if (!this.db) await this.init();

        return new Promise((resolve, reject) => {
            const tx = this.db.transaction('sync_metadata', 'readwrite');
            const store = tx.objectStore('sync_metadata');
            let written = false;

            const request = store.get(key);
            request.onsuccess = () => {
                if (request.result?.value?.revision === expectedRevision) {
                    store.put({ key, value });
                    written = true;
                }
            };
            request.onerror = () => reject(request.error);
            tx.oncomplete = () => resolve(written);
            tx.onabort = () => reject(tx.error || new Error('Offline metadata write aborted'));
        });
    }

    async getMetadata(key) {
        if (!this.db) await this.init();

        return new Promise((resolve, reject) => {
            const tx = this.db.transaction('sync_metadata', 'readonly');
            const store = tx.objectStore('sync_metadata');

            const request = store.get(key);
            request.onsuccess = () => resolve(request.result?.value);
            request.onerror = () => reject(request.error);
        });
    }

    async getLastSyncTimestamp() {
        return this.getMetadata('last_sync');
    }

    async setLastSyncTimestamp(timestamp) {
        return this.setMetadata('last_sync', timestamp);
    }

    // ===== SUGGESTIONS CACHE METHODS =====

    async saveSuggestions(suggestions, listId = null) {
        if (!this.db) await this.init();

        const storeName = listId === null || listId === undefined ? 'suggestions' : 'list_suggestions';
        return new Promise((resolve, reject) => {
            const tx = this.db.transaction(storeName, 'readwrite');
            const store = tx.objectStore(storeName);

            if (storeName === 'suggestions') {
                store.clear();
                for (const suggestion of suggestions) store.put(suggestion);
            } else {
                const index = store.index('list_id');
                const request = index.getAllKeys(String(listId));
                request.onsuccess = () => {
                    for (const key of request.result || []) store.delete(key);
                    for (const suggestion of suggestions) {
                        store.put({
                            ...suggestion,
                            key: `${listId}:${String(suggestion.name).trim().replace(/\s+/g, ' ').toLowerCase()}`,
                            list_id: String(listId)
                        });
                    }
                };
                request.onerror = () => reject(request.error);
            }

            tx.oncomplete = () => resolve();
            tx.onerror = () => reject(tx.error);
            tx.onabort = () => reject(tx.error || new Error('Offline suggestions write aborted'));
        });
    }

    // Calculate Levenshtein distance between two strings
    _levenshteinDistance(s1, s2) {
        s1 = s1.toLowerCase();
        s2 = s2.toLowerCase();

        if (s1.length === 0) return s2.length;
        if (s2.length === 0) return s1.length;

        const matrix = [];

        // Initialize matrix
        for (let i = 0; i <= s1.length; i++) {
            matrix[i] = [i];
        }
        for (let j = 0; j <= s2.length; j++) {
            matrix[0][j] = j;
        }

        // Fill matrix
        for (let i = 1; i <= s1.length; i++) {
            for (let j = 1; j <= s2.length; j++) {
                const cost = s1[i - 1] === s2[j - 1] ? 0 : 1;
                matrix[i][j] = Math.min(
                    matrix[i - 1][j] + 1,      // deletion
                    matrix[i][j - 1] + 1,      // insertion
                    matrix[i - 1][j - 1] + cost // substitution
                );
            }
        }

        return matrix[s1.length][s2.length];
    }

    // Score a suggestion match (higher is better)
    _scoreSuggestion(name, query) {
        const nameLower = name.toLowerCase();
        const queryLower = query.toLowerCase();

        // Exact match: highest score
        if (nameLower === queryLower) {
            return 1000;
        }

        // Prefix match: high score
        if (nameLower.startsWith(queryLower)) {
            return 500;
        }

        // Contains match: medium score
        if (nameLower.includes(queryLower)) {
            return 200;
        }

        // Fuzzy match: score based on Levenshtein distance
        if (query.length >= 3) {
            const distance = this._levenshteinDistance(nameLower, queryLower);
            const maxDistance = Math.floor(query.length / 2); // Allow ~50% typos

            if (distance <= maxDistance) {
                return 100 - distance * 20;
            }

            // Check if any word in the name fuzzy matches
            const words = nameLower.split(/\s+/);
            for (const word of words) {
                const wordDist = this._levenshteinDistance(word, queryLower);
                if (wordDist <= maxDistance) {
                    return 80 - wordDist * 15;
                }
            }
        }

        return 0; // No match
    }

    // Record a local item create, rename, or move immediately so autocomplete
    // stays useful while the device is offline and before the next server refresh.
    async recordSuggestion(suggestion, listId) {
        if (!this.db) await this.init();
        const name = String(suggestion?.name || '').trim().replace(/\s+/g, ' ');
        const normalized = name.toLocaleLowerCase();
        if (!normalized || listId === null || listId === undefined) return;

        return new Promise((resolve, reject) => {
            const tx = this.db.transaction(['suggestions', 'list_suggestions'], 'readwrite');
            const globalStore = tx.objectStore('suggestions');
            const listStore = tx.objectStore('list_suggestions');
            const globalRequest = globalStore.getAll();
            const listKey = `${listId}:${normalized}`;
            const listRequest = listStore.get(listKey);
            let globalRows = [];
            let listExisting;
            let globalReady = false;
            let listReady = false;

            const writeWhenReady = () => {
                if (!globalReady || !listReady) return;
                const existing = globalRows.find(row =>
                    String(row.name || '').trim().replace(/\s+/g, ' ').toLocaleLowerCase() === normalized
                );
                const nextSuggestion = {
                    ...existing,
                    ...suggestion,
                    name: existing?.name || name,
                    usage_count: (Number(existing?.usage_count) || 0) + 1
                };
                globalStore.put(nextSuggestion);
                listStore.put({
                    ...listExisting,
                    ...nextSuggestion,
                    key: listKey,
                    list_id: String(listId),
                    has_list_assignment: true
                });
            };

            globalRequest.onsuccess = () => {
                globalRows = globalRequest.result || [];
                globalReady = true;
                writeWhenReady();
            };
            listRequest.onsuccess = () => {
                listExisting = listRequest.result;
                listReady = true;
                writeWhenReady();
            };
            globalRequest.onerror = () => reject(globalRequest.error);
            listRequest.onerror = () => reject(listRequest.error);
            tx.oncomplete = () => resolve();
            tx.onerror = () => reject(tx.error);
            tx.onabort = () => reject(tx.error || new Error('Offline suggestion update aborted'));
        });
    }

    // Keep learned section labels accurate when a section is renamed offline.
    async renameSuggestionSection(sectionId, sectionName) {
        if (!this.db) await this.init();
        return new Promise((resolve, reject) => {
            const tx = this.db.transaction(['suggestions', 'list_suggestions'], 'readwrite');
            const stores = ['suggestions', 'list_suggestions'].map(name => tx.objectStore(name));
            const requests = stores.map(store => store.getAll());
            let ready = 0;

            const updateWhenReady = () => {
                ready++;
                if (ready !== requests.length) return;
                requests.forEach((request, index) => {
                    for (const suggestion of request.result || []) {
                        if (Number(suggestion.last_section_id) === Number(sectionId)) {
                            stores[index].put({ ...suggestion, last_section_name: sectionName });
                        }
                    }
                });
            };

            requests.forEach(request => {
                request.onsuccess = updateWhenReady;
                request.onerror = () => reject(request.error);
            });
            tx.oncomplete = () => resolve();
            tx.onerror = () => reject(tx.error);
            tx.onabort = () => reject(tx.error || new Error('Offline section history update aborted'));
        });
    }

    async getSuggestions(query, listId = null) {
        if (!this.db) await this.init();

        return new Promise((resolve, reject) => {
            const hasList = listId !== null && listId !== undefined;
            const storeNames = hasList ? ['suggestions', 'list_suggestions'] : ['suggestions'];
            const tx = this.db.transaction(storeNames, 'readonly');
            const globalRequest = tx.objectStore('suggestions').getAll();
            let globalResults = [];
            let listResults = [];
            let completed = 0;
            const expected = hasList ? 2 : 1;

            const finish = () => {
                completed++;
                if (completed !== expected) return;

                // Global history supplies cross-list matches; the current list's
                // cache overrides it wherever a local assignment has been learned.
                const byName = new Map();
                const keyFor = suggestion => String(suggestion.name || '').trim().replace(/\s+/g, ' ').toLowerCase();
                for (const suggestion of globalResults) byName.set(keyFor(suggestion), suggestion);
                for (const suggestion of listResults) byName.set(keyFor(suggestion), suggestion);

                const normalizedQuery = String(query || '').trim().replace(/\s+/g, ' ');
                let results = Array.from(byName.values());
                if (normalizedQuery.length > 0) {
                    const scored = results
                        .map(suggestion => ({
                            suggestion,
                            score: this._scoreSuggestion(suggestion.name, normalizedQuery) + Math.floor((suggestion.usage_count || 0) / 10)
                        }))
                        .filter(item => item.score > 0);
                    scored.sort((a, b) => {
                        if (a.score !== b.score) return b.score - a.score;
                        return (b.suggestion.usage_count || 0) - (a.suggestion.usage_count || 0);
                    });
                    results = scored.slice(0, 10).map(item => item.suggestion);
                } else {
                    results.sort((a, b) => (b.usage_count || 0) - (a.usage_count || 0));
                    results = results.slice(0, 10);
                }
                resolve(results);
            };

            globalRequest.onsuccess = () => {
                globalResults = globalRequest.result || [];
                finish();
            };
            globalRequest.onerror = () => reject(globalRequest.error);

            if (hasList) {
                const listRequest = tx.objectStore('list_suggestions').index('list_id').getAll(String(listId));
                listRequest.onsuccess = () => {
                    listResults = listRequest.result || [];
                    finish();
                };
                listRequest.onerror = () => reject(listRequest.error);
            }

            tx.onerror = () => reject(tx.error);
            tx.onabort = () => reject(tx.error || new Error('Offline suggestions read aborted'));
        });
    }

    // ===== OPTIMISTIC UPDATES =====

    async updateItemInCache(itemId, updates) {
        return this.modifyCachedItem(itemId, (items, index) => {
            items[index] = { ...items[index], ...updates };
        });
    }

    async removeItemFromCache(itemId) {
        return this.modifyCachedItem(itemId, (items, index) => items.splice(index, 1));
    }

    async modifyCachedItem(itemId, modify) {
        if (!this.db) await this.init();

        // Keep the read and write in one transaction so simultaneous taps cannot
        // overwrite each other's cached state with an earlier sections snapshot.
        return new Promise((resolve, reject) => {
            const tx = this.db.transaction('sections', 'readwrite');
            const store = tx.objectStore('sections');
            const request = store.getAll();
            let modified = false;
            request.onsuccess = () => {
                for (const section of request.result || []) {
                    const index = section.items?.findIndex(item => item.id === itemId) ?? -1;
                    if (index !== -1) {
                        modify(section.items, index);
                        store.put(section);
                        modified = true;
                        break;
                    }
                }
            };
            tx.oncomplete = () => resolve(modified);
            tx.onerror = () => reject(tx.error);
            tx.onabort = () => reject(tx.error || new Error('Offline item update aborted'));
        });
    }
}

// Create global instance
window.offlineStorage = new OfflineStorage();
