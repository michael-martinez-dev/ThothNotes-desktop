package backend

type NotesHandler struct {
	store *Store
	drop  imageDrop
}

func NewNotesHandlers(store *Store) *NotesHandler {
	return &NotesHandler{store: store}
}

func (handler *NotesHandler) GetNotes() ([]Note, error) {
	return handler.store.GetAll()
}

func (handler *NotesHandler) GetNoteByID(id int) (Note, error) {
	return handler.store.Get(id)
}

func (handler *NotesHandler) CreateNote(title, summary, content string, important bool) (Note, error) {
	return handler.CreateNoteWithTags(title, summary, content, important, nil)
}

func (handler *NotesHandler) CreateNoteWithTags(title, summary, content string, important bool, tags []Tag) (Note, error) {
	return handler.store.Create(Note{
		Title: title, Summary: summary, Content: content, Important: important, Tags: tags,
	})
}

func (handler *NotesHandler) UpdateNoteByID(id int, title, summary, content string, important bool, tags []Tag) (Note, error) {
	return handler.store.Update(Note{
		ID: id, Title: title, Summary: summary, Content: content, Important: important, Tags: tags,
	})
}

func (handler *NotesHandler) DeleteNoteByID(id int) error {
	return handler.store.Delete(id)
}
