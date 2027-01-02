package backend

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Keep the existing integer primary keys and old clients' writes working.
// Generate UUIDv4 identities for existing notes and every subsequent insert.
func initializeIdentities(tx *gorm.DB) error {
	const uuid = "lower(hex(randomblob(4))||'-'||hex(randomblob(2))||'-4'||substr(hex(randomblob(2)),2)||'-'||substr('89ab',1+(random() & 3),1)||substr(hex(randomblob(2)),2)||'-'||hex(randomblob(6)))"
	return tx.Exec(`
 CREATE TABLE IF NOT EXISTS note_identity(note_id INTEGER PRIMARY KEY, uuid TEXT UNIQUE NOT NULL);
 CREATE TRIGGER IF NOT EXISTS thoth_uuid_insert AFTER INSERT ON notes BEGIN
   INSERT INTO note_identity VALUES (NEW.id, ` + uuid + `);
 END;
 CREATE TRIGGER IF NOT EXISTS thoth_uuid_delete AFTER DELETE ON notes BEGIN
   DELETE FROM note_identity WHERE note_id=OLD.id;
 END;
 INSERT INTO note_identity SELECT id,` + uuid + ` FROM notes
 WHERE NOT EXISTS (SELECT 1 FROM note_identity WHERE note_id=notes.id);
 `).Error
}

const (
	maxManifest  = 32 << 20
	maxArchive   = 512 << 20
	maxFiles     = 10000
	manifestPath = "notebook.json"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

type portableNote struct {
	UUID      string    `json:"uuid"`
	Title     string    `json:"title"`
	Summary   string    `json:"summary"`
	Content   string    `json:"content"`
	Important bool      `json:"important"`
	Tags      []string  `json:"tags" gorm:"-"`
	Created   time.Time `json:"created"`
	Updated   time.Time `json:"updated"`
}
type notebookFile struct {
	Version int            `json:"version"`
	Notes   []portableNote `json:"notes"`
}

func snapshot(tx *gorm.DB) (notebookFile, error) {
	m := notebookFile{Version: 1, Notes: []portableNote{}}
	err := tx.Table("notes n").Select("i.uuid,n.title,n.summary,n.content,n.important,n.created_date AS created,n.updated_date AS updated").Joins("JOIN note_identity i ON i.note_id=n.id").Order("n.id").Scan(&m.Notes).Error
	if err != nil {
		return m, err
	}
	byID := make(map[string]*portableNote)
	for i := range m.Notes {
		byID[m.Notes[i].UUID] = &m.Notes[i]
	}
	rows, err := tx.Raw(`SELECT DISTINCT i.uuid,t.name FROM note_identity i JOIN note_tags nt ON nt.note_id=i.note_id JOIN tags t ON t.id=nt.tag_id ORDER BY t.name`).Rows()
	if err != nil {
		return m, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return m, err
		}
		if n := byID[id]; n != nil {
			n.Tags = append(n.Tags, name)
		}
	}
	return m, rows.Err()
}

func references(n portableNote) []string {
	var refs []string
	for _, m := range imageRef.FindAllStringSubmatch(n.Content, -1) {
		refs = append(refs, m[1])
	}
	return refs
}

func (s *Store) export(w io.Writer, includeKnowledge bool) (ArchiveReport, error) {
	var r ArchiveReport
	if err := s.open(); err != nil {
		return r, err
	}
	var m notebookFile
	var analysis []byte
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		m, err = snapshot(tx)
		if err == nil && includeKnowledge {
			analysis, err = encodeKnowledge(tx, m.Notes, &r)
			if len(analysis) > 0 {
				m.Version = 2
			}
		}
		return err
	}); err != nil {
		return r, err
	}
	data, err := json.Marshal(m)
	if err != nil {
		return r, err
	}
	if len(data) > maxManifest {
		return r, errors.New("notebook metadata and text exceed 32 MiB")
	}
	z := zip.NewWriter(w)
	total, entries := 0, 0
	put := func(name string, b []byte) error {
		total += len(b)
		entries++
		if total > maxArchive || entries > maxFiles {
			return errors.New("archive exceeds 512 MiB or 10,000 entries")
		}
		f, err := z.Create(name)
		if err != nil {
			return err
		}
		_, err = f.Write(b)
		return err
	}
	if err := put(manifestPath, data); err != nil {
		return r, err
	}
	if len(analysis) > 0 {
		if err := put(knowledgePath, analysis); err != nil {
			return r, err
		}
	}
	seen := map[string]bool{}
	for _, n := range m.Notes {
		for _, hash := range references(n) {
			if seen[hash] {
				continue
			}
			// Never include editor drafts or unreferenced files in a backup.
			img, err := s.savedImage(hash)
			if err != nil {
				return r, fmt.Errorf("missing or damaged image in %q", n.Title)
			}
			r.Images++
			if err = put("images/"+hash, img.data); err != nil {
				return r, err
			}
			seen[hash] = true
		}
	}
	r.Notes = len(m.Notes)
	return r, z.Close()
}

