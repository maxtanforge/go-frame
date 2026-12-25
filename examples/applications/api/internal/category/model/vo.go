package model

// CategoryVO is an explicit whitelist. Owner, parent and system state stay private.
type CategoryVO struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	Note *string `json:"note"`
}

// DeleteVO reports successful deletion.
type DeleteVO struct {
	Deleted bool `json:"deleted"`
}
