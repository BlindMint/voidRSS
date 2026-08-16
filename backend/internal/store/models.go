package store

type Folder struct {
	ID       int64  `json:"id"`
	ParentID *int64 `json:"parentId,omitempty"`
	Name     string `json:"name"`
	Position int    `json:"position"`
	Unread   int64  `json:"unread"`
}

type Feed struct {
	ID                     int64              `json:"id"`
	URL                    string             `json:"url"`
	SelfURL                string             `json:"selfUrl"`
	SiteURL                string             `json:"siteUrl"`
	Title                  string             `json:"title"`
	Description            string             `json:"description"`
	IconURL                string             `json:"iconUrl"`
	Enabled                bool               `json:"enabled"`
	HideFromAll            bool               `json:"hideFromAll"`
	ETag                   string             `json:"-"`
	LastModified           string             `json:"-"`
	LastCheckedAt          *int64             `json:"lastCheckedAt,omitempty"`
	LastSuccessAt          *int64             `json:"lastSuccessAt,omitempty"`
	NextFetchAt            int64              `json:"nextFetchAt"`
	ConsecutiveFailures    int                `json:"consecutiveFailures"`
	LastError              string             `json:"lastError"`
	RefreshIntervalSeconds int                `json:"refreshIntervalSeconds"`
	ExtractionMode         string             `json:"extractionMode"`
	FolderIDs              []int64            `json:"folderIds"`
	Unread                 int64              `json:"unread"`
	WebFeed                *WebFeedDefinition `json:"webFeed,omitempty"`
}

type WebFeedDefinition struct {
	ItemSelector      string `json:"itemSelector"`
	TitleSelector     string `json:"titleSelector"`
	LinkSelector      string `json:"linkSelector"`
	ContentSelector   string `json:"contentSelector"`
	SummarySelector   string `json:"summarySelector"`
	DateSelector      string `json:"dateSelector"`
	DateFormat        string `json:"dateFormat"`
	AuthorSelector    string `json:"authorSelector"`
	ThumbnailSelector string `json:"thumbnailSelector"`
}

type Label struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

type SourceTag struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// SourceTagFacet is a scoped tag with how many articles in the current view use it.
type SourceTagFacet struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

type Article struct {
	ID                 int64       `json:"id"`
	FeedID             int64       `json:"feedId"`
	FeedTitle          string      `json:"feedTitle"`
	FeedIconURL        string      `json:"feedIconUrl"`
	ExternalID         string      `json:"externalId"`
	URL                string      `json:"url"`
	Title              string      `json:"title"`
	Author             string      `json:"author"`
	ContentHTML        string      `json:"contentHtml,omitempty"`
	ExtractedHTML      string      `json:"extractedHtml,omitempty"`
	Summary            string      `json:"summary"`
	ThumbnailURL       string      `json:"thumbnailUrl"`
	PublishedAt        *int64      `json:"publishedAt,omitempty"`
	SortAt             int64       `json:"sortAt"`
	FetchedAt          int64       `json:"fetchedAt"`
	UpdatedAt          int64       `json:"updatedAt"`
	ReadAt             *int64      `json:"readAt,omitempty"`
	StarredAt          *int64      `json:"starredAt,omitempty"`
	ArchivedAt         *int64      `json:"archivedAt,omitempty"`
	ExtractionStatus   string      `json:"extractionStatus"`
	ReadingTimeMinutes int         `json:"readingTimeMinutes"`
	LabelIDs           []int64     `json:"labelIds"`
	SourceTags         []SourceTag `json:"sourceTags"`
}

type ArticleQuery struct {
	Status   string
	FeedID   int64
	FolderID int64
	LabelID  int64
	// TagIDs filters by publisher source tags. TagMode is any|all|none (default any).
	TagIDs   []int64
	TagMode  string
	Search   string
	Sort     string
	BeforeAt int64
	BeforeID int64
	Limit    int
}

// TagFacetQuery scopes tag facet counts to the current article view (without tag filters).
type TagFacetQuery struct {
	Status   string
	FeedID   int64
	FolderID int64
	LabelID  int64
	Search   string
}

type ArticlePage struct {
	Articles   []Article `json:"articles"`
	NextCursor string    `json:"nextCursor,omitempty"`
}

type ArticleInput struct {
	FeedID             int64
	ExternalID         string
	Aliases            []string
	URL                string
	Title              string
	Author             string
	ContentHTML        string
	PlainText          string
	Summary            string
	ThumbnailURL       string
	PublishedAt        *int64
	SortAt             int64
	FetchedAt          int64
	ContentHash        string
	ReadingTimeMinutes int
	Enclosures         []EnclosureInput
	SourceTags         []string
}

type ArchiveArticle struct {
	FeedURL string
	Article Article
}

type EnclosureInput struct {
	URL      string
	MIMEType string
	Title    string
	Size     int64
}

type UpsertResult struct {
	ID      int64
	Created bool
	Updated bool
}

type Stats struct {
	Feeds    int64 `json:"feeds"`
	Articles int64 `json:"articles"`
	Unread   int64 `json:"unread"`
	Starred  int64 `json:"starred"`
}

type Bootstrap struct {
	Folders    []Folder          `json:"folders"`
	Feeds      []Feed            `json:"feeds"`
	Labels     []Label           `json:"labels"`
	SourceTags []SourceTag       `json:"sourceTags"`
	Settings   map[string]any    `json:"settings"`
	Stats      Stats             `json:"stats"`
	Version    string            `json:"version"`
	Viewer     map[string]string `json:"viewer"`
}

type FeedFetchResult struct {
	CheckedAt    int64
	NextFetchAt  int64
	ETag         string
	LastModified string
	SelfURL      string
	SiteURL      string
	Title        string
	Description  string
	IconURL      string
	StatusCode   int
	DurationMS   int64
	Bytes        int64
	NewArticles  int
	Updated      int
	NotModified  bool
	Error        string
}

type RefreshOperation struct {
	ID        string `json:"id"`
	Scope     string `json:"scope"`
	Status    string `json:"status"`
	Total     int    `json:"total"`
	Completed int    `json:"completed"`
	Succeeded int    `json:"succeeded"`
	Failed    int    `json:"failed"`
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`
}

type CleanupReport struct {
	Enabled            bool  `json:"enabled"`
	CandidateArticles  int64 `json:"candidateArticles"`
	EstimatedBytes     int64 `json:"estimatedBytes"`
	OldestCandidateAt  int64 `json:"oldestCandidateAt,omitempty"`
	MaxAgeDays         int   `json:"maxAgeDays"`
	MaxArticlesPerFeed int   `json:"maxArticlesPerFeed"`
	ProtectedUnread    bool  `json:"protectedUnread"`
	ProtectedStarred   bool  `json:"protectedStarred"`
	ProtectedLabelled  bool  `json:"protectedLabelled"`
}