type openedArchive struct {
	*zip.ReadCloser
	notebookFile
	images       map[string]*zip.File
	analysis     map[string]*noteKnowledge
	incompatible bool
}

func readEntry(f *zip.File, limit int) ([]byte, error) {
	if f.UncompressedSize64 > uint64(limit) {
		return nil, errors.New("archive entry too large")
	}
	rd, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rd.Close()
	b, err := io.ReadAll(io.LimitReader(rd, int64(limit)+1))
	if err != nil || len(b) != int(f.UncompressedSize64) {
		return nil, errors.New("damaged archive entry")
	}
	return b, nil
}

func (a *openedArchive) image(hash string) ([]byte, string, error) {
	b, err := readEntry(a.images[hash], maxImageBytes)
	if err != nil || digest(b) != hash {
		return nil, "", errors.New("archive image failed verification")
	}
	format, err := checkImage(b)
	return b, format, err
}

// No archive paths are extracted. Only generated content-addressed image
// names are written. The database schema never comes from an archive.
func openArchive(path string) (*openedArchive, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxArchive+(8<<20) {
		return nil, errors.New("choose a .thoth file up to 520 MiB")
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, errors.New("could not open this .thoth archive")
	}
	a := &openedArchive{ReadCloser: z, images: map[string]*zip.File{}}
	ok := false
	defer func() {
		if !ok {
			z.Close()
		}
	}()
	if len(z.File) > maxFiles {
		return nil, errors.New("too many archive entries")
	}
	total := uint64(0)
	var manifest, analysis *zip.File
	for _, f := range z.File {
		if !f.Mode().IsRegular() || f.UncompressedSize64 > maxArchive-total {
			return nil, errors.New("unexpected or oversized archive entry")
		}
		total += f.UncompressedSize64
		if f.Name == manifestPath && manifest == nil {
			manifest = f
			continue
		}
		if f.Name == knowledgePath && analysis == nil {
			analysis = f
			continue
		}
		h, found := strings.CutPrefix(f.Name, "images/")
		if !found || !imageID.MatchString(h) || a.images[h] != nil {
			return nil, errors.New("unexpected or duplicate archive entry")
		}
		a.images[h] = f
	}
	if manifest == nil {
		return nil, errors.New("missing notebook.json")
	}
	b, err := readEntry(manifest, maxManifest)
	if err != nil {
		return nil, err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&a.notebookFile) != nil || d.Decode(new(any)) != io.EOF || (a.Version != 1 && a.Version != 2) || (a.Version == 2) != (analysis != nil) || a.Notes == nil {
		return nil, errors.New("unsupported or invalid Thoth notebook")
	}
	ids, refs := map[string]bool{}, map[string]bool{}
	for _, n := range a.Notes {
		if !uuidPattern.MatchString(n.UUID) || ids[n.UUID] {
			return nil, errors.New("invalid or duplicate note identity")
		}
		ids[n.UUID] = true
		for _, h := range references(n) {
			if a.images[h] == nil {
				return nil, errors.New("missing image in archive")
			}
			refs[h] = true
		}
	}
	if analysis != nil {
		data, err := readEntry(analysis, maxKnowledge)
		if err != nil {
			return nil, err
		}
		if err := a.decodeKnowledge(data); err != nil {
			return nil, err
		}
	}
	if len(refs) != len(a.images) {
		return nil, errors.New("unreferenced image in archive")
	}
	for h := range refs {
		if _, _, err := a.image(h); err != nil {
			return nil, err
		}
	}
	ok = true
	return a, nil
}

type ArchiveReport struct {
	Runs         int      `json:"runs"`
	Concepts     int      `json:"concepts"`
	Vectors      int      `json:"vectors"`
	Incompatible bool     `json:"incompatible"`
	Notes        int      `json:"notes"`
	Images       int      `json:"images"`
	Duplicates   int      `json:"duplicates"`
	Conflicts    []string `json:"conflicts"`
	Cancelled    bool     `json:"cancelled"`
	MobileFile   string   `json:"mobileFile"`
}

