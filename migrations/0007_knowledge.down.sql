-- 0007_knowledge.down.sql
DROP TABLE IF EXISTS knowledge_citations;
DROP TRIGGER IF EXISTS knowledge_items_search_vector ON knowledge_items;
DROP FUNCTION IF EXISTS knowledge_items_build_search_vector();
DROP TRIGGER IF EXISTS knowledge_items_set_updated_at ON knowledge_items;
DROP TABLE IF EXISTS knowledge_items;
DROP TRIGGER IF EXISTS knowledge_sources_set_updated_at ON knowledge_sources;
DROP TABLE IF EXISTS knowledge_sources;
