package backend

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type Store struct {
	db       *gorm.DB
	index    *indexWorker
	path     string
	legacy   string
	imagesMu sync.Mutex
	staged   map[string]pendingImage
	mu       sync.Mutex
}

func NewStore(path string) *Store {
	return &Store{path: path}
}

// Open the database lazily and report failures to the UI.
func (s *Store) open() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db != nil {
		return nil
	}
	if err := s.prepare(); err != nil {
		return err
	}
	db, err := openDatabase(s.path)
	if err != nil {
		return err
	}
	pool, err := db.DB()
	if err != nil {
		return err
	}
	s.db = db
	s.index = startIndex(pool)
	return nil
}

func openDatabase(path string) (*gorm.DB, error) {
	uri, err := databaseURI(path, false)
	if err != nil {
		return nil, err
	}
	db, err := gorm.Open(sqlite.Open(uri), &gorm.Config{})
	if err != nil {
		return nil, err
	}
	pool, err := db.DB()
	if err != nil {
		return nil, err
	}
	// Serialize local writes, including the tag lookup and insert.
	pool.SetMaxOpenConns(1)
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := initializeNotebook(tx); err != nil {
			return err
		}
		if err := initializeAssets(tx); err != nil {
			return err
		}
		if err := initializeIdentities(tx); err != nil {
			return err
		}
		return initializeIndex(tx)
	}); err != nil {
		pool.Close()
		return nil, err
	}
	return db, nil
}

const notebookColumns = `
		SELECT n.id, n.title, n.summary, n.content, n.created_date, n.updated_date,
		       n.important, t.id, t.name
		FROM notes n
		LEFT JOIN note_tags nt ON nt.note_id = n.id
		LEFT JOIN tags t ON t.id = nt.tag_id
		LIMIT 0`

// Only create the core tables for new notebooks.
// SQLite migrations can rebuild populated tables when their original DDL differs.
func initializeNotebook(db *gorm.DB) error {
	var count int
	if err := db.Raw("SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'").Scan(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return db.AutoMigrate(&Note{}, &Tag{})
	}
	// Resolve every column without loading any rows or modifying an existing file.
	rows, err := db.Raw(notebookColumns).Rows()
	if err != nil {
		return fmt.Errorf("incompatible notes.db schema: %w", err)
	}
	return rows.Close()
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil
	}
	s.index.cancel()
	<-s.index.done
	pool, err := s.db.DB()
	if err != nil {
		return err
	}
	return pool.Close()
}

func (s *Store) Get(id int) (Note, error) {
	if err := s.open(); err != nil {
		return Note{}, err
	}
	var note Note
	err := s.db.Preload("Tags").First(&note, "id = ?", id).Error
	return note, err
}

func (s *Store) GetAll() ([]Note, error) {
	if err := s.open(); err != nil {
		return nil, err
	}
	var notes []Note
	err := s.db.Preload("Tags").Order("created_date DESC, id DESC").Find(&notes).Error
	return notes, err
}

// Resolve names rather than trusting tag IDs sent by the editor. Existing
// databases can contain duplicate names, so reuse the first matching row.
func resolveTags(tx *gorm.DB, input []Tag) ([]Tag, error) {
	tags := make([]Tag, 0, len(input))
	seen := make(map[string]bool)
	for _, t := range input {
		name := strings.TrimSpace(t.Name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		var tag Tag
		if err := tx.Where(Tag{Name: name}).FirstOrCreate(&tag).Error; err != nil {
			return nil, err
		}
		tags = append(tags, tag)
	}
	return tags, nil
}

func (s *Store) Create(note Note) (Note, error) {
	if err := s.open(); err != nil {
		return Note{}, err
	}
	err := s.writeNote(&note, func(tx *gorm.DB) error {
		tags, err := resolveTags(tx, note.Tags)
		if err != nil {
			return err
		}
		note.Tags = tags
		note.CreatedDate = time.Now().UTC()
		note.UpdatedDate = note.CreatedDate
		return tx.Omit("Tags.*").Create(&note).Error
	})
	if err != nil {
		return Note{}, err
	}
	return note, nil
}

func (s *Store) Update(note Note) (Note, error) {
	if err := s.open(); err != nil {
		return Note{}, err
	}
	var saved Note
	err := s.writeNote(&note, func(tx *gorm.DB) error {
		if err := tx.First(&saved, "id = ?", note.ID).Error; err != nil {
			return err
		}
		// Explicit columns allow clearing fields and switching Important off.
		if err := tx.Model(&saved).Updates(map[string]interface{}{
			"title": note.Title, "summary": note.Summary, "content": note.Content,
			"important": note.Important, "updated_date": time.Now().UTC(),
		}).Error; err != nil {
			return err
		}
		tags, err := resolveTags(tx, note.Tags)
		if err != nil {
			return err
		}
		if err := tx.Model(&saved).Omit("Tags.*").Association("Tags").Replace(tags); err != nil {
			return err
		}
		return tx.Preload("Tags").First(&saved, note.ID).Error
	})
	if err != nil {
		return Note{}, err
	}
	return saved, nil
}

func (s *Store) Delete(id int) error {
	if err := s.open(); err != nil {
		return err
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("DELETE FROM note_assets WHERE note_id = ?", id).Error; err != nil {
			return err
		}
		result := tx.Select("Tags").Delete(&Note{ID: id})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}
