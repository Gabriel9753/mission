ALTER TABLE accounts ADD COLUMN share_collection_id bigint;
ALTER TABLE accounts ADD CONSTRAINT account_share_collection_fk FOREIGN KEY (id, share_collection_id)
    REFERENCES idea_collections(account_id, id) ON DELETE SET NULL (share_collection_id);
