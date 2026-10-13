DROP TABLE knowledge_events;
DROP TRIGGER knowledge_items_set_updated_at ON knowledge_items;
DROP TRIGGER knowledge_items_build_search_vector ON knowledge_items;
DROP FUNCTION knowledge_items_build_search_vector();
DROP TABLE knowledge_items;
ALTER TABLE drafts DROP COLUMN knowledge_context;
