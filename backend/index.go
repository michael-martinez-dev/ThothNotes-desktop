package backend

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"time"

	"ThothNotes/backend/knowledge"
	"gorm.io/gorm"
)

// A job stays in the table as a completion marker, even for an empty note.
// Bump this when the passage format changes to reindex older notebooks.
const indexVersion = 2

// SQLite runs these triggers in the same transaction as the note, including
// writes from older app versions. Each edit gets a fresh generation (job id).
// Tags and the important flag live on the note and are not copied into passages.
func initializeIndex(tx *gorm.DB) error {
	return tx.Exec(conceptSchema + `
        CREATE TABLE IF NOT EXISTS indexing_jobs (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            note_id INTEGER NOT NULL UNIQUE,
            indexed_version INTEGER NOT NULL DEFAULT 0,
            attempts INTEGER NOT NULL DEFAULT 0,
            retry_at INTEGER NOT NULL DEFAULT 0
        );
        CREATE INDEX IF NOT EXISTS indexing_ready ON indexing_jobs(indexed_version, retry_at);
        CREATE TABLE IF NOT EXISTS note_chunks (
            note_id INTEGER NOT NULL,
            ordinal INTEGER NOT NULL,
            heading TEXT NOT NULL,
            body TEXT NOT NULL,
            content_hash TEXT NOT NULL,
            PRIMARY KEY (note_id, ordinal)
        );

        CREATE TABLE IF NOT EXISTS semantic_passages (
            note_id INTEGER NOT NULL, job_id INTEGER NOT NULL, hash TEXT NOT NULL,
            heading TEXT NOT NULL, body TEXT NOT NULL, vector BLOB,
            PRIMARY KEY(note_id, hash)
        );
        CREATE INDEX IF NOT EXISTS semantic_pending ON semantic_passages(hash) WHERE vector IS NULL;
        CREATE TRIGGER IF NOT EXISTS thoth_semantic_delete AFTER DELETE ON notes
        BEGIN
            DELETE FROM semantic_passages WHERE note_id = OLD.id;
        END;

        CREATE TRIGGER IF NOT EXISTS thoth_index_create AFTER INSERT ON notes
        BEGIN
            INSERT INTO indexing_jobs(note_id) VALUES (NEW.id);
        END;
        CREATE TRIGGER IF NOT EXISTS thoth_index_edit AFTER UPDATE ON notes
        WHEN OLD.title IS NOT NEW.title OR OLD.summary IS NOT NEW.summary OR OLD.content IS NOT NEW.content
        BEGIN
            DELETE FROM note_chunks WHERE note_id = OLD.id;
            DELETE FROM indexing_jobs WHERE note_id = OLD.id;
            INSERT INTO indexing_jobs(note_id) VALUES (NEW.id);
        END;
        CREATE TRIGGER IF NOT EXISTS thoth_index_delete AFTER DELETE ON notes
        BEGIN
            DELETE FROM note_chunks WHERE note_id = OLD.id;
            DELETE FROM indexing_jobs WHERE note_id = OLD.id;
        END;

        INSERT INTO indexing_jobs(note_id)
        SELECT id FROM notes WHERE NOT EXISTS (
            SELECT 1 FROM indexing_jobs WHERE note_id = notes.id
        );
    `).Error
}

type indexWorker struct {
	db     *sql.DB
	wake   chan struct{}
	cancel context.CancelFunc
	done   chan struct{}
}

func startIndex(db *sql.DB) *indexWorker {
	ctx, cancel := context.WithCancel(context.Background())
	w := &indexWorker{db: db, wake: make(chan struct{}, 1), cancel: cancel, done: make(chan struct{})}
	go w.run(ctx)
	return w
}

