CREATE TABLE IF NOT EXISTS bindings (
    chat TEXT PRIMARY KEY,
    bot TEXT NOT NULL,
    since INTEGER NOT NULL,
    thread TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS jobs (
    seq INTEGER PRIMARY KEY,
    chat TEXT NOT NULL,
    bot TEXT NOT NULL,
    state TEXT NOT NULL DEFAULT 'pending',
    outbound TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS by_state ON jobs(bot,state,chat);

-- A job and its incoming message must commit together.
CREATE TRIGGER IF NOT EXISTS route_dm AFTER INSERT ON messages
WHEN new.mine=0 AND new.sender=new.chat AND EXISTS (
    SELECT 1 FROM bindings WHERE chat=new.chat AND since<=new.at
)
BEGIN
    UPDATE jobs SET state='cancelled'
      WHERE chat=new.chat AND state IN ('pending','running')
        AND new.body IN ('/stop','/new');
    UPDATE bindings SET thread='' WHERE chat=new.chat AND new.body='/new';
    INSERT INTO jobs(seq,chat,bot)
      SELECT new.seq,chat,bot FROM bindings
      WHERE chat=new.chat AND new.body NOT IN ('/stop','/new');
END;
CREATE TRIGGER IF NOT EXISTS revoke_job AFTER DELETE ON messages BEGIN
    UPDATE jobs SET state='cancelled'
      WHERE seq=old.seq AND state IN ('pending','running');
END;
CREATE TRIGGER IF NOT EXISTS unbind AFTER DELETE ON bindings BEGIN
    UPDATE jobs SET state='cancelled'
      WHERE chat=old.chat AND state IN ('pending','running');
END;
