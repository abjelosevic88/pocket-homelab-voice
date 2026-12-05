-- Jobs the server runs once over what is already there (fitting old meetings'
-- lines to their sound, …): done when a row is here.
CREATE TABLE jobs_done (
  name TEXT PRIMARY KEY,
  at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
