package index

// This journal lives on the store's sole SQLite connection. It contains
// only the opaque turns touched since the previous dashboard refresh.
// Changes roll back with failed imports. A new connection starts cold.
// Deletion, reconfiguration or a copy claiming a different turn requires
// a new global deduplication pass, indicated by '*'.
const reportTracking = `
CREATE TEMP TABLE IF NOT EXISTS report_changes(id TEXT PRIMARY KEY) WITHOUT ROWID;
CREATE TEMP TRIGGER IF NOT EXISTS added_origin AFTER INSERT ON session_projects BEGIN
  INSERT INTO report_changes VALUES('@origins') ON CONFLICT DO NOTHING;
END;
CREATE TEMP TRIGGER IF NOT EXISTS moved_origin AFTER UPDATE ON session_projects BEGIN
  INSERT INTO report_changes VALUES('@origins') ON CONFLICT DO NOTHING;
END;
-- Project links can arrive after all usage was imported. Only replay the
-- associated turns. A changed link is replaced in the same transaction.
CREATE TEMP TRIGGER IF NOT EXISTS linked_workspace AFTER INSERT ON gravity_projects BEGIN
  INSERT INTO report_changes SELECT turn_id FROM turn_info
    WHERE tool='antigravity' AND session_id=NEW.session_id ON CONFLICT DO NOTHING;
END;
CREATE TEMP TRIGGER IF NOT EXISTS unlinked_workspace AFTER DELETE ON gravity_projects BEGIN
  INSERT INTO report_changes SELECT turn_id FROM turn_info
    WHERE tool='antigravity' AND session_id=OLD.session_id ON CONFLICT DO NOTHING;
END;
CREATE TEMP TRIGGER IF NOT EXISTS new_turn AFTER INSERT ON turn_info BEGIN
  INSERT INTO report_changes VALUES(NEW.turn_id) ON CONFLICT DO NOTHING;
END;
CREATE TEMP TRIGGER IF NOT EXISTS updated_turn AFTER UPDATE ON turn_info BEGIN
  INSERT INTO report_changes VALUES(NEW.turn_id) ON CONFLICT DO NOTHING;
END;
-- The scanner registers each distinct turn via turn_info. A corrected
-- response may have a different key from its original attribution.
CREATE TEMP TRIGGER IF NOT EXISTS refresh_usage AFTER UPDATE ON events BEGIN
  INSERT INTO report_changes VALUES(CASE WHEN OLD.turn_id=NEW.turn_id THEN NEW.turn_id ELSE '*' END) ON CONFLICT DO NOTHING;
END;
CREATE TEMP TRIGGER IF NOT EXISTS refresh_message AFTER UPDATE ON message_times BEGIN
  INSERT INTO report_changes VALUES(CASE WHEN OLD.turn_id=NEW.turn_id THEN NEW.turn_id ELSE '*' END) ON CONFLICT DO NOTHING;
END;
-- Timing metadata may arrive after a transcript stops changing.
CREATE TEMP TRIGGER IF NOT EXISTS added_clock AFTER INSERT ON generation_times BEGIN
  INSERT INTO report_changes SELECT turn_id FROM events
    WHERE (tool,file_id,event_id)=(NEW.tool,NEW.file_id,NEW.event_id) ON CONFLICT DO NOTHING;
END;
CREATE TEMP TRIGGER IF NOT EXISTS removed_clock AFTER DELETE ON generation_times BEGIN
  INSERT INTO report_changes SELECT turn_id FROM events
    WHERE (tool,file_id,event_id)=(OLD.tool,OLD.file_id,OLD.event_id) ON CONFLICT DO NOTHING;
END;
CREATE TEMP TRIGGER IF NOT EXISTS refresh_removed_file BEFORE DELETE ON files BEGIN
  INSERT INTO report_changes VALUES('*') ON CONFLICT DO NOTHING;
END;
CREATE TEMP TRIGGER IF NOT EXISTS refresh_enable AFTER UPDATE OF enabled ON sources BEGIN
  INSERT INTO report_changes VALUES('*') ON CONFLICT DO NOTHING;
END;
CREATE TEMP TRIGGER IF NOT EXISTS refresh_alias AFTER INSERT ON aliases BEGIN
  INSERT INTO report_changes VALUES('*') ON CONFLICT DO NOTHING;
END;
CREATE TEMP TRIGGER IF NOT EXISTS refresh_rename AFTER UPDATE ON aliases BEGIN
  INSERT INTO report_changes VALUES('*') ON CONFLICT DO NOTHING;
END;
CREATE TEMP TRIGGER IF NOT EXISTS refresh_unname AFTER DELETE ON aliases BEGIN
  INSERT INTO report_changes VALUES('*') ON CONFLICT DO NOTHING;
END;
`

// Restrict a replay only when all competing copies of a changed key are
// in the replay. The normal (same session and turn) archive copy qualifies.
const competingCopies = `
 SELECT EXISTS(
  SELECT 1 FROM events e JOIN events other
    ON other.tool=e.tool AND other.event_id=e.event_id AND other.turn_id<>e.turn_id
    WHERE e.turn_id IN report_changes
  UNION ALL
  SELECT 1 FROM message_times e JOIN message_times other
    ON other.tool=e.tool AND other.message_id=e.message_id AND other.turn_id<>e.turn_id
    WHERE e.turn_id IN report_changes
 )`
