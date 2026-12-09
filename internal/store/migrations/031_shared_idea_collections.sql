CREATE TABLE idea_collection_members (
    collection_id bigint NOT NULL REFERENCES idea_collections(id) ON DELETE CASCADE,
    account_id bigint NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    can_add boolean NOT NULL DEFAULT false,
    can_edit boolean NOT NULL DEFAULT false,
    PRIMARY KEY (collection_id, account_id)
);

CREATE INDEX idea_collection_member_account_idx ON idea_collection_members(account_id, collection_id);
ALTER TABLE ideas DROP CONSTRAINT ideas_account_id_collection_id_fkey;
ALTER TABLE ideas ADD FOREIGN KEY (collection_id) REFERENCES idea_collections(id) ON DELETE SET NULL;
CREATE INDEX idea_collection_contents_idx ON ideas(collection_id, updated_at DESC) WHERE collection_id IS NOT NULL;

ALTER TABLE accounts DROP CONSTRAINT account_share_collection_fk;
ALTER TABLE accounts ADD FOREIGN KEY (share_collection_id) REFERENCES idea_collections(id) ON DELETE SET NULL;

CREATE VIEW accessible_idea_collections AS
SELECT id AS collection_id, account_id, true AS owner, true AS can_add, true AS can_edit
FROM idea_collections
UNION ALL
SELECT m.collection_id, m.account_id, false, m.can_add, m.can_edit
FROM idea_collection_members m JOIN accounts a ON a.id=m.account_id AND a.disabled_at IS NULL;

CREATE VIEW accessible_ideas AS
SELECT id AS idea_id, account_id, true AS can_edit, true AS can_manage, true AS can_move
FROM ideas WHERE collection_id IS NULL
UNION ALL
SELECT i.id, access.account_id, access.can_edit, access.owner, access.owner AND i.account_id=access.account_id
FROM ideas i JOIN accessible_idea_collections access ON access.collection_id=i.collection_id;
