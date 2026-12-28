package domain

// Entity is a snapshot of a category. Persistence and transport select their own fields.
// Note/HasNote distinguish an empty note from no note without mutable pointers.
type Entity struct {
	ID, ParentID      ID
	Owner, Name, Note string
	HasNote, System   bool
}
