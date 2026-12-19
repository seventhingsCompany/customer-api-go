package models

// CommentUser identifies the author or resolver of an object comment.
type CommentUser struct {
	UUID string `json:"uuid"`
	// Name is nil when the user no longer exists.
	Name *string `json:"name"`
}

// CommentResolution describes who resolved a comment and when.
type CommentResolution struct {
	// At is the resolution time (RFC 3339, UTC).
	At string      `json:"at"`
	By CommentUser `json:"by"`
}

// ObjectComment is a comment on an object.
type ObjectComment struct {
	UUID string `json:"uuid"`
	Text string `json:"text"`
	// WrittenAt is the time the comment was written (RFC 3339, UTC).
	WrittenAt string      `json:"written_at"`
	Author    CommentUser `json:"author"`
	// Resolution is nil while the comment is open.
	Resolution *CommentResolution `json:"resolution"`
}

// ObjectCommentInput is the request body for writing a comment (Text must not
// be empty).
type ObjectCommentInput struct {
	Text string `json:"text"`
}

// ObjectCommentListResponse is a page of object comments.
type ObjectCommentListResponse struct {
	Items   []ObjectComment `json:"items"`
	Page    int             `json:"page"`
	PerPage int             `json:"per_page"`
	Total   int             `json:"total"`
}
