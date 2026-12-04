package model

// Sample is a positive or negative review example used as evidence.
type Sample struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	Kind      string `json:"kind"` // "positive" or "negative"
	CreatedAt string `json:"createdAt"`
}

// Level is one graded band inside a scoring dimension.
type Level struct {
	Score       int      `json:"score"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Evidence    []string `json:"evidence"` // bound sample IDs
}

// Dimension is an independently scored rubric dimension.
type Dimension struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Weight float64 `json:"weight"`
	Levels []Level `json:"levels"`
}

// Issue describes a validation finding on a rubric.
type Issue struct {
	Severity    string `json:"severity"` // "error" blocks publishing, "warning" does not
	Code        string `json:"code"`
	DimensionID string `json:"dimensionId,omitempty"`
	LevelScore  int    `json:"levelScore,omitempty"`
	Message     string `json:"message"`
}

// Rubric is an immutable, versioned set of scoring dimensions.
type Rubric struct {
	ID          string      `json:"id"`
	TaskID      string      `json:"taskId"`
	Version     int         `json:"version"`
	Goal        string      `json:"goal"`
	Dimensions  []Dimension `json:"dimensions"`
	Status      string      `json:"status"` // "draft" or "published"
	Issues      []Issue     `json:"issues,omitempty"`
	PublishedAt string      `json:"publishedAt,omitempty"`
	CreatedAt   string      `json:"createdAt"`
	UpdatedAt   string      `json:"updatedAt"`
}

// DimensionResult is the mock judge output for one dimension.
type DimensionResult struct {
	DimensionID string `json:"dimensionId"`
	Score       int    `json:"score"`
	Reason      string `json:"reason"`
}

// Judgment is an append-only historical decision for one sample and rubric.
type Judgment struct {
	ID            string            `json:"id"`
	SampleID      string            `json:"sampleId"`
	TaskID        string            `json:"taskId"`
	RubricID      string            `json:"rubricId"`
	Version       int               `json:"version"`
	TotalScore    float64           `json:"totalScore"`
	Results       []DimensionResult `json:"results"`
	Reused        bool              `json:"reused"` // true when carried over from an older version
	SourceVersion int               `json:"sourceVersion"`
	CreatedAt     string            `json:"createdAt"`
}

// Task is the review task whose goal drives rubric generation.
type Task struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Goal        string   `json:"goal"`
	CurrentID   string   `json:"currentRubricId,omitempty"`
	SampleOrder []string `json:"sampleOrder,omitempty"`
	CreatedAt   string   `json:"createdAt"`
	UpdatedAt   string   `json:"updatedAt"`
}

// StoreFile is the on-disk JSON envelope persisted by the application.
type StoreFile struct {
	Tasks     []Task     `json:"tasks"`
	Samples   []Sample   `json:"samples"`
	Rubrics   []Rubric   `json:"rubrics"`
	Judgments []Judgment `json:"judgments"`
}
