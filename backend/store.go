package backend

import (
	"strings"
	"sync"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type Store struct {
	db      *gorm.DB
	path    string
	once    sync.Once
	openErr error
}

func NewStore(path string) *Store {
	return &Store{path: path}
}

// Wails also runs main when generating bindings. Only open the user's
// database when the UI makes its first request.
func (s *Store) open() error {
	s.once.Do(func() {
		s.db, s.openErr = openDatabase(s.path)
	})
	return s.openErr
}

func openDatabase(path string) (*gorm.DB, error) {
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
	if err != nil {
		return nil, err
	}
	pool, err := db.DB()
	if err != nil {
		return nil, err
	}
	// Serialize local writes, including the tag lookup and insert.
	pool.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&Note{}, &Tag{}); err != nil {
		pool.Close()
		return nil, err
	}
	return db, nil
}

func (s *Store) Close() error {
	if s.db == nil {
		return nil
	}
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
	err := s.db.Transaction(func(tx *gorm.DB) error {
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
	err := s.db.Transaction(func(tx *gorm.DB) error {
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