func (n portableNote) fingerprint() string {
	n.UUID = ""
	n.Updated = time.Time{}
	n.Created = time.Time{}
	sort.Strings(n.Tags)
	if len(n.Tags) == 0 {
		n.Tags = nil
	}
	data, _ := json.Marshal(n)
	return digest(data)
}

type plannedNote struct {
	portableNote
	existing  string
	knowledge *noteKnowledge
}

func (a *openedArchive) plan(tx *gorm.DB) (ArchiveReport, []plannedNote, error) {
	r := ArchiveReport{Images: len(a.images), Incompatible: a.incompatible}
	local, err := snapshot(tx)
	if err != nil {
		return r, nil, err
	}
	ids, contents := map[string]string{}, map[string]string{}
	for _, n := range local.Notes {
		fp := n.fingerprint()
		ids[n.UUID] = fp
		if _, exists := contents[fp]; exists {
			// Ambiguous identical copies require an exact UUID match.
			contents[fp] = ""
		} else {
			contents[fp] = n.UUID
		}
	}
	var plan []plannedNote
	claimed := map[string]bool{}
	for _, n := range a.Notes {
		fp := n.fingerprint()
		if original, found := ids[n.UUID]; found && original != fp {
			r.Conflicts = append(r.Conflicts, n.Title)
			continue
		}
		k := a.analysis[n.UUID]
		target, duplicate := contents[fp]
		if duplicate {
			r.Duplicates++
			if ids[n.UUID] == fp {
				target = n.UUID
			} else if _, exact := a.analysis[target]; exact {
				continue
			}
			if k == nil || target == "" || claimed[target] {
				continue
			}
			claimed[target] = true
			prior, err := savedKnowledge(tx, target)
			if err != nil {
				return r, nil, err
			}
			k = k.missing(prior)
		} else {
			r.Notes++
		}
		if k != nil {
			k.count(&r)
		}
		plan = append(plan, plannedNote{n, target, k})
	}
	return r, plan, nil
}

func (s *Store) importArchive(a *openedArchive) (ArchiveReport, error) {
	s.imagesMu.Lock()
	defer s.imagesMu.Unlock()
	root, err := os.OpenRoot(filepath.Dir(s.path))
	if err != nil {
		return ArchiveReport{}, err
	}
	defer root.Close()
	var report ArchiveReport
	var created []string
	err = s.db.Transaction(func(tx *gorm.DB) error {
		var add []plannedNote
		var err error
		report, add, err = a.plan(tx)
		if err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, item := range add {
			n := item.portableNote
			if item.existing != "" {
				if err := item.knowledge.restore(tx, n, item.existing); err != nil {
					return err
				}
				continue
			}
			note := Note{Title: n.Title, Summary: n.Summary, Content: n.Content, Important: n.Important, CreatedDate: n.Created, UpdatedDate: n.Updated}
			var tags []Tag
			for _, name := range n.Tags {
				tags = append(tags, Tag{Name: name})
			}
			note.Tags, err = resolveTags(tx, tags)
			if err != nil {
				return err
			}
			if err := tx.Omit("Tags.*").Create(&note).Error; err != nil {
				return err
			}
			if err := tx.Exec("UPDATE note_identity SET uuid=? WHERE note_id=?", n.UUID, note.ID).Error; err != nil {
				return err
			}
			if err := item.knowledge.restore(tx, n, n.UUID); err != nil {
				return err
			}
			for _, hash := range references(n) {
				if !seen[hash] {
					b, format, err := a.image(hash)
					if err != nil {
						return err
					}
					path := imagePath(hash, format)
					if err := root.MkdirAll("assets/images", 0700); err != nil {
						return err
					}
					added, err := writeImage(root, path, b)
					if err != nil {
						return err
					}
					if added {
						created = append(created, path)
					}
					if err := tx.Exec(`INSERT INTO assets(hash,filename,relative_path,mime_type,size_bytes) VALUES (?,?,?,?,?) ON CONFLICT(hash) DO NOTHING`,
						hash, filepath.Base(path), path, "image/"+format, len(b)).Error; err != nil {
						return err
					}
					seen[hash] = true
				}
				if err := tx.Exec("INSERT OR IGNORE INTO note_assets(note_id,asset_hash) VALUES (?,?)", note.ID, hash).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		for _, p := range created {
			root.Remove(p)
		}
		return ArchiveReport{}, err
	}
	s.index.notify()
	return report, nil
}