// Wakes coalesce. Only the database is authoritative about pending work.
func (w *indexWorker) notify() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *indexWorker) run(ctx context.Context) {
	defer close(w.done)
	for ctx.Err() == nil {
		job, err := nextJob(ctx, w.db)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			// Wake for the next retry, or sleep indefinitely when caught up.
			var retry sql.NullInt64
			err = w.db.QueryRowContext(ctx, "SELECT MIN(retry_at) FROM indexing_jobs WHERE indexed_version < ?", indexVersion).Scan(&retry)
			if err == nil {
				var timer <-chan time.Time
				if retry.Valid {
					timer = time.After(time.Until(time.Unix(retry.Int64, 0)))
				}
				select {
				case <-w.wake:
				case <-timer:
				case <-ctx.Done():
				}
				continue
			}
		case err == nil:
			// Release the single SQLite connection before parsing Markdown.
			chunks := knowledge.Split(job.title, job.summary, job.content)
			err = job.publish(ctx, w.db, chunks)
			if err == nil || ctx.Err() != nil {
				continue
			}
			log.Printf("indexing job %d failed: %v", job.id, err)
			retry := time.Now().Add(time.Second << min(job.attempts, 8))
			_, err = w.db.ExecContext(ctx, "UPDATE indexing_jobs SET attempts=attempts+1, retry_at=? WHERE id=?", retry.Unix(), job.id)
			if err == nil {
				continue
			}
		}
		if ctx.Err() == nil {
			log.Printf("index queue unavailable: %v", err)
			select {
			case <-time.After(5 * time.Second):
			case <-ctx.Done():
			}
		}
	}
}

type indexJob struct {
	id, noteID              int64
	attempts                int
	title, summary, content string
}

func nextJob(ctx context.Context, db *sql.DB) (indexJob, error) {
	var j indexJob
	err := db.QueryRowContext(ctx, `
        SELECT j.id, j.note_id, j.attempts, n.title, coalesce(n.summary,''), coalesce(n.content,'')
        FROM indexing_jobs j JOIN notes n ON n.id=j.note_id
        WHERE j.indexed_version < ? AND j.retry_at <= ?
        ORDER BY j.indexed_version, j.retry_at, j.id LIMIT 1`, indexVersion, time.Now().Unix()).
		Scan(&j.id, &j.noteID, &j.attempts, &j.title, &j.summary, &j.content)
	return j, err
}

func (j indexJob) publish(ctx context.Context, db *sql.DB, chunks []knowledge.Chunk) error {
	passages := semanticPassages(chunks)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := j.publishTx(ctx, tx, chunks, passages); err != nil {
		return err
	}
	return tx.Commit()
}

// Notebook imports publish the same derived rows inside their existing
// transaction so no reader can see a half-restored index.
type indexTx interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	PrepareContext(context.Context, string) (*sql.Stmt, error)
}

func (j indexJob) publishTx(ctx context.Context, tx indexTx, chunks, passages []knowledge.Chunk) error {
	// Claim and publish atomically. A newer edit, a delete, or a second
	// worker completing the same job makes this result obsolete.
	result, err := tx.ExecContext(ctx, `UPDATE indexing_jobs SET indexed_version=?, attempts=0, retry_at=0
        WHERE id=? AND indexed_version < ?`, indexVersion, j.id, indexVersion)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM note_chunks WHERE note_id=?", j.noteID); err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, "INSERT INTO note_chunks(note_id,ordinal,heading,body,content_hash) VALUES (?,?,?,?,?)")
	if err != nil {
		return err
	}
	defer stmt.Close()
	for i, c := range chunks {
		if _, err := stmt.ExecContext(ctx, j.noteID, i, c.Heading, c.Body, c.Hash); err != nil {
			return err
		}
	}
	// Keep only concepts still backed by an unchanged passage.
	if _, err := tx.ExecContext(ctx, `DELETE FROM concept_runs WHERE note_id=? AND source_hash NOT IN
        (SELECT content_hash FROM note_chunks WHERE note_id=?)`, j.noteID, j.noteID); err != nil {
		return err
	}
	return j.syncPassages(ctx, tx, passages)
}
